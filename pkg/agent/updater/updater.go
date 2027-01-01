package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/minio/selfupdate"
	"github.com/pika-monitor/pika/pkg/agent/config"
)

// ExitCodeRestart 自动更新完成后的专用退出码。
// 配合 systemd SuccessExitStatus=42 与 RestartForceExitStatus=42，
// 既不会被记为失败，又会可靠触发服务管理器拉起新版本。
const ExitCodeRestart = 42

// maxUpdateBinarySize 限制单次更新包最大下载体积（128 MiB），防止异常响应耗尽内存。
const maxUpdateBinarySize = 128 << 20

// VersionInfo 版本信息
type VersionInfo struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256,omitempty"`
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

// SetBeforeRestart 注册更新完成退出前的优雅停机回调（如取消上下文并等待 WebSocket 关闭）。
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

	// 下载并应用新版本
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

// downloadAndVerify 下载更新包并校验实际大小、目标平台二进制格式及可选 SHA256 校验和。
func (u *Updater) downloadAndVerify(ctx context.Context, downloadURL, expectedSHA256, goos, goarch string) ([]byte, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("构造下载请求失败: %w", err)
	}
	resp, err := u.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("HTTP 状态码: %d", resp.StatusCode)
	}
	if resp.ContentLength > maxUpdateBinarySize {
		return nil, nil, fmt.Errorf("更新包超过最大允许大小 (%d 字节)", maxUpdateBinarySize)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateBinarySize+1))
	if err != nil {
		return nil, nil, fmt.Errorf("读取更新包失败: %w", err)
	}
	if len(data) == 0 {
		return nil, nil, fmt.Errorf("更新包内容为空")
	}
	if int64(len(data)) > maxUpdateBinarySize {
		return nil, nil, fmt.Errorf("更新包超过最大允许大小 (%d 字节)", maxUpdateBinarySize)
	}

	if err := validateBinaryFormat(data, goos, goarch); err != nil {
		return nil, nil, fmt.Errorf("更新包格式校验失败: %w", err)
	}

	checksumHex := strings.TrimSpace(expectedSHA256)
	if checksumHex == "" {
		checksumHex = strings.TrimSpace(resp.Header.Get("X-Checksum-Sha256"))
	}
	var expectedChecksum []byte
	if checksumHex != "" {
		decoded, err := hex.DecodeString(checksumHex)
		if err != nil || len(decoded) != sha256.Size {
			return nil, nil, fmt.Errorf("无效的 SHA256 校验和格式")
		}
		actual := sha256.Sum256(data)
		if !bytes.Equal(actual[:], decoded) {
			return nil, nil, fmt.Errorf("更新包 SHA256 校验和不匹配")
		}
		expectedChecksum = decoded
	}

	return data, expectedChecksum, nil
}

// validateBinaryFormat 校验下载产物是否符合目标平台可执行文件头格式，防止代理错误页或错误架构覆盖自身。
func validateBinaryFormat(data []byte, goos, goarch string) error {
	switch goos {
	case "linux":
		if len(data) < 20 || !bytes.Equal(data[:4], []byte{0x7f, 'E', 'L', 'F'}) {
			return fmt.Errorf("不是有效的 Linux ELF 可执行文件")
		}
		// 仅对小端 ELF 校验 e_machine 架构（e_ident[5] == 1 表示 ELFDATA2LSB）
		if data[5] == 1 {
			machine := binary.LittleEndian.Uint16(data[18:20])
			if expected, ok := elfMachineForArch(goarch); ok && machine != expected {
				return fmt.Errorf("ELF 架构不匹配: 实际 0x%x, 期望 %s (0x%x)", machine, goarch, expected)
			}
		}
		return nil
	case "darwin":
		if len(data) < 4 {
			return fmt.Errorf("不是有效的 macOS Mach-O 可执行文件")
		}
		magic := binary.BigEndian.Uint32(data[:4])
		switch magic {
		case 0xfeedface, 0xcefaedfe, 0xfeedfacf, 0xcffaedfe, 0xcafebabe, 0xbebafeca:
			return nil
		default:
			return fmt.Errorf("不是有效的 macOS Mach-O 可执行文件")
		}
	case "windows":
		if len(data) < 2 || data[0] != 'M' || data[1] != 'Z' {
			return fmt.Errorf("不是有效的 Windows PE 可执行文件")
		}
		return nil
	default:
		return nil
	}
}

func elfMachineForArch(goarch string) (uint16, bool) {
	switch goarch {
	case "amd64":
		return 0x3e, true // EM_X86_64
	case "arm64":
		return 0xb7, true // EM_AARCH64
	case "arm":
		return 0x28, true // EM_ARM
	case "386":
		return 0x03, true // EM_386
	case "loong64":
		return 0x102, true // EM_LOONGARCH
	default:
		return 0, false
	}
}

// downloadAndUpdate 下载并更新
func (u *Updater) downloadAndUpdate(ctx context.Context, versionInfo *VersionInfo) error {
	slog.Info("下载新版本", "version", versionInfo.Version)

	downloadURL := u.cfg.GetDownloadURL()
	data, checksum, err := u.downloadAndVerify(ctx, downloadURL, versionInfo.SHA256, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}

	opts := selfupdate.Options{}
	if len(checksum) > 0 {
		opts.Checksum = checksum
	}
	if err := selfupdate.Apply(bytes.NewReader(data), opts); err != nil {
		return fmt.Errorf("应用更新失败: %w", err)
	}

	slog.Info("更新成功，正在优雅停止当前连接并等待系统服务重启...", "exitCode", ExitCodeRestart)

	// 退出前优雅停止探针（等待真实清理完成信号，并保留 3 秒超时兜底）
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

	// 使用专用退出码退出，由 systemd SuccessExitStatus=42 + RestartForceExitStatus=42、
	// launchd KeepAlive、Windows Recovery Actions 或 OpenWrt procd respawn 拉起新版本。
	os.Exit(ExitCodeRestart)

	return nil
}
