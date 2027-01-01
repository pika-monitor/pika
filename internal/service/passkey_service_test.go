package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/pika-monitor/pika/internal/config"
	"github.com/pika-monitor/pika/internal/models"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func newTestPasskeyService(t *testing.T, cfg *config.PasskeyConfig) *PasskeyService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&models.PasskeyCredential{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	return NewPasskeyService(zap.NewNop(), db, &config.AppConfig{
		Passkey: cfg,
	})
}

func TestPasskeyService_IsEnabled(t *testing.T) {
	svc := newTestPasskeyService(t, nil)
	if !svc.IsEnabled() {
		t.Fatalf("expected passkey enabled by default")
	}

	disabled := false
	svcDisabled := newTestPasskeyService(t, &config.PasskeyConfig{Enabled: &disabled})
	if svcDisabled.IsEnabled() {
		t.Fatalf("expected passkey disabled when explicitly configured false")
	}
}

func TestInferOriginAndHost(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://internal:8080/api/auth/passkey/login/begin", nil)
	req.Header.Set("Origin", "https://pika.example.com")
	origin, host := inferOriginAndHost(req)
	if origin != "https://pika.example.com" || host != "pika.example.com" {
		t.Fatalf("unexpected origin/host: %q / %q", origin, host)
	}

	req2 := httptest.NewRequest(http.MethodPost, "http://localhost:1889/api/auth/passkey/login/begin", nil)
	origin2, host2 := inferOriginAndHost(req2)
	if origin2 != "http://localhost:1889" || host2 != "localhost" {
		t.Fatalf("unexpected fallback origin/host: %q / %q", origin2, host2)
	}
}

func TestPasskeyService_BeginRegistrationAndLoginNoCreds(t *testing.T) {
	svc := newTestPasskeyService(t, nil)
	ctx := context.Background()

	req := httptest.NewRequest(http.MethodPost, "http://localhost:1889/api/admin/passkeys/register/begin", nil)
	req.Header.Set("Origin", "http://localhost:1889")

	beginReg, err := svc.BeginRegistration(ctx, "admin", req)
	if err != nil {
		t.Fatalf("BeginRegistration failed: %v", err)
	}
	if beginReg.SessionID == "" || beginReg.Options == nil {
		t.Fatalf("expected non-empty sessionId and options")
	}

	_, err = svc.BeginLogin(ctx, req)
	if err == nil {
		t.Fatalf("expected BeginLogin to fail when no passkeys exist")
	}
}
