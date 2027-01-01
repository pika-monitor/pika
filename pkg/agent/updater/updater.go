package updater

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/minio/selfupdate"
	"github.com/pika-monitor/pika/pkg/agent/config"
)

// ExitCodeRestart 自动更新完成后的专用退出码。
// 配合 systemd RestartForceExitStatus=42，用于区分“正常自动更新重启”与“异常崩溃 (status=1)”。
const ExitCodeRestart = 42

// VersionInfo 版本信息
type VersionInfo struct {
	Version string `json:"version"`
}

// Updater 自动更新器
type Updater struct {
	cfg             *config.Config
	currentVer      string
	httpClient      *http.Client
	executablePath  string
	onBeforeRestart func()
}

// New 创建更新器
func New(cfg *config.Config, currentVer string) (*Updater, error) {
	execPath, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("获取可执行文件路径失败: %w", err)
	}

	// 创建 HTTP 客户端，根据配置决定是否跳过证书验证
	httpClient := &http.Client{
		Timeout: 60 * time.Second,
	}
	if cfg.Server.InsecureSkipVerify {
		httpClient.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		}
	}

	return &Updater{
		cfg:            cfg,
		currentVer:     currentVer,
		httpClient:     httpClient,
		executablePath: execPath,
	}, nil
}

// SetBeforeRestart 注册更新完成退出前的优雅停机回调（如关闭 WebSocket、刷盘日志）。
func (u *Updater) SetBeforeRestart(fn func()) {
	u.onBeforeRestart = fn
}

// Start 启动自动更新检查
func (u *Updater) Start(ctx context.Context) {
	if !u.cfg.AutoUpdate.Enabled {
		slog.Info("自动更新已禁用")
		return
	}

	slog.Info("自动更新已启用", "check_interval", u.cfg.GetUpdateCheckInterval())

	// 立即检查一次
	u.CheckAndUpdateContext(ctx)

	// 定时检查
	ticker := time.NewTicker(u.cfg.GetUpdateCheckInterval())
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			u.CheckAndUpdateContext(ctx)
		case <-ctx.Done():
			slog.Info("停止自动更新检查")
			return
		}
	}
}

// CheckAndUpdate 检查并更新（供 CLI 调用）
func (u *Updater) CheckAndUpdate() {
	u.CheckAndUpdateContext(context.Background())
}

// CheckAndUpdateContext 带上下文取消的检查并更新
func (u *Updater) CheckAndUpdateContext(ctx context.Context) {
	slog.Debug("检查更新...")

	// 获取最新版本信息
	versionInfo, err := u.fetchLatestVersion(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		slog.Warn("获取版本信息失败", "error", err)
		return
	}

	targetVer := strings.TrimSpace(versionInfo.Version)
	if targetVer == "" || targetVer == "dev" {
		slog.Debug("跳过开发版或空版本号自动更新", "remote_version", targetVer, "current_version", u.currentVer)
		return
	}

	// 比较版本
	if targetVer == u.currentVer {
		slog.Debug("当前已是最新版本", "version", u.currentVer)
		return
	}

	slog.Info("发现新版本", "new_version", targetVer, "current_version", u.currentVer)

	// 下载新版本
	if err := u.downloadAndUpdate(ctx, versionInfo); err != nil {
		if ctx.Err() != nil {
			return
		}
		slog.Error("更新失败", "error", err)
		return
	}

	slog.Info("更新成功，将在下次重启时生效")
}

// fetchLatestVersion 获取最新版本信息
func (u *Updater) fetchLatestVersion(ctx context.Context) (*VersionInfo, error) {
	latestVersionURL := u.cfg.GetLatestVersionURL()
	return u.checkUpdateWithClient(ctx, latestVersionURL)
}

// checkUpdateWithClient 使用实例的 httpClient 检查更新
func (u *Updater) checkUpdateWithClient(ctx context.Context, latestVersionURL string) (*VersionInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestVersionURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	resp, err := u.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP 状态码: %d", resp.StatusCode)
	}

	var versionInfo VersionInfo
	if err := json.NewDecoder(resp.Body).Decode(&versionInfo); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}

	return &versionInfo, nil
}

// downloadAndUpdate 下载并更新
func (u *Updater) downloadAndUpdate(ctx context.Context, versionInfo *VersionInfo) error {
	slog.Info("下载新版本", "version", versionInfo.Version)

	downloadURL := u.cfg.GetDownloadURL()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return fmt.Errorf("构造下载请求失败: %w", err)
	}
	resp, err := u.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP 状态码: %d", resp.StatusCode)
	}
	if resp.ContentLength == 0 {
		return fmt.Errorf("下载文件为空")
	}

	// 使用 selfupdate 应用更新
	if err := selfupdate.Apply(resp.Body, selfupdate.Options{}); err != nil {
		return fmt.Errorf("应用更新失败: %w", err)
	}

	slog.Info("更新成功，正在优雅停止当前连接并等待系统服务重启...", "exitCode", ExitCodeRestart)

	// 退出前优雅停止探针（发送 WebSocket Close 帧、避免服务端连接状态抖动）
	if u.onBeforeRestart != nil {
		done := make(chan struct{})
		go func() {
			defer close(done)
			u.onBeforeRestart()
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			slog.Warn("优雅停机超时，强制退出以完成重启")
		}
	}

	// 使用专用退出码退出，由 systemd RestartForceExitStatus=42 / Restart、
	// launchd KeepAlive、Windows Recovery Actions 或 OpenWrt procd respawn 拉起新版本。
	os.Exit(ExitCodeRestart)

	return nil
}
