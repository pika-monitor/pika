package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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

const passkeySessionTTL = 5 * time.Minute

type passkeySession struct {
	Data      *webauthn.SessionData
	Username  string
	RPID      string
	RPOrigins []string
	ExpiresAt time.Time
}

// passkeyUser 实现 webauthn.User 接口
type passkeyUser struct {
	username    string
	credentials []webauthn.Credential
}

func (u *passkeyUser) WebAuthnID() []byte                         { return []byte(u.username) }
func (u *passkeyUser) WebAuthnName() string                       { return u.username }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.username }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

// PasskeyItem 前端展示用的 Passkey DTO
type PasskeyItem struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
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

// PasskeyService 管理后台 Passkey (WebAuthn) 服务
type PasskeyService struct {
	logger   *zap.Logger
	repo     *repo.PasskeyRepo
	cfg      *config.PasskeyConfig
	mu       sync.Mutex
	sessions map[string]*passkeySession
}

func NewPasskeyService(logger *zap.Logger, db *gorm.DB, appConfig *config.AppConfig) *PasskeyService {
	return &PasskeyService{
		logger:   logger,
		repo:     repo.NewPasskeyRepo(db),
		cfg:      appConfig.Passkey,
		sessions: make(map[string]*passkeySession),
	}
}

// IsEnabled Passkey 功能是否启用（默认启用，除非配置显式设为 false）
func (s *PasskeyService) IsEnabled() bool {
	if s.cfg != nil && s.cfg.Enabled != nil {
		return *s.cfg.Enabled
	}
	return true
}

// HasAnyCredentials 数据库中是否已有至少一个 Passkey 凭据
func (s *PasskeyService) HasAnyCredentials(ctx context.Context) bool {
	count, err := s.repo.CountAll(ctx)
	if err != nil {
		return false
	}
	return count > 0
}

// resolveWebAuthn 根据配置和当前 HTTP 请求构造 WebAuthn 实例
func (s *PasskeyService) resolveWebAuthn(req *http.Request) (*webauthn.WebAuthn, string, []string, error) {
	displayName := "Pika Monitor"
	var rpID string
	var rpOrigins []string

	if s.cfg != nil {
		if strings.TrimSpace(s.cfg.RPDisplayName) != "" {
			displayName = strings.TrimSpace(s.cfg.RPDisplayName)
		}
		rpID = strings.TrimSpace(s.cfg.RPID)
		for _, o := range s.cfg.RPOrigins {
			if trimmed := strings.TrimSpace(o); trimmed != "" {
				rpOrigins = append(rpOrigins, trimmed)
			}
		}
	}

	inferredOrigin, inferredHost := inferOriginAndHost(req)
	if rpID == "" {
		rpID = inferredHost
	}
	if len(rpOrigins) == 0 && inferredOrigin != "" {
		rpOrigins = []string{inferredOrigin}
	}

	if rpID == "" || len(rpOrigins) == 0 {
		return nil, "", nil, errors.New("无法确定 WebAuthn RPID 或 Origin，请检查访问域名或配置 App.Passkey")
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

func inferOriginAndHost(req *http.Request) (string, string) {
	if req == nil {
		return "", ""
	}
	if origin := strings.TrimSpace(req.Header.Get("Origin")); origin != "" {
		if parsed, err := url.Parse(origin); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			return parsed.Scheme + "://" + parsed.Host, parsed.Hostname()
		}
	}
	host := strings.TrimSpace(req.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(req.Host)
	}
	if host == "" {
		return "", ""
	}
	scheme := strings.TrimSpace(req.Header.Get("X-Forwarded-Proto"))
	if scheme == "" {
		if req.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	parsed, err := url.Parse(scheme + "://" + host)
	if err != nil {
		return "", ""
	}
	return parsed.Scheme + "://" + parsed.Host, parsed.Hostname()
}

func (s *PasskeyService) saveSession(sess *passkeySession) string {
	id := uuid.NewString()
	sess.ExpiresAt = time.Now().Add(passkeySessionTTL)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.sessions {
		if now.After(v.ExpiresAt) {
			delete(s.sessions, k)
		}
	}
	s.sessions[id] = sess
	return id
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

func (s *PasskeyService) loadUserCredentials(ctx context.Context, username string) (*passkeyUser, error) {
	records, err := s.repo.ListByUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	creds := make([]webauthn.Credential, 0, len(records))
	for _, rec := range records {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(rec.CredentialJSON), &c); err != nil {
			s.logger.Warn("反序列化 Passkey 凭据失败", zap.String("id", rec.ID), zap.Error(err))
			continue
		}
		creds = append(creds, c)
	}
	return &passkeyUser{
		username:    username,
		credentials: creds,
	}, nil
}

// BeginRegistration 开始注册新 Passkey
func (s *PasskeyService) BeginRegistration(ctx context.Context, username string, req *http.Request) (*PasskeyBeginResponse, error) {
	if !s.IsEnabled() {
		return nil, errors.New("Passkey 功能未启用")
	}
	wa, rpID, rpOrigins, err := s.resolveWebAuthn(req)
	if err != nil {
		return nil, err
	}
	user, err := s.loadUserCredentials(ctx, username)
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
			UserVerification: protocol.VerificationPreferred,
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("生成 Passkey 注册参数失败: %w", err)
	}

	sessionID := s.saveSession(&passkeySession{
		Data:      sessionData,
		Username:  username,
		RPID:      rpID,
		RPOrigins: rpOrigins,
	})

	return &PasskeyBeginResponse{
		SessionID: sessionID,
		Options:   creation.Response,
	}, nil
}

// FinishRegistration 完成 Passkey 注册并持久化
func (s *PasskeyService) FinishRegistration(ctx context.Context, username, sessionID, name string, rawCredential json.RawMessage) (*PasskeyItem, error) {
	if !s.IsEnabled() {
		return nil, errors.New("Passkey 功能未启用")
	}
	sess, err := s.popSession(sessionID)
	if err != nil {
		return nil, err
	}
	if sess.Username != username {
		return nil, errors.New("Passkey 会话与当前用户不匹配")
	}

	wa, err := s.buildWebAuthn(sess.RPID, sess.RPOrigins)
	if err != nil {
		return nil, err
	}

	user, err := s.loadUserCredentials(ctx, username)
	if err != nil {
		return nil, err
	}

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
		webauthn.WithUserVerification(protocol.VerificationPreferred),
	)
	if err != nil {
		return nil, fmt.Errorf("生成 Passkey 登录参数失败: %w", err)
	}

	sessionID := s.saveSession(&passkeySession{
		Data:      sessionData,
		RPID:      rpID,
		RPOrigins: rpOrigins,
	})

	return &PasskeyBeginResponse{
		SessionID: sessionID,
		Options:   assertion.Response,
	}, nil
}

