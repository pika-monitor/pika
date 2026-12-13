package collector

import (
	"regexp"
	"strings"

	"github.com/pika-monitor/pika/internal/protocol"
	"github.com/pika-monitor/pika/pkg/agent/config"
	"github.com/shirou/gopsutil/v4/disk"
)

// 不以 /dev/ 开头但仍是真实存储的文件系统类型
var realFSTypes = map[string]bool{
	"nfs":       true,
	"nfs4":      true,
	"cifs":      true,
	"smbfs":     true,
	"zfs":       true,
	"glusterfs": true,
	"cephfs":    true,
}

// DiskCollector 磁盘监控采集器
type DiskCollector struct {
	config *config.Config
}

// NewDiskCollector 创建磁盘采集器
func NewDiskCollector(cfg *config.Config) *DiskCollector {
	return &DiskCollector{
		config: cfg,
	}
}

// isRealDisk 判断是否为真实存储设备
func isRealDisk(device, fstype string) bool {
	// Windows 盘符
	if len(device) == 2 && device[1] == ':' {
		return true
	}
	// Unix 块设备
	if strings.HasPrefix(device, "/dev/") {
		return true
	}
	// 网络/集群存储
	return realFSTypes[fstype]
}

// macOS APFS 容器内与数据卷共享物理空间的系统辅助卷
var macosSystemVolumes = map[string]bool{
	"Preboot":    true,
	"VM":         true,
	"Update":     true,
	"xarts":      true,
	"iSCPreboot": true,
	"Hardware":   true,
}

// isMacOSRedundant 判断是否为 macOS APFS 冗余系统卷
func isMacOSRedundant(mountPoint, fstype string) bool {
	if fstype != "apfs" {
		return false
	}
	const prefix = "/System/Volumes/"
	if !strings.HasPrefix(mountPoint, prefix) {
		return false
	}
	volumeName := strings.TrimPrefix(mountPoint, prefix)
	return macosSystemVolumes[volumeName]
}

// Collect 采集磁盘数据
// 只采集配置的 DiskInclude 白名单中的挂载点
func (d *DiskCollector) Collect() ([]protocol.DiskData, error) {
	partitions, err := disk.Partitions(false)
	if err != nil {
		return nil, err
	}

	return d.collectPartitions(partitions, disk.Usage), nil
}

// APFS 系统卷可能挂载自快照，例如 /dev/disk3s3s1 与 /dev/disk3s1 同属 disk3。
var apfsDevice = regexp.MustCompile(`^(/dev/disk[0-9]+)s[0-9]+(s[0-9]+)?$`)

func (d *DiskCollector) collectPartitions(partitions []disk.PartitionStat, usageFor func(string) (*disk.UsageStat, error)) []protocol.DiskData {
	var diskDataList []protocol.DiskData
	var startupContainer string
	// 优先统计根挂载点，避免 Data 卷先出现时改变上报标签。
	for _, mount := range []string{"/", "/System/Volumes/Data"} {
		if !d.config.ShouldIncludeDiskMountPoint(mount) {
			continue
		}
		for _, part := range partitions {
			if part.Fstype != "apfs" || part.Mountpoint != mount {
				continue
			}
			match := apfsDevice.FindStringSubmatch(part.Device)
			if match == nil {
				continue
			}
			usage, err := usageFor(mount)
			if err != nil || usage.Total == 0 || usage.Free > usage.Total {
				continue
			}
			// gopsutil 返回单卷 Used，但 Total 和 Free 是共享容量。
			used := usage.Total - usage.Free
			startupContainer = match[1]
			diskDataList = append(diskDataList, protocol.DiskData{
				MountPoint: mount, Device: part.Device, Fstype: part.Fstype,
				Total: usage.Total, Free: usage.Free, Used: used, UsagePercent: float64(used) / float64(usage.Total) * 100,
			})
			break
		}
		if startupContainer != "" {
			break
		}
	}

	for _, partition := range partitions {
		if startupContainer != "" && partition.Fstype == "apfs" && strings.HasPrefix(partition.Device, startupContainer+"s") {
			continue
		}
		// 跳过虚拟文件系统
		if !isRealDisk(partition.Device, partition.Fstype) {
			continue
		}

		// 跳过 macOS APFS 冗余系统卷（与 Data 共享物理空间）
		if isMacOSRedundant(partition.Mountpoint, partition.Fstype) {
			continue
		}

		// 检查是否在白名单中
		if !d.config.ShouldIncludeDiskMountPoint(partition.Mountpoint) {
			continue
		}

		// 获取动态使用情况
		usage, err := usageFor(partition.Mountpoint)
		if err != nil {
			continue // 跳过无法访问的分区
		}

		// 跳过容量为 0 的分区
		if usage.Total == 0 {
			continue
		}

		diskDataList = append(diskDataList, protocol.DiskData{
			MountPoint:   partition.Mountpoint,
			Device:       partition.Device,
			Fstype:       partition.Fstype,
			Total:        usage.Total,
			Used:         usage.Used,
			Free:         usage.Free,
			UsagePercent: usage.UsedPercent,
		})
	}

	return diskDataList
}
