package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/pika-monitor/pika/internal/config"
	"github.com/pika-monitor/pika/internal/models"
	"github.com/pika-monitor/pika/internal/repo"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	passkeySessionTTL      = 5 * time.Minute
	maxPasskeySessions     = 1024
	sessionSweepInterval   = 1 * time.Minute
	defaultRecentAuthMins  = 15
	AuthSourceLocal        = "local"
	AuthSourceOIDC         = "oidc"
	AuthSourceGitHub       = "github"
)

type passkeySession struct {
	Data       *webauthn.SessionData
	Username   string
	AuthSource string
	UserHandle string
	RPID       string
	RPOrigins  []string
	ExpiresAt  time.Time
}

// passkeyUser 实现 webauthn.User 接口，使用不可复用的内部 UserHandle 作为 WebAuthnID
type passkeyUser struct {
	userHandle  string
	username    string
	credentials []webauthn.Credential
}

func (u *passkeyUser) WebAuthnID() []byte                         { return []byte(u.userHandle) }
func (u *passkeyUser) WebAuthnName() string                       { return u.username }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.username }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

// PasskeyItem 前端展示用的 Passkey DTO
type PasskeyItem struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	AuthSource     string   `json:"authSource"`
	Transports     []string `json:"transports"`
	BackupEligible bool     `json:"backupEligible"`
	BackupState    bool     `json:"backupState"`
	LastUsedAt     int64    `json:"lastUsedAt"`
	CreatedAt      int64    `json:"createdAt"`
}

// PasskeyBeginResponse 开始注册/登录时的返回结构
type PasskeyBeginResponse struct {
	SessionID string `json:"sessionId"`
	Options   any    `json:"options"`
}

// PasskeyLoginIdentity Passkey 登录验证通过后的身份信息
type PasskeyLoginIdentity struct {
	Username   string
	AuthSource string
	UserHandle string
}

// PasskeyService 管理后台 Passkey (WebAuthn) 服务
// 注意：Challenge 会话存储在进程内存中，多实例部署时需启用粘性会话（Sticky Session）或替换为共享存储。
type PasskeyService struct {
	logger         *zap.Logger
	repo           *repo.PasskeyRepo
	appCfg         *config.AppConfig
	cfg            *config.PasskeyConfig
	trustedProxies []netip.Prefix
	mu             sync.Mutex
	sessions       map[string]*passkeySession
	lastSweep      time.Time
	handleMu       sync.Mutex
	pendingHandles map[string]string
}

func NewPasskeyService(logger *zap.Logger, db *gorm.DB, appConfig *config.AppConfig) *PasskeyService {
	var pkCfg *config.PasskeyConfig
	if appConfig != nil {
		pkCfg = appConfig.Passkey
	}
	var proxies []netip.Prefix
	if pkCfg != nil {
		proxies = parseTrustedProxies(logger, pkCfg.TrustedProxies)
	}
	return &PasskeyService{
		logger:         logger,
		repo:           repo.NewPasskeyRepo(db),
		appCfg:         appConfig,
		cfg:            pkCfg,
		trustedProxies: proxies,
		sessions:       make(map[string]*passkeySession),
		pendingHandles: make(map[string]string),
	}
}

func parseTrustedProxies(logger *zap.Logger, raw []string) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			if p, err := netip.ParsePrefix(item); err == nil {
				prefixes = append(prefixes, p)
				continue
			}
		} else if addr, err := netip.ParseAddr(item); err == nil {
			prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		if logger != nil {
			logger.Warn("忽略无效的 Passkey TrustedProxies 配置", zap.String("entry", item))
		}
	}
	return prefixes
}

// IsEnabled Passkey 功能是否启用（默认启用，除非配置显式设为 false）
func (s *PasskeyService) IsEnabled() bool {
	if s.cfg != nil && s.cfg.Enabled != nil {
		return *s.cfg.Enabled
	}
	return true
}

// RecentAuthWindow 返回敏感操作（新增/删除 Passkey）要求的近期认证时间窗口
func (s *PasskeyService) RecentAuthWindow() time.Duration {
	mins := defaultRecentAuthMins
	if s.cfg != nil && s.cfg.RecentAuthMinutes > 0 {
		mins = s.cfg.RecentAuthMinutes
	}
	return time.Duration(mins) * time.Minute
}

// HasAnyCredentials 数据库中是否已有至少一个 Passkey 凭据
func (s *PasskeyService) HasAnyCredentials(ctx context.Context) bool {
	count, err := s.repo.CountAll(ctx)
	if err != nil {
		return false
	}
	return count > 0
}

