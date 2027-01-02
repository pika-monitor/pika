package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/pika-monitor/pika/internal/metric"
	"github.com/pika-monitor/pika/internal/protocol"
)

func TestSanitizePublicLatestMetricsDoesNotMutateCachedSnapshot(t *testing.T) {
	original := &metric.LatestMetrics{
		Host: &protocol.HostInfoData{
			Hostname:             "pve-internal-01",
			KernelVersion:        "6.8.12-10-pve",
			VirtualizationSystem: "kvm",
			VirtualizationRole:   "host",
			Platform:             "debian",
			Uptime:               12345,
		},
		NetworkInterfaces: []protocol.NetworkData{
			{Interface: "eth0"},
			{Interface: "wg-dr"},
		},
		NetworkConnection: &protocol.NetworkConnectionData{
			Established: 303,
			Listen:      12,
		},
		Monitors: []protocol.MonitorData{
			{
				MonitorId: "mon-1",
				Target:    "https://license.termark.app/api/health",
				Status:    "up",
				Error:     "dial tcp 10.0.0.5:443 refused",
				Message:   "internal detail",
			},
		},
	}

	snap := original.Snapshot()
	sanitizePublicLatestMetrics(snap)

	if snap.NetworkInterfaces != nil {
		t.Fatalf("expected NetworkInterfaces nil, got %+v", snap.NetworkInterfaces)
	}
	if snap.NetworkConnection != nil {
		t.Fatalf("expected NetworkConnection nil, got %+v", snap.NetworkConnection)
	}
	if snap.Host == nil || snap.Host.Hostname != "" || snap.Host.KernelVersion != "" || snap.Host.VirtualizationSystem != "" || snap.Host.VirtualizationRole != "" {
		t.Fatalf("sensitive host fields leaked: %+v", snap.Host)
	}
	if snap.Host.Platform != "debian" || snap.Host.Uptime != 12345 {
		t.Fatalf("public host fields dropped: %+v", snap.Host)
	}
	if len(snap.Monitors) != 1 || snap.Monitors[0].Target != "" || snap.Monitors[0].Error != "" || snap.Monitors[0].Message != "" {
		t.Fatalf("sensitive monitor fields leaked: %+v", snap.Monitors)
	}

	// 确认原始缓存对象未被污染，已认证用户仍可见完整字段。
	if original.Host.Hostname != "pve-internal-01" || original.Host.KernelVersion != "6.8.12-10-pve" {
		t.Fatalf("original host mutated: %+v", original.Host)
	}
	if original.Monitors[0].Target != "https://license.termark.app/api/health" {
		t.Fatalf("original monitor target mutated: %+v", original.Monitors[0])
	}
}

func TestGetAvailableNetworkInterfacesRequiresAuth(t *testing.T) {
	h := &AgentHandler{}
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/agents/test-id/network-interfaces", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := h.GetAvailableNetworkInterfaces(c)
	if err == nil {
		t.Fatal("expected unauthenticated request to be rejected")
	}
}
