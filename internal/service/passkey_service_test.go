package service

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"github.com/glebarez/sqlite"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/pika-monitor/pika/internal/config"
	"github.com/pika-monitor/pika/internal/models"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func newTestPasskeyDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(&models.PasskeyCredential{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	return db
}

func newTestPasskeyService(t *testing.T, appCfg *config.AppConfig) (*PasskeyService, *gorm.DB) {
	t.Helper()
	db := newTestPasskeyDB(t)
	if appCfg == nil {
		appCfg = &config.AppConfig{}
	}
	return NewPasskeyService(zap.NewNop(), db, appCfg), db
}

// virtualAuthenticator 使用真实 ECDSA P-256 密钥模拟符合 WebAuthn 规范的软件认证器
type virtualAuthenticator struct {
	privKey    *ecdsa.PrivateKey
	credID     []byte
	userHandle []byte
	signCount  uint32
}

func newVirtualAuthenticator(t *testing.T) *virtualAuthenticator {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	credID := make([]byte, 32)
	_, _ = rand.Read(credID)
	return &virtualAuthenticator{
		privKey: priv,
		credID:  credID,
	}
}

func (v *virtualAuthenticator) makeCreationResponse(t *testing.T, rpID, origin, challenge string, userHandle []byte) json.RawMessage {
	t.Helper()
	v.userHandle = append([]byte(nil), userHandle...)

	clientData, _ := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": challenge,
		"origin":    origin,
	})

	// COSE EC2 P-256 public key (alg=-7 ES256, crv=1 P-256)
	pub := v.privKey.PublicKey
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	pub.X.FillBytes(xBytes)
	pub.Y.FillBytes(yBytes)
	coseKey, err := cbor.Marshal(map[int]any{
		1:  2, // kty: EC2
		3:  -7, // alg: ES256
		-1: 1, // crv: P-256
		-2: xBytes,
		-3: yBytes,
	})
	if err != nil {
		t.Fatalf("marshal cose key: %v", err)
	}

	rpHash := sha256.Sum256([]byte(rpID))
	// Flags: UP (0x01) | UV (0x04) | BE (0x08) | BS (0x10) | AT (0x40) = 0x5d
	authData := make([]byte, 0, 37+16+2+len(v.credID)+len(coseKey))
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x5d)
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], v.signCount)
	authData = append(authData, cnt[:]...)
	authData = append(authData, make([]byte, 16)...) // AAGUID
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(v.credID)))
	authData = append(authData, idLen[:]...)
	authData = append(authData, v.credID...)
	authData = append(authData, coseKey...)

	attObj, err := cbor.Marshal(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData,
	})
	if err != nil {
		t.Fatalf("marshal attestationObject: %v", err)
	}

	credIDB64 := base64.RawURLEncoding.EncodeToString(v.credID)
	payload, _ := json.Marshal(map[string]any{
		"id":    credIDB64,
		"rawId": credIDB64,
		"type":  "public-key",
		"response": map[string]any{
			"attestationObject": base64.RawURLEncoding.EncodeToString(attObj),
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"transports":        []string{"internal"},
		},
	})
	return payload
}

func (v *virtualAuthenticator) makeAssertionResponse(t *testing.T, rpID, origin, challenge string) json.RawMessage {
	t.Helper()
	v.signCount++

	clientData, _ := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": challenge,
		"origin":    origin,
	})
	clientDataHash := sha256.Sum256(clientData)

	rpHash := sha256.Sum256([]byte(rpID))
	// Flags: UP (0x01) | UV (0x04) | BE (0x08) | BS (0x10) = 0x1d
	authData := make([]byte, 0, 37)
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x1d)
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], v.signCount)
	authData = append(authData, cnt[:]...)

	signed := append(append([]byte(nil), authData...), clientDataHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, v.privKey, digest[:])
	if err != nil {
		t.Fatalf("sign assertion: %v", err)
	}

	credIDB64 := base64.RawURLEncoding.EncodeToString(v.credID)
	payload, _ := json.Marshal(map[string]any{
		"id":    credIDB64,
		"rawId": credIDB64,
		"type":  "public-key",
		"response": map[string]any{
			"authenticatorData": base64.RawURLEncoding.EncodeToString(authData),
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"signature":         base64.RawURLEncoding.EncodeToString(sig),
			"userHandle":        base64.RawURLEncoding.EncodeToString(v.userHandle),
		},
	})
	return payload
}

