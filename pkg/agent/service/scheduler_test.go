package service

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/pika-monitor/pika/internal/protocol"
	"github.com/pika-monitor/pika/pkg/agent/collector"
)

func waitForCondition(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal(msg)
}

func TestSchedulerDispatchSkipsRunningCollector(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	scheduler := &metricsScheduler{collectors: []collectorSpec{{
		name: "blocked", interval: time.Second,
		fn: func() (protocol.MetricSample, error) {
			if calls.Add(1) == 1 {
				close(started)
				<-release
			}
			return protocol.MetricSample{Type: protocol.MetricTypeCPU}, nil
		},
	}}}

	scheduler.dispatch(time.Unix(100, 0), nil)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("collector did not start in time")
	}

	scheduler.dispatch(time.Unix(101, 0), nil)
	if calls.Load() != 1 {
		t.Fatalf("running collector was invoked again: calls=%d", calls.Load())
	}

	close(release)
	waitForCondition(t, time.Second, func() bool {
		return !scheduler.collectors[0].running.Load()
	}, "collector did not release running state")

	scheduler.dispatch(time.Unix(102, 0), nil)
	waitForCondition(t, time.Second, func() bool {
		return calls.Load() == 2 && !scheduler.collectors[0].running.Load()
	}, "collector did not resume on next tick")
}

func TestSchedulerDefaultIntervals(t *testing.T) {
	want := map[string]time.Duration{
		"cpu": 2 * time.Second, "memory": 5 * time.Second,
		"disk_io": 2 * time.Second, "network": 2 * time.Second,
		"gpu": 5 * time.Second, "network_connection": 10 * time.Second,
		"temperature": 15 * time.Second, "disk": 60 * time.Second,
		"host": 60 * time.Second,
	}
	scheduler := newMetricsScheduler(collector.NewManager(nil))
	if len(scheduler.collectors) != len(want) {
		t.Fatal("unexpected collector count")
	}
	for index := range scheduler.collectors {
		spec := &scheduler.collectors[index]
		if spec.interval != want[spec.name] {
			t.Fatalf("%s interval = %s, want %s", spec.name, spec.interval, want[spec.name])
		}
	}
}

func TestSchedulerDispatchUsesDeadlinesWithoutCatchUp(t *testing.T) {
	var calls atomic.Int32
	scheduler := &metricsScheduler{collectors: []collectorSpec{{
		name: "test", interval: 2 * time.Second,
		fn: func() (protocol.MetricSample, error) {
			calls.Add(1)
			return protocol.MetricSample{}, nil
		},
	}}}
	now := time.Unix(100, 0)
	for _, check := range []struct {
		elapsed time.Duration
		want    int32
	}{
		{0, 1},
		{time.Second, 1},
		{2*time.Second + time.Millisecond, 2},
		{4 * time.Second, 3},
		{101 * time.Second, 4},
		{101*time.Second + time.Millisecond, 4},
		{102 * time.Second, 5},
	} {
		scheduler.dispatch(now.Add(check.elapsed), nil)
		waitForCondition(t, time.Second, func() bool {
			return !scheduler.collectors[0].running.Load() && calls.Load() == check.want
		}, "unexpected call count at "+check.elapsed.String())
	}
}

func TestSchedulerDispatchReleasesCollectorAfterPanic(t *testing.T) {
	var calls atomic.Int32
	scheduler := &metricsScheduler{collectors: []collectorSpec{{
		name: "panic", required: true, interval: time.Second,
		fn: func() (protocol.MetricSample, error) {
			calls.Add(1)
			panic("test")
		},
	}}}
	for tick := int64(0); tick < 2; tick++ {
		scheduler.dispatch(time.Unix(100+tick, 0), nil)
		want := int32(tick + 1)
		waitForCondition(t, time.Second, func() bool {
			return calls.Load() == want && !scheduler.collectors[0].running.Load()
		}, "panic did not release collector")
	}
}

func TestSchedulerDispatchDoesNotBlockFastCollector(t *testing.T) {
	slowStarted := make(chan struct{})
	slowRelease := make(chan struct{})
	defer close(slowRelease)

	var fastCount atomic.Int32
	fastDone := make(chan struct{}, 4)

	scheduler := &metricsScheduler{collectors: []collectorSpec{
		{
			name: "slow_disk", required: true, interval: time.Second,
			fn: func() (protocol.MetricSample, error) {
				select {
				case <-slowStarted:
				default:
					close(slowStarted)
				}
				<-slowRelease
				return protocol.MetricSample{Type: protocol.MetricTypeDisk}, nil
			},
		},
		{
			name: "fast_cpu", required: true, interval: time.Second,
			fn: func() (protocol.MetricSample, error) {
				fastCount.Add(1)
				return protocol.MetricSample{Type: protocol.MetricTypeCPU}, nil
			},
		},
	}}

	onSample := func(sample protocol.MetricSample) {
		if sample.Type == protocol.MetricTypeCPU {
			fastDone <- struct{}{}
		}
	}

	now := time.Unix(100, 0)
	scheduler.dispatch(now, onSample)
	select {
	case <-slowStarted:
	case <-time.After(time.Second):
		t.Fatal("slow collector did not start in time")
	}
	select {
	case <-fastDone:
	case <-time.After(time.Second):
		t.Fatal("fast collector did not complete first tick in time")
	}

	// 等待 fast_cpu 的 defer 释放 running 状态，消除并发竞态
	waitForCondition(t, time.Second, func() bool {
		return !scheduler.collectors[1].running.Load()
	}, "fast collector did not release running state")

	// 即使 slow_disk 仍在阻塞，下一个周期 fast_cpu 仍必须立刻触发完成
	scheduler.dispatch(now.Add(time.Second), onSample)
	select {
	case <-fastDone:
	case <-time.After(time.Second):
		t.Fatal("fast collector was blocked by slow collector")
	}

	if fastCount.Load() != 2 {
		t.Fatalf("fastCount = %d, want 2", fastCount.Load())
	}
}
