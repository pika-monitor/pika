package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v5"
	"github.com/pika-monitor/pika/internal/models"
	"github.com/pika-monitor/pika/internal/service"
	"github.com/pika-monitor/pika/pkg/agent/config"
	"github.com/pika-monitor/pika/pkg/agent/updater"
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

func makeTestELF64(machine elf.Machine) []byte {
	hdr := elf.Header64{
		Ident: [elf.EI_NIDENT]byte{
			0x7f, 'E', 'L', 'F',
			byte(elf.ELFCLASS64),
			byte(elf.ELFDATA2LSB),
			byte(elf.EV_CURRENT),
		},
		Type:      uint16(elf.ET_EXEC),
		Machine:   uint16(machine),
		Version:   uint32(elf.EV_CURRENT),
		Ehsize:    64,
		Phentsize: 56,
		Shentsize: 64,
	}
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, &hdr)
	return buf.Bytes()
}

func TestDownloadAgentAndUpdaterChecksumIntegration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.ApiKey{}, &models.Property{}); err != nil {
		t.Fatal(err)
	}

	const agentKey = "valid-agent-key"
	if err := db.Create(&models.ApiKey{ID: "k1", Key: agentKey, Type: "agent", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}

	agentDir := t.TempDir()
	t.Setenv("PIKA_AGENT_DIR", agentDir)

	elfBytes := makeTestELF64(elf.EM_X86_64)
	artifactPath := filepath.Join(agentDir, "pika-agent-linux-amd64")
	if err := os.WriteFile(artifactPath, elfBytes, 0755); err != nil {
		t.Fatal(err)
	}
	expectedSum := sha256.Sum256(elfBytes)
	expectedHex := hex.EncodeToString(expectedSum[:])

	h := &AgentHandler{
		logger:          zap.NewNop(),
		apiKeyService:   service.NewApiKeyService(zap.NewNop(), db),
		propertyService: service.NewPropertyService(zap.NewNop(), db),
	}

	e := echo.New()
	e.GET("/api/agent/version", h.GetAgentVersion)
	e.GET("/api/agent/downloads/:filename", h.DownloadAgent)

	srv := httptest.NewServer(e)
	defer srv.Close()

	// 1. 验证 GetAgentVersion 返回对应平台制品的 checksums
	vResp, err := http.Get(srv.URL + "/api/agent/version")
	if err != nil {
		t.Fatal(err)
	}
	defer vResp.Body.Close()
	var verInfo updater.VersionInfo
	if err := json.NewDecoder(vResp.Body).Decode(&verInfo); err != nil {
		t.Fatal(err)
	}
	if verInfo.Checksums["agent-linux-amd64"] != expectedHex {
		t.Fatalf("version checksum = %q, want %q", verInfo.Checksums["agent-linux-amd64"], expectedHex)
	}

	// 2. 联测真实 DownloadAgent Handler + Updater：摘要匹配通过
	upd, err := updater.New(&config.Config{
		Server: config.ServerConfig{Endpoint: srv.URL, APIKey: agentKey},
	}, "old-ver")
	if err != nil {
		t.Fatal(err)
	}
	downloadURL := srv.URL + "/api/agent/downloads/agent-linux-amd64?key=" + agentKey
	data, checksum, err := upd.DownloadAndVerify(context.Background(), downloadURL, verInfo.Checksums["agent-linux-amd64"], "linux", "amd64")
	if err != nil {
		t.Fatalf("expected matching download & verify to succeed, got %v", err)
	}
	if !bytes.Equal(data, elfBytes) || hex.EncodeToString(checksum) != expectedHex {
		t.Fatalf("downloaded data or checksum mismatch")
	}

	// 3. 联测摘要不匹配：Updater 必须拒绝
	wrongHex := "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	if _, _, err := upd.DownloadAndVerify(context.Background(), downloadURL, wrongHex, "linux", "amd64"); err == nil {
		t.Fatalf("expected mismatched checksum against real handler to fail")
	}

	// 4. 兼容旧服务端（不返回任何摘要头或字段）：仍可通过二进制结构/架构校验
	legacySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(elfBytes)
	}))
	defer legacySrv.Close()
	legacyData, legacyChecksum, err := upd.DownloadAndVerify(context.Background(), legacySrv.URL, "", "linux", "amd64")
	if err != nil {
		t.Fatalf("expected legacy server without checksum to pass binary validation, got %v", err)
	}
	if !bytes.Equal(legacyData, elfBytes) || len(legacyChecksum) != 0 {
		t.Fatalf("unexpected legacy download result")
	}
}
