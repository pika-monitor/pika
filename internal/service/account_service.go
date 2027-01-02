package service

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-errors/errors"
	"github.com/golang-jwt/jwt/v5"
	"github.com/pika-monitor/pika/internal/config"
	"go.uber.org/zap"
)

func NewAccountService(logger *zap.Logger, userService *UserService, oidcService *OIDCService, githubService *GitHubOAuthService, passkeyService *PasskeyService, appConfig *config.AppConfig) *AccountService {
	jwtSecret := appConfig.JWT.Secret
	tokenExpireHours := appConfig.JWT.ExpiresHours

	if jwtSecret == "" {
		logger.Fatal("JWT secret cannot be empty")
	}
	if len(jwtSecret) < 32 {
		logger.Warn("JWT secret is too short, should be at least 32 characters for security")
	}
	if tokenExpireHours <= 0 {
		tokenExpireHours = 168 // 默认7天
	}

	service := &AccountService{
		logger:           logger,
		userService:      userService,
		oidcService:      oidcService,
		githubService:    githubService,
		passkeyService:   passkeyService,
		jwtSecret:        jwtSecret,
		tokenExpireHours: tokenExpireHours,
	}
	return service
}

type AccountService struct {
	logger           *zap.Logger
	userService      *UserService
	oidcService      *OIDCService
	githubService    *GitHubOAuthService
	passkeyService   *PasskeyService
	jwtSecret        string
	tokenExpireHours int
}

// JWTClaims JWT 声明
type JWTClaims struct {
	UserID     string `json:"userId"`
	Username   string `json:"username"`
	AuthSource string `json:"authSource,omitempty"`
	jwt.RegisteredClaims
}

// UserInfo 用户信息（简化版）
type UserInfo struct {
	Username string `json:"username"`
}

// LoginResponse 登录响应
type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt int64     `json:"expiresAt"`
	User      *UserInfo `json:"user"`
}

// Login 用户登录（Basic Auth）
func (s *AccountService) Login(ctx context.Context, username, password string) (*LoginResponse, error) {
	// 使用 Basic Auth 验证
	if err := s.userService.ValidateCredentials(ctx, username, password); err != nil {
		return nil, err
	}

	// 生成 JWT token
	token, expiresAt, err := s.generateToken(username, username, AuthSourceLocal)
	if err != nil {
		return nil, err
	}

	s.logger.Info("用户登录成功", zap.String("username", username))

	return &LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User: &UserInfo{
			Username: username,
		},
	}, nil
}

// LoginWithOIDC OIDC 登录
func (s *AccountService) LoginWithOIDC(ctx context.Context, code, state string) (*LoginResponse, error) {
	// 使用 OIDC 验证
	username, nickname, err := s.oidcService.ExchangeCode(ctx, code, state)
	if err != nil {
		return nil, err
	}

	// 生成 JWT token
	token, expiresAt, err := s.generateToken(username, nickname, AuthSourceOIDC)
	if err != nil {
		return nil, err
	}

	s.logger.Info("OIDC 登录成功", zap.String("username", username))

	return &LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User: &UserInfo{
			Username: username,
		},
	}, nil
}

// generateToken 生成 JWT token
func (s *AccountService) generateToken(username, nickname, authSource string) (string, int64, error) {
	expiresAt := time.Now().Add(time.Duration(s.tokenExpireHours) * time.Hour)
	claims := &JWTClaims{
		UserID:     username, // 使用 username 作为 userID
		Username:   username,
		AuthSource: authSource,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    "pika",
			Subject:   username,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		s.logger.Error("生成token失败", zap.Error(err))
		return "", 0, errors.New("生成token失败")
	}

	return tokenString, expiresAt.UnixMilli(), nil
}

// Logout 用户登出
func (s *AccountService) Logout(ctx context.Context, userID string) error {

	s.logger.Info("用户登出成功", zap.String("userID", userID))
	return nil
}

// ValidateToken 验证 JWT token
func (s *AccountService) ValidateToken(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		// 验证签名方法
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("无效的签名方法")
		}
		return []byte(s.jwtSecret), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("无效的token")
}

// AuthConfig 认证配置
type AuthConfig struct {
	OIDCEnabled           bool `json:"oidcEnabled"`
	GitHubEnabled         bool `json:"githubEnabled"`
	PasswordEnabled       bool `json:"passwordEnabled"`
	PasskeyEnabled        bool `json:"passkeyEnabled"`
	PasskeyLoginAvailable bool `json:"passkeyLoginAvailable"`
}

// GetAuthConfig 获取认证配置
func (s *AccountService) GetAuthConfig(ctx context.Context) *AuthConfig {
	passkeyEnabled := s.passkeyService != nil && s.passkeyService.IsEnabled()
	passkeyLoginAvailable := passkeyEnabled && s.passkeyService.HasAnyCredentials(ctx)
	return &AuthConfig{
		OIDCEnabled:           s.oidcService.IsEnabled(),
		GitHubEnabled:         s.githubService.IsEnabled(),
		PasswordEnabled:       s.userService.IsEnabled(),
		PasskeyEnabled:        passkeyEnabled,
		PasskeyLoginAvailable: passkeyLoginAvailable,
	}
}

