package collector

import (
	"testing"

	"github.com/pika-monitor/pika/pkg/agent/config"
	"github.com/shirou/gopsutil/v4/disk"
)

func TestAPFSStartupDisk(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Device: "/dev/disk3s1", Mountpoint: "/System/Volumes/Data", Fstype: "apfs"},
		{Device: "/dev/disk3s3s1", Mountpoint: "/", Fstype: "apfs"},
		{Device: "/dev/disk3s5", Mountpoint: "/Volumes/Recovery", Fstype: "apfs"},
		{Device: "/dev/disk30s1", Mountpoint: "/Volumes/Backup", Fstype: "apfs"},
	}
	usage := func(path string) (*disk.UsageStat, error) {
		return &disk.UsageStat{Total: 494384795648, Free: 49734746112, Used: 13757583360, UsedPercent: 21.7}, nil
	}
	for _, tc := range []struct {
		name    string
		include []string
		count   int
		first   string
	}{
		{"root", []string{"/"}, 1, "/"},
		{"all", nil, 2, "/"},
		{"both", []string{"/", "/System/Volumes/Data"}, 1, "/"},
		{"data", []string{"/System/Volumes/Data"}, 1, "/System/Volumes/Data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Collector.DiskInclude = tc.include
			got := NewDiskCollector(cfg).collectPartitions(partitions, usage)
			if len(got) != tc.count || got[0].MountPoint != tc.first {
				t.Fatalf("unexpected disks: %+v", got)
			}
			d := got[0]
			if d.Used != 444650049536 || d.Used+d.Free != d.Total || d.UsagePercent < 89.9 || d.UsagePercent > 90 {
				t.Fatalf("unexpected usage: %+v", d)
			}
			if tc.count == 2 && got[1].MountPoint != "/Volumes/Backup" {
				t.Fatalf("lost external disk: %+v", got)
			}
		})
	}
}

func TestOtherFilesystemsPreserveUsage(t *testing.T) {
	partitions := []disk.PartitionStat{{Device: "/dev/sda1", Mountpoint: "/", Fstype: "ext4"}}
	got := NewDiskCollector(&config.Config{}).collectPartitions(partitions, func(string) (*disk.UsageStat, error) {
		return &disk.UsageStat{Total: 100, Used: 40, Free: 55, UsedPercent: 42.1}, nil
	})
	if len(got) != 1 || got[0].Used != 40 || got[0].UsagePercent != 42.1 {
		t.Fatalf("reserved space counted as used: %+v", got)
	}
}
