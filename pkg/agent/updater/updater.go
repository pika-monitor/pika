package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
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

// gracefulRestartTimeout 更新完成退出前等待探针清理连接的统一截止时间。
const gracefulRestartTimeout = 3 * time.Second

// VersionInfo 版本信息
type VersionInfo struct {
	Version   string            `json:"version"`
	SHA256    string            `json:"sha256,omitempty"`
	Checksums map[string]string `json:"checksums,omitempty"`
}

// Updater 自动更新器
type Updater struct {
	cfg             *config.Config
	currentVer      string
	httpClient      *http.Client
	executablePath  string
	onBeforeRestart func(ctx context.Context)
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

// SetBeforeRestart 注册更新完成退出前的优雅停机回调（接收统一的超时上下文）。
func (u *Updater) SetBeforeRestart(fn func(ctx context.Context)) {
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

// resolveExpectedChecksum 从版本响应中提取当前平台制品的预期 SHA256（若有）。
func resolveExpectedChecksum(versionInfo *VersionInfo, downloadURL string) string {
	if versionInfo == nil {
		return ""
	}
	if len(versionInfo.Checksums) > 0 {
		if parsed, err := url.Parse(downloadURL); err == nil {
			fname := path.Base(parsed.Path)
			if sum := strings.TrimSpace(versionInfo.Checksums[fname]); sum != "" {
				return sum
			}
		}
	}
	return strings.TrimSpace(versionInfo.SHA256)
}

// DownloadAndVerify 下载更新包并校验实际大小、目标平台可执行文件格式与架构，以及 SHA256 摘要。
// 若 expectedSHA256 与响应头 X-Checksum-Sha256 同时提供，则要求两者一致且与实际下载内容匹配；
// 若两者均缺失（兼容旧服务端），记录兼容日志并仅依赖二进制结构/架构校验。
func (u *Updater) DownloadAndVerify(ctx context.Context, downloadURL, expectedSHA256, goos, goarch string) ([]byte, []byte, error) {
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

	expectedHex := strings.ToLower(strings.TrimSpace(expectedSHA256))
	headerHex := strings.ToLower(strings.TrimSpace(resp.Header.Get("X-Checksum-Sha256")))
	if expectedHex != "" && headerHex != "" && expectedHex != headerHex {
		return nil, nil, fmt.Errorf("版本摘要与下载响应头 X-Checksum-Sha256 不一致")
	}
	checksumHex := expectedHex
	if checksumHex == "" {
		checksumHex = headerHex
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
	} else {
		slog.Warn("服务端未提供 SHA256 摘要，以兼容模式继续（仅完成平台二进制格式与架构校验）")
	}

	return data, expectedChecksum, nil
}

// validateBinaryFormat 使用 Go 标准库 debug/elf、debug/macho、debug/pe 完整解析文件头与目标架构，
// 拦截截断文件、HTTP 200 代理错误页、错误架构与损坏二进制，并支持 macOS Universal 通用二进制。
func validateBinaryFormat(data []byte, goos, goarch string) error {
	r := bytes.NewReader(data)
	switch goos {
	case "linux":
		f, err := elf.NewFile(r)
		if err != nil {
			return fmt.Errorf("无效的 Linux ELF 可执行文件: %w", err)
		}
		defer f.Close()
		if expected, ok := elfMachineForArch(goarch); ok && f.Machine != expected {
			return fmt.Errorf("ELF 架构不匹配: 实际 %s, 期望 %s (%s)", f.Machine, goarch, expected)
		}
		return nil
	case "darwin":
		expectedCPU, checkCPU := machoCPUForArch(goarch)
		// 先检查是否为 macOS Universal (Fat) 通用二进制
		if fat, fatErr := macho.NewFatFile(r); fatErr == nil {
			defer fat.Close()
			if !checkCPU {
				return nil
			}
			for _, arch := range fat.Arches {
				if arch.Cpu == expectedCPU {
					return nil
				}
			}
			return fmt.Errorf("macOS 通用二进制不包含目标架构 %s (%s)", goarch, expectedCPU)
		}
		// 单架构 Mach-O
		r.Reset(data)
		f, err := macho.NewFile(r)
		if err != nil {
			return fmt.Errorf("无效的 macOS Mach-O 可执行文件: %w", err)
		}
		defer f.Close()
		if checkCPU && f.Cpu != expectedCPU {
			return fmt.Errorf("Mach-O 架构不匹配: 实际 %s, 期望 %s (%s)", f.Cpu, goarch, expectedCPU)
		}
		return nil
	case "windows":
		f, err := pe.NewFile(r)
		if err != nil {
			return fmt.Errorf("无效的 Windows PE 可执行文件: %w", err)
		}
		defer f.Close()
		if expected, ok := peMachineForArch(goarch); ok && f.Machine != expected {
			return fmt.Errorf("PE 架构不匹配: 实际 0x%x, 期望 %s (0x%x)", f.Machine, goarch, expected)
		}
		return nil
	default:
		return nil
	}
}

func elfMachineForArch(goarch string) (elf.Machine, bool) {
	switch goarch {
	case "amd64":
		return elf.EM_X86_64, true
	case "arm64":
		return elf.EM_AARCH64, true
	case "arm":
		return elf.EM_ARM, true
	case "386":
		return elf.EM_386, true
	case "loong64":
		return elf.EM_LOONGARCH, true
	default:
		return 0, false
	}
}

func machoCPUForArch(goarch string) (macho.Cpu, bool) {
	switch goarch {
	case "amd64":
		return macho.CpuAmd64, true
	case "arm64":
		return macho.CpuArm64, true
	default:
		return 0, false
	}
}

func peMachineForArch(goarch string) (uint16, bool) {
	switch goarch {
	case "amd64":
		return pe.IMAGE_FILE_MACHINE_AMD64, true
	case "arm64":
		return pe.IMAGE_FILE_MACHINE_ARM64, true
	case "386":
		return pe.IMAGE_FILE_MACHINE_I386, true
	default:
		return 0, false
	}
}

// applyUpdateToTarget 校验并替换目标二进制文件（供生产与集成测试复用）。
func (u *Updater) applyUpdateToTarget(ctx context.Context, downloadURL, expectedSHA256, goos, goarch, targetPath string) error {
	data, checksum, err := u.DownloadAndVerify(ctx, downloadURL, expectedSHA256, goos, goarch)
	if err != nil {
		return err
	}

	opts := selfupdate.Options{
		TargetPath: targetPath,
	}
	if len(checksum) > 0 {
		opts.Checksum = checksum
	}
	if err := selfupdate.Apply(bytes.NewReader(data), opts); err != nil {
		return fmt.Errorf("应用更新失败: %w", err)
	}
	return nil
}

// downloadAndUpdate 下载并更新
func (u *Updater) downloadAndUpdate(ctx context.Context, versionInfo *VersionInfo) error {
	slog.Info("下载新版本", "version", versionInfo.Version)

	downloadURL := u.cfg.GetDownloadURL()
	expectedSHA256 := resolveExpectedChecksum(versionInfo, downloadURL)
	if err := u.applyUpdateToTarget(ctx, downloadURL, expectedSHA256, runtime.GOOS, runtime.GOARCH, ""); err != nil {
		return err
	}

	slog.Info("更新成功，正在优雅停止当前连接并等待系统服务重启...", "exitCode", ExitCodeRestart)

	// 退出前使用统一截止时间等待探针清理连接
	if u.onBeforeRestart != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), gracefulRestartTimeout)
		defer cancel()
		u.onBeforeRestart(stopCtx)
	}

	// 使用专用退出码退出，由 systemd SuccessExitStatus=42 + RestartForceExitStatus=42、
	// launchd KeepAlive、Windows Recovery Actions 或 OpenWrt procd respawn 拉起新版本。
	os.Exit(ExitCodeRestart)

	return nil
}
