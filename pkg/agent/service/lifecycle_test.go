package service

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pika-monitor/pika/pkg/agent/config"
)

func TestAgentLifecycleShutdownReasonsAndIdempotentStop(t *testing.T) {
	a := New(&config.Config{})

	var cancelCalls atomic.Int32
	ctx, rawCancel := context.WithCancel(context.Background())
	a.SetCancel(func() {
		cancelCalls.Add(1)
		rawCancel()
	})

	// 首次触发更新退出原因后，后续重复 Stop 不得覆盖原退出原因
	a.RequestShutdown(exitReasonUpdate)
	a.Stop()
	a.RequestShutdown(exitReasonUninstall)

	if got := a.ExitReason(); got != exitReasonUpdate {
		t.Fatalf("ExitReason = %d, want exitReasonUpdate (%d)", got, exitReasonUpdate)
	}
	if ctx.Err() == nil {
		t.Fatalf("expected outer context to be canceled")
	}
	if cancelCalls.Load() < 1 {
		t.Fatalf("expected cancel to be invoked")
	}
}

func TestAgentLifecycleUninstallReason(t *testing.T) {
	a := New(&config.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	a.SetCancel(cancel)

	a.RequestShutdown(exitReasonUninstall)
	if got := a.ExitReason(); got != exitReasonUninstall {
		t.Fatalf("ExitReason = %d, want exitReasonUninstall (%d)", got, exitReasonUninstall)
	}
	if ctx.Err() == nil {
		t.Fatalf("expected context canceled on uninstall")
	}
}

func TestAgentWaitStoppedContextTimeoutAndCanceledStart(t *testing.T) {
	a := New(&config.Config{})

	// 1. Start 尚未退出时，WaitStoppedContext 应在截止时间后返回 false
	timeoutCtx, cancelTimeout := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelTimeout()
	if a.WaitStoppedContext(timeoutCtx) {
		t.Fatalf("expected WaitStoppedContext to time out before Start exits")
	}

	// 2. 已取消的 Context 传入 Start，应立即退出并关闭 stopped 通道
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.Start(canceledCtx); err != nil {
		t.Fatalf("Start with canceled context returned error: %v", err)
	}

	waitCtx, cancelWait := context.WithTimeout(context.Background(), time.Second)
	defer cancelWait()
	if !a.WaitStoppedContext(waitCtx) {
		t.Fatalf("expected WaitStoppedContext to return true after Start exits")
	}
}
