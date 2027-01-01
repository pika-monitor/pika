package handler

import (
	"encoding/json"
	"net/http"

	"github.com/go-orz/orz"
	"github.com/labstack/echo/v5"
	"github.com/pika-monitor/pika/internal/service"
)

type PasskeyHandler struct {
	passkeyService *service.PasskeyService
	accountService *service.AccountService
}

func NewPasskeyHandler(passkeyService *service.PasskeyService, accountService *service.AccountService) *PasskeyHandler {
	return &PasskeyHandler{
		passkeyService: passkeyService,
		accountService: accountService,
	}
}

// BeginLogin 开始 Passkey 登录（公开接口）
func (h *PasskeyHandler) BeginLogin(c *echo.Context) error {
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

// FinishLogin 完成 Passkey 登录（公开接口）
func (h *PasskeyHandler) FinishLogin(c *echo.Context) error {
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

// List 获取当前用户的 Passkey 列表
func (h *PasskeyHandler) List(c *echo.Context) error {
	username, ok := c.Get("username").(string)
	if !ok || username == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "未登录")
	}

	items, err := h.passkeyService.ListByUsername(c.Request().Context(), username)
	if err != nil {
		return err
	}
	return orz.Ok(c, items)
}

// BeginRegister 开始注册 Passkey
func (h *PasskeyHandler) BeginRegister(c *echo.Context) error {
	username, ok := c.Get("username").(string)
	if !ok || username == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "未登录")
	}

	resp, err := h.passkeyService.BeginRegistration(c.Request().Context(), username, c.Request())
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

// FinishRegister 完成 Passkey 注册
func (h *PasskeyHandler) FinishRegister(c *echo.Context) error {
	username, ok := c.Get("username").(string)
	if !ok || username == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "未登录")
	}

	var req PasskeyFinishRegisterRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}

	item, err := h.passkeyService.FinishRegistration(c.Request().Context(), username, req.SessionID, req.Name, req.Credential)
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
	username, ok := c.Get("username").(string)
	if !ok || username == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "未登录")
	}
	id := c.Param("id")

	var req PasskeyRenameRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}

	if err := h.passkeyService.Rename(c.Request().Context(), id, username, req.Name); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, orz.Map{})
}

// Delete 删除 Passkey
func (h *PasskeyHandler) Delete(c *echo.Context) error {
	username, ok := c.Get("username").(string)
	if !ok || username == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "未登录")
	}
	id := c.Param("id")

	if err := h.passkeyService.Delete(c.Request().Context(), id, username); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return orz.Ok(c, orz.Map{})
}