func TestPasskeyService_IsEnabled(t *testing.T) {
	svc, _ := newTestPasskeyService(t, nil)
	if !svc.IsEnabled() {
		t.Fatalf("expected passkey enabled by default")
	}

	disabled := false
	svcDisabled, _ := newTestPasskeyService(t, &config.AppConfig{
		Passkey: &config.PasskeyConfig{Enabled: &disabled},
	})
	if svcDisabled.IsEnabled() {
		t.Fatalf("expected passkey disabled when explicitly configured false")
	}
}

func TestPasskeyService_OriginTrustPolicy(t *testing.T) {
	// 1. 显式配置 RPOrigins 时，忽略客户端 Origin 与 X-Forwarded-Host
	svcExplicit, _ := newTestPasskeyService(t, &config.AppConfig{
		Passkey: &config.PasskeyConfig{
			RPID:      "pika.example.com",
			RPOrigins: []string{"https://pika.example.com"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "http://internal:8080/api/auth/passkey/login/begin", nil)
	req.Header.Set("Origin", "https://evil.attacker.com")
	req.Header.Set("X-Forwarded-Host", "evil.attacker.com")
	req.Header.Set("X-Forwarded-Proto", "https")
	_, rpID, origins, err := svcExplicit.resolveWebAuthn(req)
	if err != nil {
		t.Fatalf("resolveWebAuthn failed: %v", err)
	}
	if rpID != "pika.example.com" || len(origins) != 1 || origins[0] != "https://pika.example.com" {
		t.Fatalf("unexpected rpID/origins: %q / %v", rpID, origins)
	}

	// 2. 未配置 RPOrigins 且未配置 TrustedProxies 时，伪造 Origin/X-Forwarded-Host 必须被拒绝
	svcUntrusted, _ := newTestPasskeyService(t, &config.AppConfig{})
	reqUntrusted := httptest.NewRequest(http.MethodPost, "http://192.168.6.66:1889/api/admin/passkeys/register/begin", nil)
	reqUntrusted.RemoteAddr = "10.0.0.5:12345"
	reqUntrusted.Header.Set("Origin", "https://evil.attacker.com")
	reqUntrusted.Header.Set("X-Forwarded-Host", "evil.attacker.com")
	reqUntrusted.Header.Set("X-Forwarded-Proto", "https")
	if _, _, _, err := svcUntrusted.resolveWebAuthn(reqUntrusted); err == nil {
		t.Fatalf("expected untrusted origin/proxy headers to be rejected")
	}

	// 3. 配置了 TrustedProxies 时，仅信任来自代理 IP 的转发头
	svcProxy, _ := newTestPasskeyService(t, &config.AppConfig{
		Passkey: &config.PasskeyConfig{
			TrustedProxies: []string{"127.0.0.1/32"},
		},
	})
	reqFromProxy := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/admin/passkeys/register/begin", nil)
	reqFromProxy.RemoteAddr = "127.0.0.1:54321"
	reqFromProxy.Header.Set("X-Forwarded-Proto", "https")
	reqFromProxy.Header.Set("X-Forwarded-Host", "panel.example.com")
	_, rpIDProxy, originsProxy, err := svcProxy.resolveWebAuthn(reqFromProxy)
	if err != nil {
		t.Fatalf("trusted proxy resolveWebAuthn failed: %v", err)
	}
	if rpIDProxy != "panel.example.com" || len(originsProxy) != 1 || originsProxy[0] != "https://panel.example.com" {
		t.Fatalf("unexpected proxy rpID/origins: %q / %v", rpIDProxy, originsProxy)
	}

	reqFromNonProxy := httptest.NewRequest(http.MethodPost, "http://192.168.6.66:8080/api/admin/passkeys/register/begin", nil)
	reqFromNonProxy.RemoteAddr = "192.168.6.99:54321"
	reqFromNonProxy.Header.Set("X-Forwarded-Proto", "https")
	reqFromNonProxy.Header.Set("X-Forwarded-Host", "evil.example.com")
	if _, _, _, err := svcProxy.resolveWebAuthn(reqFromNonProxy); err == nil {
		t.Fatalf("expected non-trusted remote IP to be rejected")
	}

	// 4. localhost 直连允许用于本地开发
	reqLocal := httptest.NewRequest(http.MethodPost, "http://localhost:1889/api/admin/passkeys/register/begin", nil)
	_, rpIDLocal, originsLocal, err := svcUntrusted.resolveWebAuthn(reqLocal)
	if err != nil {
		t.Fatalf("localhost resolveWebAuthn failed: %v", err)
	}
	if rpIDLocal != "localhost" || len(originsLocal) != 1 || originsLocal[0] != "http://localhost:1889" {
		t.Fatalf("unexpected localhost rpID/origins: %q / %v", rpIDLocal, originsLocal)
	}
}

func extractUserHandle(id any) []byte {
	switch v := id.(type) {
	case protocol.URLEncodedBase64:
		return []byte(v)
	case []byte:
		return v
	default:
		return nil
	}
}

func TestPasskeyService_FullFlowRevocationReplayOriginAndDelete(t *testing.T) {
	ctx := context.Background()
	db := newTestPasskeyDB(t)

	appCfg := &config.AppConfig{
		JWT: config.JWTConfig{
			Secret:       "0123456789abcdef0123456789abcdef",
			ExpiresHours: 24,
		},
		Users: map[string]string{
			"admin": "$2y$12$dummyhash",
		},
		Passkey: &config.PasskeyConfig{
			RPDisplayName: "Pika Monitor",
			RPID:          "pika.example.com",
			RPOrigins:     []string{"https://pika.example.com"},
		},
	}

	logger := zap.NewNop()
	userSvc := NewUserService(logger, appCfg)
	oidcSvc := NewOIDCService(logger, appCfg)
	ghSvc := NewGitHubOAuthService(logger, appCfg)
	pkSvc := NewPasskeyService(logger, db, appCfg)
	accSvc := NewAccountService(logger, userSvc, oidcSvc, ghSvc, pkSvc, appCfg)

	// 初始状态：Passkey 启用但尚无已注册凭据，passkeyLoginAvailable 为 false
	cfgBefore := accSvc.GetAuthConfig(ctx)
	if !cfgBefore.PasskeyEnabled || cfgBefore.PasskeyLoginAvailable {
		t.Fatalf("unexpected initial AuthConfig: %+v", cfgBefore)
	}

	req := httptest.NewRequest(http.MethodPost, "https://pika.example.com/api/admin/passkeys/register/begin", nil)
	beginReg, err := pkSvc.BeginRegistration(ctx, AuthSourceLocal, "admin", req)
	if err != nil {
		t.Fatalf("BeginRegistration failed: %v", err)
	}

	creationOpts, ok := beginReg.Options.(protocol.PublicKeyCredentialCreationOptions)
	if !ok {
		t.Fatalf("unexpected options type: %T", beginReg.Options)
	}
	if creationOpts.AuthenticatorSelection.UserVerification != protocol.VerificationRequired {
		t.Fatalf("expected VerificationRequired for registration, got %v", creationOpts.AuthenticatorSelection.UserVerification)
	}
	challenge := base64.RawURLEncoding.EncodeToString(creationOpts.Challenge)
	userHandle := extractUserHandle(creationOpts.User.ID)

	auth := newVirtualAuthenticator(t)

	// 1. 不匹配的 Origin 必须被拒绝
	badOriginResp := auth.makeCreationResponse(t, "pika.example.com", "https://evil.example.com", challenge, userHandle)
	if _, err := pkSvc.FinishRegistration(ctx, AuthSourceLocal, "admin", beginReg.SessionID, "Evil Key", badOriginResp); err == nil {
		t.Fatalf("expected mismatched origin registration to fail")
	}

	// 2. 一次性会话：上述失败已消费 sessionId，重放必须失败
	goodResp := auth.makeCreationResponse(t, "pika.example.com", "https://pika.example.com", challenge, userHandle)
	if _, err := pkSvc.FinishRegistration(ctx, AuthSourceLocal, "admin", beginReg.SessionID, "MacBook", goodResp); err == nil {
		t.Fatalf("expected replayed registration session to fail")
	}

	// 3. 正常注册成功
	beginReg2, err := pkSvc.BeginRegistration(ctx, AuthSourceLocal, "admin", req)
	if err != nil {
		t.Fatalf("BeginRegistration #2 failed: %v", err)
	}
	creationOpts2 := beginReg2.Options.(protocol.PublicKeyCredentialCreationOptions)
	challenge2 := base64.RawURLEncoding.EncodeToString(creationOpts2.Challenge)
	userHandle2 := extractUserHandle(creationOpts2.User.ID)
	goodResp2 := auth.makeCreationResponse(t, "pika.example.com", "https://pika.example.com", challenge2, userHandle2)

	item, err := pkSvc.FinishRegistration(ctx, AuthSourceLocal, "admin", beginReg2.SessionID, "MacBook Touch ID", goodResp2)
	if err != nil {
		t.Fatalf("FinishRegistration failed: %v", err)
	}
	if item.Name != "MacBook Touch ID" || item.AuthSource != AuthSourceLocal {
		t.Fatalf("unexpected registered item: %+v", item)
	}

	// 注册后 passkeyLoginAvailable 变为 true
	cfgAfter := accSvc.GetAuthConfig(ctx)
	if !cfgAfter.PasskeyLoginAvailable {
		t.Fatalf("expected PasskeyLoginAvailable=true after registration")
	}

	// 4. 跨用户和跨认证来源隔离
	otherList, _ := pkSvc.ListByUser(ctx, AuthSourceLocal, "other")
	if len(otherList) != 0 {
		t.Fatalf("other user should see 0 passkeys, got %d", len(otherList))
	}
	ghSameNameList, _ := pkSvc.ListByUser(ctx, AuthSourceGitHub, "admin")
	if len(ghSameNameList) != 0 {
		t.Fatalf("different authSource with same username should see 0 passkeys, got %d", len(ghSameNameList))
	}
	if err := pkSvc.Rename(ctx, item.ID, AuthSourceLocal, "other", "hacked"); err == nil {
		t.Fatalf("other user should not be able to rename passkey")
	}
	if err := pkSvc.Delete(ctx, item.ID, AuthSourceLocal, "other"); err == nil {
		t.Fatalf("other user should not be able to delete passkey")
	}

	// 5. 正常 Passkey 登录成功并签发 JWT
	beginLogin, err := accSvc.BeginPasskeyLogin(ctx, req)
	if err != nil {
		t.Fatalf("BeginPasskeyLogin failed: %v", err)
	}
	reqOpts := beginLogin.Options.(protocol.PublicKeyCredentialRequestOptions)
	if reqOpts.UserVerification != protocol.VerificationRequired {
		t.Fatalf("expected VerificationRequired for login, got %v", reqOpts.UserVerification)
	}
	loginChallenge := base64.RawURLEncoding.EncodeToString(reqOpts.Challenge)
	assertion := auth.makeAssertionResponse(t, "pika.example.com", "https://pika.example.com", loginChallenge)

	loginResp, err := accSvc.LoginWithPasskey(ctx, beginLogin.SessionID, assertion)
	if err != nil {
		t.Fatalf("LoginWithPasskey failed: %v", err)
	}
	if loginResp.Token == "" || loginResp.User.Username != "admin" {
		t.Fatalf("unexpected loginResp: %+v", loginResp)
	}

	// 6. 重放同一 login sessionId 必须失败
	if _, err := accSvc.LoginWithPasskey(ctx, beginLogin.SessionID, assertion); err == nil {
		t.Fatalf("expected replayed login session to fail")
	}

	// 7. 过期会话必须失败
	beginExpired, err := accSvc.BeginPasskeyLogin(ctx, req)
	if err != nil {
		t.Fatalf("BeginPasskeyLogin failed: %v", err)
	}
	pkSvc.mu.Lock()
	pkSvc.sessions[beginExpired.SessionID].ExpiresAt = time.Now().Add(-time.Second)
	pkSvc.mu.Unlock()
	expiredChallenge := base64.RawURLEncoding.EncodeToString(beginExpired.Options.(protocol.PublicKeyCredentialRequestOptions).Challenge)
	expiredAssertion := auth.makeAssertionResponse(t, "pika.example.com", "https://pika.example.com", expiredChallenge)
	if _, err := accSvc.LoginWithPasskey(ctx, beginExpired.SessionID, expiredAssertion); err == nil {
		t.Fatalf("expected expired challenge to fail")
	}

	// 8. 撤销本地管理员权限后，已绑定的 Passkey 必须被拒绝签发 JWT
	delete(appCfg.Users, "admin")
	beginRevoked, err := accSvc.BeginPasskeyLogin(ctx, req)
	if err != nil {
		t.Fatalf("BeginPasskeyLogin failed: %v", err)
	}
	revokedChallenge := base64.RawURLEncoding.EncodeToString(beginRevoked.Options.(protocol.PublicKeyCredentialRequestOptions).Challenge)
	revokedAssertion := auth.makeAssertionResponse(t, "pika.example.com", "https://pika.example.com", revokedChallenge)
	if _, err := accSvc.LoginWithPasskey(ctx, beginRevoked.SessionID, revokedAssertion); err == nil {
		t.Fatalf("expected login with revoked local admin to fail")
	}

	// 恢复本地用户，测试删除 Passkey 后拒绝登录
	appCfg.Users["admin"] = "$2y$12$dummyhash"
	if err := pkSvc.Delete(ctx, item.ID, AuthSourceLocal, "admin"); err != nil {
		t.Fatalf("Delete passkey failed: %v", err)
	}
	if _, err := accSvc.BeginPasskeyLogin(ctx, req); err == nil {
		t.Fatalf("expected BeginPasskeyLogin to fail after last passkey deleted")
	}
}

func TestAccountService_ValidateUserAuthorizationExternalSources(t *testing.T) {
	logger := zap.NewNop()
	db := newTestPasskeyDB(t)

	// GitHub 启用且配置白名单
	ghCfg := &config.AppConfig{
		JWT: config.JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
		GitHub: &config.GitHubOAuthConfig{
			Enabled:      true,
			ClientID:     "cid",
			ClientSecret: "csec",
			RedirectURL:  "https://pika.example.com/admin/github/callback",
			AllowedUsers: []string{"alice"},
		},
	}
	accSvc := NewAccountService(
		logger,
		NewUserService(logger, ghCfg),
		NewOIDCService(logger, ghCfg),
		NewGitHubOAuthService(logger, ghCfg),
		NewPasskeyService(logger, db, ghCfg),
		ghCfg,
	)

	if err := accSvc.ValidateUserAuthorization("alice", AuthSourceGitHub); err != nil {
		t.Fatalf("expected allowed GitHub user to pass, got %v", err)
	}
	if err := accSvc.ValidateUserAuthorization("bob", AuthSourceGitHub); err == nil {
		t.Fatalf("expected non-whitelisted GitHub user to be rejected")
	}
	if err := accSvc.ValidateUserAuthorization("alice", AuthSourceOIDC); err == nil {
		t.Fatalf("expected disabled OIDC source to be rejected")
	}
	if err := accSvc.ValidateUserAuthorization("alice", "unknown"); err == nil {
		t.Fatalf("expected unknown authSource to be rejected")
	}

	// 禁用 GitHub 后，原白名单用户也应被拒绝
	ghCfg.GitHub.Enabled = false
	if err := accSvc.ValidateUserAuthorization("alice", AuthSourceGitHub); err == nil {
		t.Fatalf("expected disabled GitHub source to reject previously allowed user")
	}
}

func TestPasskeyService_SessionCapacityLimit(t *testing.T) {
	svc, _ := newTestPasskeyService(t, nil)
	for i := 0; i < maxPasskeySessions; i++ {
		if _, err := svc.saveSession(&passkeySession{}); err != nil {
			t.Fatalf("saveSession %d failed unexpectedly: %v", i, err)
		}
	}
	if _, err := svc.saveSession(&passkeySession{}); err == nil {
		t.Fatalf("expected session store to reject when capacity is full")
	}
}

func TestPasskeyService_InvalidExplicitOriginErrors(t *testing.T) {
	svc, _ := newTestPasskeyService(t, &config.AppConfig{
		Passkey: &config.PasskeyConfig{
			RPOrigins: []string{"not-a-valid-origin"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "http://localhost:1889/api/admin/passkeys/register/begin", nil)
	if _, _, _, err := svc.resolveWebAuthn(req); err == nil {
		t.Fatalf("expected explicit invalid RPOrigins to return error instead of falling back")
	}
}

func TestPasskeyService_OIDCDefaultDeniedAndSingleUserRevocation(t *testing.T) {
	ctx := context.Background()
	logger := zap.NewNop()
	db := newTestPasskeyDB(t)

	// OIDC 整体启用，但未开启 App.Passkey.AllowOIDC：默认拒绝绑定与 Passkey 登录
	appCfg := &config.AppConfig{
		JWT: config.JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
		OIDC: &config.OIDCConfig{
			Enabled:      true,
			Issuer:       "https://idp.example.com",
			ClientID:     "cid",
			ClientSecret: "csec",
			RedirectURL:  "https://pika.example.com/admin/oidc/callback",
		},
		Passkey: &config.PasskeyConfig{
			RPID:      "pika.example.com",
			RPOrigins: []string{"https://pika.example.com"},
		},
	}
	pkSvc := NewPasskeyService(logger, db, appCfg)
	accSvc := NewAccountService(
		logger,
		NewUserService(logger, appCfg),
		NewOIDCService(logger, appCfg),
		NewGitHubOAuthService(logger, appCfg),
		pkSvc,
		appCfg,
	)

	req := httptest.NewRequest(http.MethodPost, "https://pika.example.com/api/admin/passkeys/register/begin", nil)
	if _, err := pkSvc.BeginRegistration(ctx, AuthSourceOIDC, "alice@example.com", req); err == nil {
		t.Fatalf("expected OIDC passkey registration to be denied by default")
	}
	if err := accSvc.ValidateUserAuthorization("alice@example.com", AuthSourceOIDC); err == nil {
		t.Fatalf("expected OIDC passkey login authorization to be denied by default")
	}

	// 显式开启 AllowOIDC + AllowedOIDCUsers，白名单用户允许，单个用户移出白名单后立即拒绝
	appCfg.Passkey.AllowOIDC = true
	appCfg.Passkey.AllowedOIDCUsers = []string{"alice@example.com"}

	if _, err := pkSvc.BeginRegistration(ctx, AuthSourceOIDC, "alice@example.com", req); err != nil {
		t.Fatalf("expected whitelisted OIDC user to begin registration, got %v", err)
	}
	if err := accSvc.ValidateUserAuthorization("alice@example.com", AuthSourceOIDC); err != nil {
		t.Fatalf("expected whitelisted OIDC user to pass authorization, got %v", err)
	}
	if err := accSvc.ValidateUserAuthorization("revoked@example.com", AuthSourceOIDC); err == nil {
		t.Fatalf("expected non-whitelisted OIDC user to be rejected")
	}

	// 撤销单个 OIDC 用户授权（移出白名单）
	appCfg.Passkey.AllowedOIDCUsers = []string{"other@example.com"}
	if err := accSvc.ValidateUserAuthorization("alice@example.com", AuthSourceOIDC); err == nil {
		t.Fatalf("expected revoked OIDC user to be rejected even while global OIDC remains enabled")
	}
}

func TestPasskeyService_ConcurrentFirstRegistrationConsistentHandle(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestPasskeyService(t, &config.AppConfig{
		Passkey: &config.PasskeyConfig{
			RPID:      "pika.example.com",
			RPOrigins: []string{"https://pika.example.com"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "https://pika.example.com/api/admin/passkeys/register/begin", nil)

	const workers = 8
	handles := make([]string, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			resp, err := svc.BeginRegistration(ctx, AuthSourceLocal, "concurrent-user", req)
			if err != nil {
				t.Errorf("BeginRegistration %d failed: %v", idx, err)
				return
			}
			opts := resp.Options.(protocol.PublicKeyCredentialCreationOptions)
			handles[idx] = string(extractUserHandle(opts.User.ID))
		}(i)
	}
	wg.Wait()

	first := handles[0]
	if first == "" {
		t.Fatalf("expected non-empty user handle")
	}
	for i := 1; i < workers; i++ {
		if handles[i] != first {
			t.Fatalf("concurrent first registration got inconsistent handle[%d]=%q, want %q", i, handles[i], first)
		}
	}
}
