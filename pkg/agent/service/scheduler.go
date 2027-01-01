package service

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pika-monitor/pika/internal/protocol"
	"github.com/pika-monitor/pika/pkg/agent/collector"
)

// collectorBaseInterval 采集循环检查到期任务的基础节奏
const collectorBaseInterval = 1 * time.Second

// slowCollectorThreshold 单个采集器耗时超过此阈值时打印慢日志
const slowCollectorThreshold = 1500 * time.Millisecond

// collectorStuckLogInterval 采集器持续阻塞时的告警日志节流间隔
const collectorStuckLogInterval = 1 * time.Minute

// collectFn 单个采集器的采集函数签名
type collectFn func() (protocol.MetricSample, error)

// collectorSpec 描述一个周期性采集器
type collectorSpec struct {
	name         string
	required     bool // required=true 时采集失败计入错误；GPU/温度等可选项为 false
	interval     time.Duration
	fn           collectFn
	running      atomic.Bool
	startedAt    atomic.Int64 // UnixNano，0 表示未在运行
	lastStuckLog atomic.Int64 // UnixNano，告警节流
	nextDue      time.Time
}

// metricsScheduler 按到期时间调度并行采集，封装到期判定、并发执行、错误分类
type metricsScheduler struct {
	mu         sync.Mutex
	collectors []collectorSpec
}

// newMetricsScheduler 用 manager 构造一次性的采集器表（不再每 tick 重建）
func newMetricsScheduler(m *collector.Manager) *metricsScheduler {
	return &metricsScheduler{
		collectors: []collectorSpec{
			{name: "cpu", required: true, interval: 2 * time.Second, fn: m.CollectCPU},
			{name: "memory", required: true, interval: 5 * time.Second, fn: m.CollectMemory},
			{name: "disk_io", required: true, interval: 2 * time.Second, fn: m.CollectDiskIO},
			{name: "network", required: true, interval: 2 * time.Second, fn: m.CollectNetwork},
			{name: "gpu", interval: 5 * time.Second, fn: m.CollectGPU},
			{name: "network_connection", required: true, interval: 10 * time.Second, fn: m.CollectNetworkConnection},
			{name: "temperature", interval: 15 * time.Second, fn: m.CollectTemperature},
			{name: "disk", required: true, interval: 60 * time.Second, fn: m.CollectDisk},
			{name: "host", required: true, interval: 60 * time.Second, fn: m.CollectHost},
		},
	}
}

// collectResult 单个采集器的执行结果
type collectResult struct {
	name     string
	required bool
	sample   protocol.MetricSample
	err      error
}

// dispatch 非阻塞调度本 tick 到期的采集器：每个采集器独立运行并实时回调 onSample，
// 单个慢采集器（如磁盘/NFS 卡顿、GPU/温度查询阻塞）不会阻塞高频核心指标的采集与上报。
func (s *metricsScheduler) dispatch(now time.Time, onSample func(protocol.MetricSample)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.collectors {
		c := &s.collectors[i]
		if c.interval <= 0 || now.Before(c.nextDue) {
			continue
		}
		if !c.running.CompareAndSwap(false, true) {
			if started := c.startedAt.Load(); started > 0 {
				elapsed := time.Since(time.Unix(0, started))
				if elapsed >= agentCollectTimeout {
					lastLog := c.lastStuckLog.Load()
					if lastLog == 0 || time.Since(time.Unix(0, lastLog)) >= collectorStuckLogInterval {
						c.lastStuckLog.Store(time.Now().UnixNano())
						slog.Warn("采集器长时间未完成，跳过本周期（不影响其他指标上报）",
							"collector", c.name, "elapsed", elapsed.Round(time.Millisecond))
					}
				}
			}
			continue
		}
		if c.nextDue.IsZero() {
			c.nextDue = now.Add(c.interval)
		} else {
			missed := now.Sub(c.nextDue) / c.interval
			c.nextDue = c.nextDue.Add((missed + 1) * c.interval)
		}

		c.startedAt.Store(time.Now().UnixNano())
		go func(spec *collectorSpec) {
			defer func() {
				spec.startedAt.Store(0)
				spec.running.Store(false)
			}()
			defer func() {
				if r := recover(); r != nil {
					slog.Error("采集器 panic", "collector", spec.name, "panic", r)
				}
			}()

			start := time.Now()
			sample, err := spec.fn()
			if d := time.Since(start); d > slowCollectorThreshold {
				slog.Info("采集耗时较长", "collector", spec.name, "duration", d.Round(time.Millisecond))
			}
			if err != nil {
				if errors.Is(err, collector.ErrNoData) {
					return
				}
				if spec.required {
					slog.Warn("采集指标失败", "collector", spec.name, "error", err)
				} else {
					slog.Info("采集可选指标失败", "collector", spec.name, "error", err)
				}
				return
			}
			if onSample != nil {
				onSample(sample)
			}
		}(c)
	}
}

// collect 按实际时间执行到期的采集器，错过的周期不补跑。
// 到期采集器并行执行，每个有 panic 恢复；错误按 ErrNoData/required/optional 三态分类。
func (s *metricsScheduler) collect(now time.Time) (samples []protocol.MetricSample, hasError bool) {
	results := make(chan collectResult, len(s.collectors))
	var wg sync.WaitGroup

	s.mu.Lock()
	for i := range s.collectors {
		c := &s.collectors[i]
		if c.interval <= 0 || now.Before(c.nextDue) {
			continue
		}
		if !c.running.CompareAndSwap(false, true) {
			continue
		}
		if c.nextDue.IsZero() {
			c.nextDue = now.Add(c.interval)
		} else {
			missed := now.Sub(c.nextDue) / c.interval
			c.nextDue = c.nextDue.Add((missed + 1) * c.interval)
		}

		wg.Go(func() {
			defer c.running.Store(false)
			defer func() {
				if r := recover(); r != nil {
					slog.Error("采集器 panic", "collector", c.name, "panic", r)
					results <- collectResult{name: c.name, required: c.required, err: fmt.Errorf("panic: %v", r)}
				}
			}()

			start := time.Now()
			sample, err := c.fn()
			if d := time.Since(start); d > slowCollectorThreshold {
				slog.Info("采集耗时", "collector", c.name, "duration", d)
			}
			results <- collectResult{name: c.name, required: c.required, sample: sample, err: err}
		})
	}
	s.mu.Unlock()

	wg.Wait()
	close(results)

	samples = make([]protocol.MetricSample, 0, len(s.collectors))
	for r := range results {
		if r.err != nil {
			if errors.Is(r.err, collector.ErrNoData) {
				continue
			}
			if r.required {
				slog.Warn("采集指标失败", "collector", r.name, "error", r.err)
				hasError = true
			} else {
				slog.Info("采集可选指标失败", "collector", r.name, "error", r.err)
			}
			continue
		}
		samples = append(samples, r.sample)
	}

	return samples, hasError
}