// IsOIDCAllowed 校验 OIDC 用户是否允许绑定或使用 Passkey 登录。
// 由于无法自动同步外部 IdP 的单用户停用/撤权事件，默认禁止 OIDC 账号使用 Passkey，
// 需显式启用 App.Passkey.AllowOIDC 并建议配合 AllowedOIDCUsers 白名单控制单用户授权。
func (s *PasskeyService) IsOIDCAllowed(username string) error {
	if s.cfg == nil || !s.cfg.AllowOIDC {
		return errors.New("出于授权安全考虑，默认禁止 OIDC 账号绑定或使用通行密钥；如需开启请配置 App.Passkey.AllowOIDC")
	}
	if len(s.cfg.AllowedOIDCUsers) > 0 {
		for _, allowed := range s.cfg.AllowedOIDCUsers {
			if strings.TrimSpace(allowed) == username {
				return nil
			}
		}
		return errors.New("该 OIDC 账号不在允许使用通行密钥的白名单中")
	}
	return nil
}

// resolveWebAuthn 从可信配置（而非客户端 Origin 头）确定允许的 RPID 与 RPOrigins。
func (s *PasskeyService) resolveWebAuthn(req *http.Request) (*webauthn.WebAuthn, string, []string, error) {
	displayName := "Pika Monitor"
	var rpID string
	var rpOrigins []string

	if s.cfg != nil {
		if strings.TrimSpace(s.cfg.RPDisplayName) != "" {
			displayName = strings.TrimSpace(s.cfg.RPDisplayName)
		}
		rpID = strings.TrimSpace(s.cfg.RPID)
		if len(s.cfg.RPOrigins) > 0 {
			for _, o := range s.cfg.RPOrigins {
				normalized := normalizeOrigin(o)
				if normalized == "" {
					return nil, "", nil, fmt.Errorf("App.Passkey.RPOrigins 包含无效的来源配置: %q", o)
				}
				rpOrigins = append(rpOrigins, normalized)
			}
		}
	}

	// 若未显式配置 RPOrigins，按安全优先级推导（绝不信任客户端 Origin 请求头）
	if len(rpOrigins) == 0 {
		// 1. 优先从已启用的 OIDC / GitHub 可信 RedirectURL 推导站点 Origin
		rpOrigins = s.originsFromAppConfig()
	}
	if len(rpOrigins) == 0 && req != nil {
		// 2. 若请求来自显式配置的受信任代理，信任其 X-Forwarded-Proto + X-Forwarded-Host
		if origin, host := s.originFromTrustedProxy(req); origin != "" {
			rpOrigins = []string{origin}
			if rpID == "" {
				rpID = host
			}
		}
	}
	if len(rpOrigins) == 0 && req != nil {
		// 3. 本地开发环境仅允许 localhost / 127.0.0.1 的直连 Host
		if origin, host := originFromLocalhost(req); origin != "" {
			rpOrigins = []string{origin}
			if rpID == "" {
				rpID = host
			}
		}
	}

	if rpID == "" && len(rpOrigins) > 0 {
		if parsed, err := url.Parse(rpOrigins[0]); err == nil {
			rpID = parsed.Hostname()
		}
	}

	if rpID == "" || len(rpOrigins) == 0 {
		return nil, "", nil, errors.New("未配置可信的 Passkey 站点来源，请在 config.yaml 中设置 App.Passkey.RPOrigins（及 RPID）")
	}

	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: displayName,
		RPID:          rpID,
		RPOrigins:     rpOrigins,
	})
	if err != nil {
		return nil, "", nil, fmt.Errorf("初始化 WebAuthn 失败: %w", err)
	}
	return wa, rpID, rpOrigins, nil
}

func (s *PasskeyService) originsFromAppConfig() []string {
	if s.appCfg == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var origins []string
	add := func(rawURL string) {
		if o := normalizeOrigin(rawURL); o != "" {
			if _, ok := seen[o]; !ok {
				seen[o] = struct{}{}
				origins = append(origins, o)
			}
		}
	}
	if s.appCfg.OIDC != nil && s.appCfg.OIDC.Enabled {
		add(s.appCfg.OIDC.RedirectURL)
	}
	if s.appCfg.GitHub != nil && s.appCfg.GitHub.Enabled {
		add(s.appCfg.GitHub.RedirectURL)
	}
	return origins
}

