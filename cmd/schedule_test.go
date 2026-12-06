package main

import (
	"context"
	"testing"
)

func TestBuildInfraSchedulerLifecycle(t *testing.T) {
	sched, err := buildInfraScheduler(nil)
	if err != nil {
		t.Fatalf("构造基础设施调度器失败: %v", err)
	}
	st, ok := sched.Status()
	if !ok || st.TaskCount != 2 || st.Started {
		t.Fatalf("初始状态异常: ok=%v st=%+v", ok, st)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startInfraScheduler(ctx, sched)
	st, ok = sched.Status()
	if !ok || !st.Started {
		t.Fatalf("启动后应为 started=true: ok=%v st=%+v", ok, st)
	}
	stopInfraScheduler(sched)
	st, ok = sched.Status()
	if !ok || st.Started {
		t.Fatalf("停止后应为 started=false: ok=%v st=%+v", ok, st)
	}
}