// FinishLogin 校验 Passkey 登录断言并返回认证成功的用户名
func (s *PasskeyService) FinishLogin(ctx context.Context, sessionID string, rawCredential json.RawMessage) (string, error) {
	if !s.IsEnabled() {
		return "", errors.New("Passkey 功能未启用")
	}
	sess, err := s.popSession(sessionID)
	if err != nil {
		return "", err
	}

	wa, err := s.buildWebAuthn(sess.RPID, sess.RPOrigins)
	if err != nil {
		return "", err
	}

	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(rawCredential))
	if err != nil {
		return "", fmt.Errorf("解析 Passkey 登录响应失败: %w", err)
	}

	var matchedRecord *models.PasskeyCredential
	var matchedUsername string

	cred, err := wa.ValidateDiscoverableLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		credID := base64.RawURLEncoding.EncodeToString(rawID)
		rec, err := s.repo.FindByCredentialID(ctx, credID)
		if err != nil {
			return nil, errors.New("未找到对应的通行密钥")
		}
		matchedRecord = rec
		matchedUsername = rec.Username
		return s.loadUserCredentials(ctx, rec.Username)
	}, *sess.Data, parsed)
	if err != nil {
		return "", fmt.Errorf("Passkey 校验失败: %w", err)
	}

	if matchedRecord != nil && cred != nil {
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

	return matchedUsername, nil
}

// ListByUsername 列出用户的所有 Passkey
func (s *PasskeyService) ListByUsername(ctx context.Context, username string) ([]PasskeyItem, error) {
	records, err := s.repo.ListByUsername(ctx, username)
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
func (s *PasskeyService) Rename(ctx context.Context, id, username, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("通行密钥名称不能为空")
	}
	affected, err := s.repo.UpdateName(ctx, id, username, trimmed)
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New("通行密钥不存在")
	}
	return nil
}

// Delete 删除用户的指定 Passkey
func (s *PasskeyService) Delete(ctx context.Context, id, username string) error {
	affected, err := s.repo.DeleteByIDAndUsername(ctx, id, username)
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
		Transports:     transports,
		BackupEligible: rec.BackupEligible,
		BackupState:    rec.BackupState,
		LastUsedAt:     rec.LastUsedAt,
		CreatedAt:      rec.CreatedAt,
	}
}
