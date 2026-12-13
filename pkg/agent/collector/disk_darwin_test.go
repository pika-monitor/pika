package collector

import (
	"testing"

	"github.com/pika-monitor/pika/pkg/agent/config"
	"github.com/shirou/gopsutil/v4/disk"
)

func TestMacOSRootDiskUsage(t *testing.T) {
	root, err := disk.Usage("/")
	if err != nil {
		t.Fatal(err)
	}
	if root.Fstype != "apfs" {
		t.Skip("requires APFS startup disk")
	}
	cfg := &config.Config{}
	cfg.Collector.DiskInclude = []string{"/"}
	disks, err := NewDiskCollector(cfg).Collect()
	if err != nil || len(disks) != 1 {
		t.Fatalf("root collection: %v, %v", disks, err)
	}
	d := disks[0]
	t.Logf("root volume %.1f GB, collected %.1f / %.1f GB, free %.1f GB, %.2f%%", float64(root.Used)/1e9, float64(d.Used)/1e9, float64(d.Total)/1e9, float64(d.Free)/1e9, d.UsagePercent)
	if d.Total == 0 || d.Used+d.Free != d.Total || d.UsagePercent != float64(d.Used)/float64(d.Total)*100 {
		t.Fatalf("inconsistent root usage: %+v", d)
	}
}