func (s *PasskeyService) isTrustedProxy(remoteAddr string) bool {
	if len(s.trustedProxies) == 0 || remoteAddr == "" {
		return false
	}
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, prefix := range s.trustedProxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *PasskeyService) originFromTrustedProxy(req *http.Request) (string, string) {
	if !s.isTrustedProxy(req.RemoteAddr) {
		return "", ""
	}
	host := strings.TrimSpace(req.Header.Get("X-Forwarded-Host"))
	if idx := strings.Index(host, ","); idx >= 0 {
		host = strings.TrimSpace(host[:idx])
	}
	if host == "" {
		host = strings.TrimSpace(req.Host)
	}
	if host == "" {
		return "", ""
	}
	scheme := strings.TrimSpace(req.Header.Get("X-Forwarded-Proto"))
	if idx := strings.Index(scheme, ","); idx >= 0 {
		scheme = strings.TrimSpace(scheme[:idx])
	}
	if scheme != "http" && scheme != "https" {
		if req.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	parsed, err := url.Parse(scheme + "://" + host)
	if err != nil || parsed.Host == "" {
		return "", ""
	}
	return parsed.Scheme + "://" + parsed.Host, parsed.Hostname()
}

func originFromLocalhost(req *http.Request) (string, string) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return "", ""
	}
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	}
	parsed, err := url.Parse(scheme + "://" + host)
	if err != nil || parsed.Host == "" {
		return "", ""
	}
	hostname := strings.ToLower(parsed.Hostname())
	if hostname != "localhost" && hostname != "127.0.0.1" && hostname != "::1" {
		return "", ""
	}
	return parsed.Scheme + "://" + parsed.Host, parsed.Hostname()
}

func normalizeOrigin(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

func (s *PasskeyService) buildWebAuthn(rpID string, rpOrigins []string) (*webauthn.WebAuthn, error) {
	displayName := "Pika Monitor"
	if s.cfg != nil && strings.TrimSpace(s.cfg.RPDisplayName) != "" {
		displayName = strings.TrimSpace(s.cfg.RPDisplayName)
	}
	return webauthn.New(&webauthn.Config{
		RPDisplayName: displayName,
		RPID:          rpID,
		RPOrigins:     rpOrigins,
	})
}

func (s *PasskeyService) saveSession(sess *passkeySession) (string, error) {
	now := time.Now()
	sess.ExpiresAt = now.Add(passkeySessionTTL)

	s.mu.Lock()
	defer s.mu.Unlock()

	if now.Sub(s.lastSweep) >= sessionSweepInterval || len(s.sessions) >= maxPasskeySessions {
		for k, v := range s.sessions {
			if now.After(v.ExpiresAt) {
				delete(s.sessions, k)
			}
		}
		s.lastSweep = now
	}
	if len(s.sessions) >= maxPasskeySessions {
		return "", errors.New("当前通行密钥验证请求过多，请稍后重试")
	}

	id := uuid.NewString()
	s.sessions[id] = sess
	return id, nil
}

func (s *PasskeyService) popSession(id string) (*passkeySession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, errors.New("Passkey 会话不存在或已过期，请重试")
	}
	delete(s.sessions, id)
	if time.Now().After(sess.ExpiresAt) {
		return nil, errors.New("Passkey 会话已过期，请重试")
	}
	return sess, nil
}

func (s *PasskeyService) loadUserCredentials(ctx context.Context, authSource, username string) (*passkeyUser, error) {
	records, err := s.repo.ListByUser(ctx, authSource, username)
	if err != nil {
		return nil, err
	}
	userHandle := ""
	creds := make([]webauthn.Credential, 0, len(records))
	for _, rec := range records {
		if userHandle == "" && rec.UserHandle != "" {
			userHandle = rec.UserHandle
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(rec.CredentialJSON), &c); err != nil {
			s.logger.Warn("反序列化 Passkey 凭据失败", zap.String("id", rec.ID), zap.Error(err))
			continue
		}
		creds = append(creds, c)
	}
	key := authSource + ":" + username
	s.handleMu.Lock()
	if userHandle != "" {
		s.pendingHandles[key] = userHandle
	} else if existing, ok := s.pendingHandles[key]; ok {
		userHandle = existing
	} else {
		userHandle = uuid.NewString()
		s.pendingHandles[key] = userHandle
	}
	s.handleMu.Unlock()
	return &passkeyUser{
		userHandle:  userHandle,
		username:    username,
		credentials: creds,
	}, nil
}

