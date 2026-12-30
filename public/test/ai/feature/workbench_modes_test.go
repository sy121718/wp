package feature

import (
	"context"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/test/support"
)

func TestNativeWorkbenchModes(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := aiservice.NewService(db, "", nil)
	tools := aiservice.NewOpenAPIToolProvider(nil, nil)
	tools.LinkAssistant(svc)
	ctx := context.Background()

	t.Run("private_memory_and_tools", func(t *testing.T) {
		for _, v := range []string{"按订单数", "按销售额"} {
			if e := svc.SavePersonalMemory(ctx, 10, "p", "a", "preference", "周报", v); e != nil {
				t.Fatal(e)
			}
		}
		for _, k := range []struct {
			uid  int64
			p, s string
		}{{10, "p", "b"}, {10, "p2", "a"}, {11, "p", "a"}, {10, "", ""}} {
			rows, e := svc.ListPersonalMemories(ctx, k.uid, k.p, k.s, 100)
			if e != nil || len(rows) != 0 {
				t.Fatalf("跨范围读取 %+v %v", rows, e)
			}
		}
		data, err := svc.RecallMemoryContext(ctx, 10, "p", "a", "周报")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(data, "销售额 (v2)") || strings.Contains(data, "订单数") {
			t.Fatalf("修改未生效 %s", data)
		}
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if got, e := svc.RecallMemoryContext(cancelled, 10, "p", "a", "周报"); e == nil || got != "" {
			t.Fatal("查询记忆失败不能被当成没有匹配项", got, e)
		}
		if e := svc.SavePersonalMemory(ctx, 10, "p", "a", "", "password", "abc"); e == nil {
			t.Fatal("凭据不应存入记忆")
		}
		// 验证只读模式拦截工具写入与删除
		roCtx := aiservice.WithToolExecutionMode(aiservice.WithOverview(ctx, 10, "p", "a"), aiservice.ExecModeReadOnly)
		if res, e := tools.Run(roCtx, 10, "personal_memory", `{"action":"save","key":"k","content":"v"}`); e != nil || res.Status != aienums.ToolCallStatusForbidden {
			t.Fatalf("readonly save must be forbidden: %+v %v", res, e)
		}
		if res, e := tools.Run(roCtx, 10, "personal_memory", `{"action":"delete","key":"周报"}`); e != nil || res.Status != aienums.ToolCallStatusForbidden {
			t.Fatalf("readonly delete must be forbidden: %+v %v", res, e)
		}
		// 验证 confirm 模式工具读写与跨账号隔离
		rwCtx := aiservice.WithToolExecutionMode(aiservice.WithOverview(ctx, 10, "p", "a"), aiservice.ExecModeConfirm)
		if res, e := tools.Run(rwCtx, 10, "personal_memory", `{"action":"save","key":"经验/打包","content":"易碎品双层气泡膜"}`); e != nil || res.Status != aienums.ToolCallStatusOK {
			t.Fatalf("tool save failed: %+v %v", res, e)
		}
		if e := svc.DeletePersonalMemory(ctx, 11, "p", "a", "", "周报"); e == nil {
			t.Fatal("跨账号删除")
		}
		if res, e := tools.Run(rwCtx, 10, "personal_memory", `{"action":"delete","key":"周报"}`); e != nil || res.Status != aienums.ToolCallStatusOK {
			t.Fatalf("tool delete failed: %+v %v", res, e)
		}
		if res, e := tools.Run(rwCtx, 10, "personal_memory", `{"action":"delete","key":"经验/打包"}`); e != nil || res.Status != aienums.ToolCallStatusOK {
			t.Fatalf("tool delete experience failed: %+v %v", res, e)
		}
		if got, err := svc.RecallMemoryContext(ctx, 10, "p", "a", "周报"); err != nil {
			t.Fatal(err)
		} else if got != "" {
			t.Fatalf("仍存在已删除条目: %s", got)
		}
	})

	t.Run("daily_and_tools", func(t *testing.T) {
		roCtx := aiservice.WithToolExecutionMode(aiservice.WithOverview(ctx, 10, "p", "a"), aiservice.ExecModeReadOnly)
		if res, e := tools.Run(roCtx, 10, "daily_schedule", `{"action":"create","time":"08:30","goal":"今日运营情况"}`); e != nil || res.Status != aienums.ToolCallStatusForbidden {
			t.Fatalf("readonly schedule create must be forbidden: %+v %v", res, e)
		}
		id, e := svc.CreateDailySchedule(ctx, 10, "p", "a", "08:30", "今日运营情况", "demo", "demo")
		if e != nil {
			t.Fatal(e)
		}
		rwCtx := aiservice.WithToolExecutionMode(aiservice.WithOverview(ctx, 10, "p", "a"), aiservice.ExecModeConfirm)
		if res, e := tools.Run(rwCtx, 10, "daily_schedule", `{"action":"list"}`); e != nil || res.Status != aienums.ToolCallStatusOK || !strings.Contains(res.Text, "08:30") || !strings.Contains(res.Text, id) {
			t.Fatalf("计划列表异常 %v %+v", e, res)
		}
		if e = svc.StopDailySchedule(ctx, 11, "p", "a", id); e == nil {
			t.Fatal("跨账号停用")
		}
		if e = db.Model(&aimodel.Schedule{}).Where("id=?", id).Update("next_run", time.Now().Add(-time.Minute)).Error; e != nil {
			t.Fatal(e)
		}
		runner := aiservice.DailyRunner{Tasks: aiservice.NewTaskService(db)}
		errs := make(chan error, 2)
		for range 2 {
			go func() { errs <- runner.Run(ctx) }()
		}
		for range 2 {
			if e := <-errs; e != nil {
				t.Fatal(e)
			}
		}
		var row aimodel.Schedule
		if e = db.Take(&row, "id=?", id).Error; e != nil || row.LastState != "denied" || row.LastTask != nil || !row.NextRun.After(time.Now()) {
			t.Fatalf("缺失权限必须拒绝且不立即重试 %v %+v", e, row)
		}
		if res, e := tools.Run(rwCtx, 10, "daily_schedule", `{"action":"stop","id":"`+id+`"}`); e != nil || res.Status != aienums.ToolCallStatusOK {
			t.Fatalf("stop schedule failed: %v %+v", e, res)
		}
	})

	t.Run("old_manual_modes_rejected", func(t *testing.T) {
		for _, old := range []string{"remember", "recall", "forget", "memories", "daily", "schedules", "unschedule", "research", "temporary"} {
			if _, e := svc.WorkbenchAdvice(ctx, 10, &aidto.WorkbenchStreamReq{AssistMode: old, Input: "hi"}, "demo", "demo"); e == nil {
				t.Fatalf("expected old manual mode %q rejected", old)
			}
		}
	})
	t.Run("disconnect_and_stop", func(t *testing.T) {
		tasks := aiservice.NewTaskService(db)
		task, e := tasks.Create(ctx, 10, &aidto.TaskCreateReq{Goal: "测试断线"})
		if e != nil {
			t.Fatal(e)
		}
		parent, drop := context.WithCancel(ctx)
		turn, e := tasks.BeginTurn(parent, 10, task.ID, 0)
		if e != nil {
			t.Fatal(e)
		}
		run, end := aiservice.DetachedTurn(turn)
		defer end()
		drop()
		if run.Err() != nil {
			t.Fatal("断线中断工作")
		}
		if _, e = tasks.BeginTurn(ctx, 10, task.ID, 0); e == nil {
			t.Fatal("并行领取同一任务")
		}
		if _, e = tasks.Control(ctx, 10, task.ID, &aidto.TaskControlReq{Action: "cancel"}); e != nil {
			t.Fatal(e)
		}
		if run.Err() == nil {
			t.Fatal("未停止运行")
		}
		if e = tasks.MarkTurnOutcome(context.WithoutCancel(turn), 10, task.ID, aiservice.TaskStatusCompleted, "迟到"); e == nil {
			t.Fatal("迟到结果被接受")
		}
	})
	t.Run("last_decision", func(t *testing.T) {
		tasks := aiservice.NewTaskService(db)
		pending := aiservice.NewPendingActionService(db, nil, nil)
		task, e := tasks.Create(ctx, 10, &aidto.TaskCreateReq{Goal: "确认两项"})
		if e != nil {
			t.Fatal(e)
		}
		turn, e := tasks.BeginTurn(ctx, 10, task.ID, 0)
		if e != nil {
			t.Fatal(e)
		}
		ids := []string{}
		for range 2 {
			row, e := pending.CreatePending(turn, aiservice.PendingCreateInput{UserID: 10, Method: "POST", Path: "/api/v1/pages"})
			if e != nil {
				t.Fatal(e)
			}
			ids = append(ids, row.ActionUID)
		}
		if e = tasks.MarkTurnOutcome(turn, 10, task.ID, aiservice.TaskStatusWaitingConfirm, ""); e != nil {
			t.Fatal(e)
		}
		for i, want := range []string{aiservice.TaskStatusWaitingConfirm, aiservice.TaskStatusPartialCompleted} {
			if _, e = pending.Cancel(ctx, 10, ids[i]); e != nil {
				t.Fatal(e)
			}
			got, e := tasks.Get(ctx, 10, task.ID)
			if e != nil || got.Status != want {
				t.Fatalf("决定 %d, 状态 %v, 错误 %v", i, got, e)
			}
		}
	})
	t.Run("interrupted", func(t *testing.T) {
		tasks := aiservice.NewTaskService(db)
		task, e := tasks.Create(ctx, 10, &aidto.TaskCreateReq{Goal: "模拟进程中断"})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tasks.BeginTurn(ctx, 10, task.ID, 0); e != nil {
			t.Fatal(e)
		}
		if e = db.Model(&aimodel.AITaskEntity{}).Where("id=?", task.ID).UpdateColumn("update_time", time.Now().Add(-time.Hour)).Error; e != nil {
			t.Fatal(e)
		}
		if e = tasks.RecoverInterruptedTurns(ctx); e != nil {
			t.Fatal(e)
		}
		got, e := tasks.Get(ctx, 10, task.ID)
		if e != nil || got.Status != aiservice.TaskStatusReconciling {
			t.Fatalf("未回收 %v %v", got, e)
		}
	})
}

func TestProjectDesignExperience(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := aiservice.NewService(db, "", nil)
	ctx := t.Context()
	const brief = "改版咖啡首页"
	check := func(project, input string, want bool) {
		t.Helper()
		got, err := svc.RecallMemoryContext(ctx, 10, project, "", input)
		if err != nil || strings.Contains(got, "内置设计经验") != want {
			t.Fatalf("工程 %q 输入 %q 返回 %q %v", project, input, got, err)
		}
	}
	check("p", brief, true)
	check("", brief, false)
	check("p", "本月销售额", false)
	if rows, err := svc.ListPersonalMemories(ctx, 10, "p", "", 10); err != nil || len(rows) != 0 {
		t.Fatalf("不应写入个人记忆 %+v %v", rows, err)
	}
	if err := aimodel.NewAIModel(db).PauseMemory(ctx, aimodel.MemoryScope{OwnerID: 10, ProjectID: "p"}, true); err != nil {
		t.Fatal(err)
	}
	check("p", brief, false)
}