// ValidateUserAuthorization 校验指定认证来源和用户名是否仍具备管理员登录授权
func (s *AccountService) ValidateUserAuthorization(username, authSource string) error {
	switch authSource {
	case AuthSourceLocal:
		if s.userService == nil || !s.userService.IsEnabled() || !s.userService.HasUser(username) {
			return errors.New("该本地管理员账号已被移除或禁用")
		}
		return nil
	case AuthSourceGitHub:
		if s.githubService == nil || !s.githubService.IsEnabled() {
			return errors.New("GitHub 登录已被禁用")
		}
		if !s.githubService.IsUserAllowed(username) {
			return errors.New("该 GitHub 账号已不在允许登录的白名单中")
		}
		return nil
	case AuthSourceOIDC:
		if s.oidcService == nil || !s.oidcService.IsEnabled() {
			return errors.New("OIDC 登录已被禁用")
		}
		if s.passkeyService != nil {
			return s.passkeyService.IsOIDCAllowed(username)
		}
		return errors.New("OIDC 账号未开启通行密钥授权")
	default:
		return errors.New("未知的认证来源，拒绝登录")
	}
}

// BeginPasskeyLogin 开始 Passkey 登录
func (s *AccountService) BeginPasskeyLogin(ctx context.Context, req *http.Request) (*PasskeyBeginResponse, error) {
	if s.passkeyService == nil || !s.passkeyService.IsEnabled() {
		return nil, errors.New("Passkey 未启用")
	}
	return s.passkeyService.BeginLogin(ctx, req)
}

// LoginWithPasskey 使用 Passkey 完成登录并在重新校验当前授权后签发 JWT
func (s *AccountService) LoginWithPasskey(ctx context.Context, sessionID string, rawCredential json.RawMessage) (*LoginResponse, error) {
	if s.passkeyService == nil || !s.passkeyService.IsEnabled() {
		return nil, errors.New("Passkey 未启用")
	}

	identity, err := s.passkeyService.FinishLogin(ctx, sessionID, rawCredential)
	if err != nil {
		return nil, err
	}

	if err := s.ValidateUserAuthorization(identity.Username, identity.AuthSource); err != nil {
		s.logger.Warn("Passkey 登录被拒绝：管理员授权已失效",
			zap.String("username", identity.Username),
			zap.String("authSource", identity.AuthSource),
			zap.Error(err),
		)
		return nil, err
	}

	token, expiresAt, err := s.generateToken(identity.Username, identity.Username, identity.AuthSource)
	if err != nil {
		return nil, err
	}

	s.logger.Info("Passkey 登录成功",
		zap.String("username", identity.Username),
		zap.String("authSource", identity.AuthSource),
	)

	return &LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User: &UserInfo{
			Username: identity.Username,
		},
	}, nil
}

// OIDCAuthURL OIDC 认证 URL 响应
type OIDCAuthURL struct {
	AuthURL string `json:"authUrl"`
	State   string `json:"state"`
}

// GetOIDCAuthURL 获取 OIDC 认证 URL
func (s *AccountService) GetOIDCAuthURL(ctx context.Context) (*OIDCAuthURL, error) {
	if !s.oidcService.IsEnabled() {
		return nil, errors.New("OIDC 未启用")
	}

	authURL, state, err := s.oidcService.GenerateAuthURL(ctx)
	if err != nil {
		return nil, err
	}

	return &OIDCAuthURL{
		AuthURL: authURL,
		State:   state,
	}, nil
}

// GitHubAuthURL GitHub 认证 URL 响应
type GitHubAuthURL struct {
	AuthURL string `json:"authUrl"`
	State   string `json:"state"`
}

// GetGitHubAuthURL 获取 GitHub 认证 URL
func (s *AccountService) GetGitHubAuthURL() (*GitHubAuthURL, error) {
	if !s.githubService.IsEnabled() {
		return nil, errors.New("GitHub OAuth 未启用")
	}

	authURL, state, err := s.githubService.GenerateAuthURL()
	if err != nil {
		return nil, err
	}

	return &GitHubAuthURL{
		AuthURL: authURL,
		State:   state,
	}, nil
}

// LoginWithGitHub GitHub 登录
func (s *AccountService) LoginWithGitHub(ctx context.Context, code, state string) (*LoginResponse, error) {
	// 使用 GitHub OAuth 验证
	username, nickname, err := s.githubService.ExchangeCode(ctx, code, state)
	if err != nil {
		return nil, err
	}

	// 生成 JWT token
	token, expiresAt, err := s.generateToken(username, nickname, AuthSourceGitHub)
	if err != nil {
		return nil, err
	}

	s.logger.Info("GitHub 登录成功", zap.String("username", username))

	return &LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt,
		User: &UserInfo{
			Username: username,
		},
	}, nil
}