// BeginRegistration 开始注册新 Passkey
func (s *PasskeyService) BeginRegistration(ctx context.Context, authSource, username string, req *http.Request) (*PasskeyBeginResponse, error) {
	if !s.IsEnabled() {
		return nil, errors.New("Passkey 功能未启用")
	}
	if authSource == "" {
		return nil, errors.New("缺少用户认证来源信息，请重新登录")
	}
	if authSource == AuthSourceOIDC {
		if err := s.IsOIDCAllowed(username); err != nil {
			return nil, err
		}
	}
	wa, rpID, rpOrigins, err := s.resolveWebAuthn(req)
	if err != nil {
		return nil, err
	}
	user, err := s.loadUserCredentials(ctx, authSource, username)
	if err != nil {
		return nil, err
	}

	exclusions := make([]protocol.CredentialDescriptor, 0, len(user.credentials))
	for _, cred := range user.credentials {
		exclusions = append(exclusions, cred.Descriptor())
	}

	creation, sessionData, err := wa.BeginRegistration(
		user,
		webauthn.WithExclusions(exclusions),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("生成 Passkey 注册参数失败: %w", err)
	}

	sessionID, err := s.saveSession(&passkeySession{
		Data:       sessionData,
		Username:   username,
		AuthSource: authSource,
		UserHandle: user.userHandle,
		RPID:       rpID,
		RPOrigins:  rpOrigins,
	})
	if err != nil {
		return nil, err
	}

	return &PasskeyBeginResponse{
		SessionID: sessionID,
		Options:   creation.Response,
	}, nil
}

// FinishRegistration 完成 Passkey 注册并持久化
func (s *PasskeyService) FinishRegistration(ctx context.Context, authSource, username, sessionID, name string, rawCredential json.RawMessage) (*PasskeyItem, error) {
	if !s.IsEnabled() {
		return nil, errors.New("Passkey 功能未启用")
	}
	if authSource == AuthSourceOIDC {
		if err := s.IsOIDCAllowed(username); err != nil {
			return nil, err
		}
	}
	sess, err := s.popSession(sessionID)
	if err != nil {
		return nil, err
	}
	if sess.Username != username || sess.AuthSource != authSource {
		return nil, errors.New("Passkey 会话与当前用户不匹配")
	}

	wa, err := s.buildWebAuthn(sess.RPID, sess.RPOrigins)
	if err != nil {
		return nil, err
	}

	user, err := s.loadUserCredentials(ctx, authSource, username)
	if err != nil {
		return nil, err
	}
	user.userHandle = sess.UserHandle

	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(rawCredential))
	if err != nil {
		return nil, fmt.Errorf("解析 Passkey 注册响应失败: %w", err)
	}

	credential, err := wa.CreateCredential(user, *sess.Data, parsed)
	if err != nil {
		return nil, fmt.Errorf("校验 Passkey 注册响应失败: %w", err)
	}

	credJSON, err := json.Marshal(credential)
	if err != nil {
		return nil, fmt.Errorf("序列化 Passkey 凭据失败: %w", err)
	}

	transports := make([]string, 0, len(credential.Transport))
	for _, t := range credential.Transport {
		transports = append(transports, string(t))
	}
	transportsJSON, _ := json.Marshal(transports)

	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		trimmedName = "通行密钥 " + time.Now().Format("2006-01-02 15:04")
	}

	now := time.Now().UnixMilli()
	record := &models.PasskeyCredential{
		ID:             uuid.NewString(),
		UserHandle:     sess.UserHandle,
		AuthSource:     authSource,
		Username:       username,
		Name:           trimmedName,
		CredentialID:   base64.RawURLEncoding.EncodeToString(credential.ID),
		CredentialJSON: string(credJSON),
		Transports:     string(transportsJSON),
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.repo.Create(ctx, record); err != nil {
		return nil, fmt.Errorf("保存 Passkey 失败: %w", err)
	}

	s.logger.Info("用户注册 Passkey 成功",
		zap.String("username", username),
		zap.String("authSource", authSource),
		zap.String("passkeyId", record.ID),
		zap.String("name", record.Name),
	)

	return toPasskeyItem(record), nil
}

// BeginLogin 开始无用户名 Passkey 登录（Discoverable Login）
func (s *PasskeyService) BeginLogin(ctx context.Context, req *http.Request) (*PasskeyBeginResponse, error) {
	if !s.IsEnabled() {
		return nil, errors.New("Passkey 功能未启用")
	}
	count, err := s.repo.CountAll(ctx)
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, errors.New("尚未注册任何通行密钥，请先登录后在系统设置中绑定")
	}

	wa, rpID, rpOrigins, err := s.resolveWebAuthn(req)
	if err != nil {
		return nil, err
	}

	assertion, sessionData, err := wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return nil, fmt.Errorf("生成 Passkey 登录参数失败: %w", err)
	}

	sessionID, err := s.saveSession(&passkeySession{
		Data:      sessionData,
		RPID:      rpID,
		RPOrigins: rpOrigins,
	})
	if err != nil {
		return nil, err
	}

	return &PasskeyBeginResponse{
		SessionID: sessionID,
		Options:   assertion.Response,
	}, nil
}

