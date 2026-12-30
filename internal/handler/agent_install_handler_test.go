package handler

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v5"
	"github.com/pika-monitor/pika/internal/models"
	"github.com/pika-monitor/pika/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestGetInstallScript(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.ApiKey{}, &models.Property{}); err != nil {
		t.Fatal(err)
	}
	h := &AgentHandler{apiKeyService: service.NewApiKeyService(zap.NewNop(), db), propertyService: service.NewPropertyService(zap.NewNop(), db)}
	const endpoint = "https://example.org/o'hare/$region"
	const token = "a'b&+$key"
	if err := h.propertyService.SetAgentInstallConfig(context.Background(), models.AgentInstallConfig{ServerURL: endpoint}); err != nil {
		t.Fatal(err)
	}
	keys := []models.ApiKey{{ID: "1", Key: token, Type: "agent"}, {ID: "2", Key: "admin", Type: "admin"}, {ID: "3", Key: "disabled", Type: "agent"}}
	if err := db.Create(&keys).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&keys[2]).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	render := func(key string) (string, error) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/?token="+url.QueryEscape(key), nil)
		err := h.GetInstallScript(echo.New().NewContext(req, rec))
		return rec.Body.String(), err
	}
	for _, key := range []string{"", "unknown", "admin", "disabled"} {
		if body, err := render(key); err == nil || body != "" {
			t.Errorf("expected rejection for %q", key)
		}
	}
	body, err := render(token)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`SERVER_URL='https://example.org/o'"'"'hare/$region'`,
		`AGENT_TOKEN='a'"'"'b&+$key'`,
		`DOWNLOAD_KEY='a%27b%26%2B%24key'`,
		`"${SERVER_URL}/api/agent/downloads/agent-$PLATFORM?key=${DOWNLOAD_KEY}"`,
		`--endpoint "$SERVER_URL" --token "$AGENT_TOKEN"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}
