package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/pika-monitor/pika/internal/config"
	"github.com/pika-monitor/pika/internal/handler"
	"github.com/pika-monitor/pika/internal/models"
	"github.com/pika-monitor/pika/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestPasskeyAdminRoutesRejectAPIKeyAndRequireRecentAuth(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&models.ApiKey{}, &models.PasskeyCredential{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}

	jwtSecret := "0123456789abcdef0123456789abcdef"
	appCfg := &config.AppConfig{
		JWT: config.JWTConfig{
			Secret:       jwtSecret,
			ExpiresHours: 24,
		},
		Users: map[string]string{
			"admin": "$2y$12$dummyhash",
		},
		Passkey: &config.PasskeyConfig{
			RPID:              "pika.example.com",
			RPOrigins:         []string{"https://pika.example.com"},
			RecentAuthMinutes: 15,
		},
	}

	logger := zap.NewNop()
	apiKeySvc := service.NewApiKeyService(logger, db)
	pkSvc := service.NewPasskeyService(logger, db, appCfg)
	accSvc := service.NewAccountService(
		logger,
		service.NewUserService(logger, appCfg),
		service.NewOIDCService(logger, appCfg),
		service.NewGitHubOAuthService(logger, appCfg),
		pkSvc,
		appCfg,
	)
	accHandler := handler.NewAccountHandler(accSvc)
	pkHandler := handler.NewPasskeyHandler(pkSvc, accSvc)

	e := echo.New()
	passkeyGroup := e.Group("/api/admin/passkeys")
	passkeyGroup.Use(JWTAuthMiddleware(accHandler))
	passkeyGroup.GET("", pkHandler.List)
	passkeyGroup.POST("/register/begin", pkHandler.BeginRegister)
	passkeyGroup.PUT("/:id", pkHandler.Rename)
	passkeyGroup.DELETE("/:id", pkHandler.Delete)

	// 1. 创建一个有效的 Admin API Key，确认无法访问任何 Passkey 管理接口
	apiKey, err := apiKeySvc.GenerateApiKey(context.Background(), "admin-key", "admin", "admin")
	if err != nil {
		t.Fatalf("create admin api key failed: %v", err)
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/admin/passkeys"},
		{http.MethodPost, "/api/admin/passkeys/register/begin"},
		{http.MethodDelete, "/api/admin/passkeys/some-id"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+apiKey.Key)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s with Admin API Key: status=%d, want 401", tc.method, tc.path, rec.Code)
		}
	}

	// 2. 签发一个 30 分钟前的旧 JWT：允许查看列表，但拒绝新增和删除 Passkey
	makeJWT := func(issuedAt time.Time) string {
		claims := &service.JWTClaims{
			UserID:     "admin",
			Username:   "admin",
			AuthSource: service.AuthSourceLocal,
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
				IssuedAt:  jwt.NewNumericDate(issuedAt),
				NotBefore: jwt.NewNumericDate(issuedAt),
				Issuer:    "pika",
				Subject:   "admin",
			},
		}
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(jwtSecret))
		if err != nil {
			t.Fatalf("sign jwt: %v", err)
		}
		return tok
	}

	staleJWT := makeJWT(time.Now().Add(-30 * time.Minute))

	reqList := httptest.NewRequest(http.MethodGet, "/api/admin/passkeys", nil)
	reqList.Header.Set("Authorization", "Bearer "+staleJWT)
	recList := httptest.NewRecorder()
	e.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /api/admin/passkeys with stale JWT: status=%d, want 200", recList.Code)
	}

	reqBeginStale := httptest.NewRequest(http.MethodPost, "/api/admin/passkeys/register/begin", nil)
	reqBeginStale.Header.Set("Authorization", "Bearer "+staleJWT)
	recBeginStale := httptest.NewRecorder()
	e.ServeHTTP(recBeginStale, reqBeginStale)
	if recBeginStale.Code != http.StatusForbidden {
		t.Fatalf("POST /register/begin with stale JWT: status=%d, want 403", recBeginStale.Code)
	}

	reqDelStale := httptest.NewRequest(http.MethodDelete, "/api/admin/passkeys/some-id", nil)
	reqDelStale.Header.Set("Authorization", "Bearer "+staleJWT)
	recDelStale := httptest.NewRecorder()
	e.ServeHTTP(recDelStale, reqDelStale)
	if recDelStale.Code != http.StatusForbidden {
		t.Fatalf("DELETE /:id with stale JWT: status=%d, want 403", recDelStale.Code)
	}

	// 3. 近期签发的 JWT 可以正常发起注册
	freshJWT := makeJWT(time.Now())
	reqBeginFresh := httptest.NewRequest(http.MethodPost, "/api/admin/passkeys/register/begin", nil)
	reqBeginFresh.Header.Set("Authorization", "Bearer "+freshJWT)
	recBeginFresh := httptest.NewRecorder()
	e.ServeHTTP(recBeginFresh, reqBeginFresh)
	if recBeginFresh.Code != http.StatusOK {
		t.Fatalf("POST /register/begin with fresh JWT: status=%d, want 200, body=%s", recBeginFresh.Code, recBeginFresh.Body.String())
	}

	// 4. 升级前缺少 AuthSource 或未知 AuthSource 的旧 JWT 必须被所有 Passkey 管理路由拒绝（401）
	makeJWTWithSource := func(src string) string {
		claims := &service.JWTClaims{
			UserID:     "admin",
			Username:   "admin",
			AuthSource: src,
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
				IssuedAt:  jwt.NewNumericDate(time.Now()),
				NotBefore: jwt.NewNumericDate(time.Now()),
				Issuer:    "pika",
				Subject:   "admin",
			},
		}
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(jwtSecret))
		if err != nil {
			t.Fatalf("sign jwt: %v", err)
		}
		return tok
	}

	for _, badSource := range []string{"", "legacy-unknown"} {
		badTok := makeJWTWithSource(badSource)
		for _, tc := range []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/api/admin/passkeys"},
			{http.MethodPut, "/api/admin/passkeys/some-id"},
			{http.MethodPost, "/api/admin/passkeys/register/begin"},
			{http.MethodDelete, "/api/admin/passkeys/some-id"},
		} {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+badTok)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("authSource=%q %s %s: status=%d, want 401", badSource, tc.method, tc.path, rec.Code)
			}
		}
	}
}
