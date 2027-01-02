package handler

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/go-orz/orz"
	"github.com/labstack/echo/v5"
	"github.com/pika-monitor/pika/internal/service"
	"golang.org/x/time/rate"
)

const (
	passkeyLoginRateLimit  = rate.Limit(20.0 / 60.0) // 每 IP 每分钟 20 次
	passkeyLoginRateBurst  = 10
	passkeyLimiterIdleTTL  = 15 * time.Minute
	passkeyLimiterMaxHosts = 2048
)

type ipRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*limiterEntry
	lastClean time.Time
}

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newIPRateLimiter() *ipRateLimiter {
	return &ipRateLimiter{
		limiters: make(map[string]*limiterEntry),
	}
}

func (l *ipRateLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastClean) >= 5*time.Minute || len(l.limiters) >= passkeyLimiterMaxHosts {
		for k, v := range l.limiters {
			if now.Sub(v.lastSeen) > passkeyLimiterIdleTTL {
				delete(l.limiters, k)
			}
		}
		l.lastClean = now
	}

	entry, ok := l.limiters[ip]
	if !ok {
		if len(l.limiters) >= passkeyLimiterMaxHosts {
			return false
		}
		entry = &limiterEntry{
			limiter: rate.NewLimiter(passkeyLoginRateLimit, passkeyLoginRateBurst),
		}
		l.limiters[ip] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}

type PasskeyHandler struct {
	passkeyService *service.PasskeyService
	accountService *service.AccountService
	loginLimiter   *ipRateLimiter
}

func NewPasskeyHandler(passkeyService *service.PasskeyService, accountService *service.AccountService) *PasskeyHandler {
	return &PasskeyHandler{
		passkeyService: passkeyService,
		accountService: accountService,
		loginLimiter:   newIPRateLimiter(),
	}
}

// BeginLogin 开始 Passkey 登录（公开接口，带 IP 限流）
func (h *PasskeyHandler) BeginLogin(c *echo.Context) error {
	if !h.loginLimiter.allow(c.RealIP()) {
		return echo.NewHTTPError(http.StatusTooManyRequests, "请求过于频繁，请稍后再试")
	}
	resp, err := h.accountService.BeginPasskeyLogin(c.Request().Context(), c.Request())
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, resp)
}

type PasskeyFinishLoginRequest struct {
	SessionID  string          `json:"sessionId" validate:"required"`
	Credential json.RawMessage `json:"credential" validate:"required"`
}

// FinishLogin 完成 Passkey 登录（公开接口，带 IP 限流）
func (h *PasskeyHandler) FinishLogin(c *echo.Context) error {
	if !h.loginLimiter.allow(c.RealIP()) {
		return echo.NewHTTPError(http.StatusTooManyRequests, "请求过于频繁，请稍后再试")
	}
	var req PasskeyFinishLoginRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}

	loginResp, err := h.accountService.LoginWithPasskey(c.Request().Context(), req.SessionID, req.Credential)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, loginResp)
}

func extractJWTUser(c *echo.Context) (username, authSource string, issuedAt time.Time, err error) {
	if authType, _ := c.Get("authType").(string); authType != "jwt" {
		return "", "", time.Time{}, echo.NewHTTPError(http.StatusForbidden, "仅支持通过用户登录会话管理通行密钥")
	}
	u, ok := c.Get("username").(string)
	if !ok || u == "" {
		return "", "", time.Time{}, echo.NewHTTPError(http.StatusUnauthorized, "未登录")
	}
	src, _ := c.Get("authSource").(string)
	switch src {
	case service.AuthSourceLocal, service.AuthSourceGitHub, service.AuthSourceOIDC:
	default:
		return "", "", time.Time{}, echo.NewHTTPError(http.StatusUnauthorized, "登录会话缺少有效认证来源，请重新登录后再管理通行密钥")
	}
	iat, _ := c.Get("authIssuedAt").(time.Time)
	return u, src, iat, nil
}

func (h *PasskeyHandler) requireRecentAuth(issuedAt time.Time) error {
	window := h.passkeyService.RecentAuthWindow()
	if issuedAt.IsZero() || time.Since(issuedAt) > window {
		return echo.NewHTTPError(http.StatusForbidden, "为保障账户安全，请重新登录后再添加或删除通行密钥")
	}
	return nil
}

// List 获取当前用户的 Passkey 列表
func (h *PasskeyHandler) List(c *echo.Context) error {
	username, authSource, _, err := extractJWTUser(c)
	if err != nil {
		return err
	}

	items, err := h.passkeyService.ListByUser(c.Request().Context(), authSource, username)
	if err != nil {
		return err
	}
	return orz.Ok(c, items)
}

// BeginRegister 开始注册 Passkey（要求近期认证）
func (h *PasskeyHandler) BeginRegister(c *echo.Context) error {
	username, authSource, issuedAt, err := extractJWTUser(c)
	if err != nil {
		return err
	}
	if err := h.requireRecentAuth(issuedAt); err != nil {
		return err
	}

	resp, err := h.passkeyService.BeginRegistration(c.Request().Context(), authSource, username, c.Request())
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, resp)
}

type PasskeyFinishRegisterRequest struct {
	SessionID  string          `json:"sessionId" validate:"required"`
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential" validate:"required"`
}

// FinishRegister 完成 Passkey 注册（要求近期认证）
func (h *PasskeyHandler) FinishRegister(c *echo.Context) error {
	username, authSource, issuedAt, err := extractJWTUser(c)
	if err != nil {
		return err
	}
	if err := h.requireRecentAuth(issuedAt); err != nil {
		return err
	}

	var req PasskeyFinishRegisterRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}

	item, err := h.passkeyService.FinishRegistration(c.Request().Context(), authSource, username, req.SessionID, req.Name, req.Credential)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, item)
}

type PasskeyRenameRequest struct {
	Name string `json:"name" validate:"required"`
}

// Rename 重命名 Passkey
func (h *PasskeyHandler) Rename(c *echo.Context) error {
	username, authSource, _, err := extractJWTUser(c)
	if err != nil {
		return err
	}
	id := c.Param("id")

	var req PasskeyRenameRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}

	if err := h.passkeyService.Rename(c.Request().Context(), id, authSource, username, req.Name); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, orz.Map{})
}

// Delete 删除 Passkey（要求近期认证）
func (h *PasskeyHandler) Delete(c *echo.Context) error {
	username, authSource, issuedAt, err := extractJWTUser(c)
	if err != nil {
		return err
	}
	if err := h.requireRecentAuth(issuedAt); err != nil {
		return err
	}
	id := c.Param("id")

	if err := h.passkeyService.Delete(c.Request().Context(), id, authSource, username); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, orz.Map{})
}