// FinishLogin 校验 Passkey 登录断言并返回认证成功的用户身份（含认证来源与内部 UserHandle）
func (s *PasskeyService) FinishLogin(ctx context.Context, sessionID string, rawCredential json.RawMessage) (*PasskeyLoginIdentity, error) {
	if !s.IsEnabled() {
		return nil, errors.New("Passkey 功能未启用")
	}
	sess, err := s.popSession(sessionID)
	if err != nil {
		return nil, err
	}

	wa, err := s.buildWebAuthn(sess.RPID, sess.RPOrigins)
	if err != nil {
		return nil, err
	}

	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(rawCredential))
	if err != nil {
		return nil, fmt.Errorf("解析 Passkey 登录响应失败: %w", err)
	}

	var matchedRecord *models.PasskeyCredential

	cred, err := wa.ValidateDiscoverableLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		credID := base64.RawURLEncoding.EncodeToString(rawID)
		rec, err := s.repo.FindByCredentialID(ctx, credID)
		if err != nil {
			return nil, errors.New("未找到对应的通行密钥")
		}
		if len(userHandle) > 0 && rec.UserHandle != "" && string(userHandle) != rec.UserHandle {
			return nil, errors.New("通行密钥归属不匹配")
		}
		matchedRecord = rec
		return s.loadUserCredentials(ctx, rec.AuthSource, rec.Username)
	}, *sess.Data, parsed)
	if err != nil {
		return nil, fmt.Errorf("Passkey 校验失败: %w", err)
	}
	if matchedRecord == nil {
		return nil, errors.New("未找到对应的通行密钥")
	}

	if cred != nil {
		if updatedJSON, err := json.Marshal(cred); err == nil {
			if updateErr := s.repo.UpdateCredentialAfterLogin(
				ctx,
				matchedRecord.ID,
				string(updatedJSON),
				cred.Flags.BackupEligible,
				cred.Flags.BackupState,
				time.Now().UnixMilli(),
			); updateErr != nil {
				s.logger.Warn("更新 Passkey 使用记录失败", zap.String("id", matchedRecord.ID), zap.Error(updateErr))
			}
		}
	}

	return &PasskeyLoginIdentity{
		Username:   matchedRecord.Username,
		AuthSource: matchedRecord.AuthSource,
		UserHandle: matchedRecord.UserHandle,
	}, nil
}

// ListByUser 列出指定认证来源和用户名的所有 Passkey
func (s *PasskeyService) ListByUser(ctx context.Context, authSource, username string) ([]PasskeyItem, error) {
	records, err := s.repo.ListByUser(ctx, authSource, username)
	if err != nil {
		return nil, err
	}
	items := make([]PasskeyItem, 0, len(records))
	for i := range records {
		items = append(items, *toPasskeyItem(&records[i]))
	}
	return items, nil
}

// Rename 重命名用户的指定 Passkey
func (s *PasskeyService) Rename(ctx context.Context, id, authSource, username, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("通行密钥名称不能为空")
	}
	affected, err := s.repo.UpdateName(ctx, id, authSource, username, trimmed)
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New("通行密钥不存在")
	}
	return nil
}

// Delete 删除用户的指定 Passkey
func (s *PasskeyService) Delete(ctx context.Context, id, authSource, username string) error {
	affected, err := s.repo.DeleteByIDAndUser(ctx, id, authSource, username)
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New("通行密钥不存在")
	}
	return nil
}

func toPasskeyItem(rec *models.PasskeyCredential) *PasskeyItem {
	var transports []string
	if rec.Transports != "" {
		_ = json.Unmarshal([]byte(rec.Transports), &transports)
	}
	if transports == nil {
		transports = []string{}
	}
	return &PasskeyItem{
		ID:             rec.ID,
		Name:           rec.Name,
		AuthSource:     rec.AuthSource,
		Transports:     transports,
		BackupEligible: rec.BackupEligible,
		BackupState:    rec.BackupState,
		LastUsedAt:     rec.LastUsedAt,
		CreatedAt:      rec.CreatedAt,
	}
}
