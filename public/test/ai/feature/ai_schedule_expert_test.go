package feature

import (
	"context"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/test/support"
)

type expertScheduleChat struct {
	aiservice.ChatPort
	calls int
	input string
}

func (c *expertScheduleChat) Chat(_ context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error) {
	c.calls++
	for _, m := range req.Messages {
		c.input += m.Content
	}
	return &aidto.ChatResult{Output: "请核对昨日转化率。"}, nil
}

func TestScheduleExpertVersionAndScope(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	svc := aiservice.NewService(db, testCipherSecret, nil)
	access := aiservice.WorkbenchAccess{Chat: true, ListProjects: true, ListSites: true, ListSessions: true}
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Context: managerScope{}, Access: func(int64) (aiservice.WorkbenchAccess, error) { return access, nil }}})
	prepareManagerModel(t, ctx, svc)
	scope := aidto.ManagerScope{ProjectID: "p", SiteID: "a"}
	profile := aidto.ExpertProfile{Name: "晴窗日报", Base: "analyst", Instructions: "用三句概括本日趋势", Background: "晴窗的季节性较强", Enabled: true}
	saved, e := svc.SaveExpert(ctx, 1, aidto.ExpertWriteReq{ManagerScope: scope, ExpertProfile: profile})
	if e != nil {
		t.Fatal(e)
	}
	p := saved.Profiles[0]
	ref := "expert:" + p.ID + ":1"
	req := aidto.ScheduleWriteReq{ManagerRecord: aidto.ManagerRecord{ManagerScope: scope}, ProviderKey: "native-gateway", Model: "native-model", Clock: "09:00", Frequency: "daily", Goal: "只读巡检", Expert: ref}
	for _, bad := range []aidto.ManagerScope{{ProjectID: "p", SiteID: "b"}, {ProjectID: "p"}, {}} {
		copy := req
		copy.ManagerScope = bad
		assertExpertStatus(t, svc.WriteSchedule(ctx, 1, &copy), 403)
	}
	assertExpertStatus(t, svc.WriteSchedule(ctx, 2, &req), 403)
	if e := svc.WriteSchedule(ctx, 1, &req); e != nil {
		t.Fatal(e)
	}
	fetch := func() aimodel.Schedule {
		t.Helper()
		var r aimodel.Schedule
		if err := db.Where("owner_id=1").Take(&r).Error; err != nil {
			t.Fatal(err)
		}
		return r
	}
	panel := func() *aiservice.WorkbenchManager {
		t.Helper()
		out, e := svc.WorkbenchManager(ctx, 1, &aidto.ManagerQuery{ManagerScope: scope, Panel: "daily"})
		if e != nil || len(out.Schedules) != 1 {
			t.Fatalf("读取巡检 %+v %v", out, e)
		}
		return out
	}
	row := fetch()
	if row.ExpertRef != ref || panel().Schedules[0].ExpertName != p.Name {
		t.Fatalf("巡检未固定角色版本 %+v", row)
	}
	chat := &expertScheduleChat{}
	tools := aiservice.NewOpenAPIToolProvider(nil, nil)
	tools.LinkAssistant(svc)
	runner := aiservice.DailyRunner{Tasks: aiservice.NewTaskService(db, svc), Sessions: aiservice.NewSessionService(db, chat, tools, nil, nil, nil), States: &handoffAdminState{active: map[uint64]bool{1: true}}}
	run := func() {
		t.Helper()
		if e := db.Model(&aimodel.Schedule{}).Where("id=?", row.ID).Update("next_run", time.Now().Add(-time.Minute)).Error; e != nil {
			t.Fatal(e)
		}
		if e := runner.Run(ctx); e != nil {
			t.Fatal(e)
		}
		row = fetch()
	}
	run()
	if row.LastState != "completed" || chat.calls != 1 || !strings.Contains(chat.input, p.Instructions) || !strings.Contains(chat.input, p.Background) || !strings.Contains(chat.input, "expert_preferences") {
		t.Fatalf("巡检角色未生效，状态 %s，调用 %d", row.LastState, chat.calls)
	}
	access.Chat = false
	run()
	if row.LastState != "denied" || chat.calls != 1 {
		t.Fatalf("失权后仍执行 %+v", row)
	}
	access.Chat = true
	p.Instructions = "改为两句"
	if _, err := svc.SaveExpert(ctx, 1, aidto.ExpertWriteReq{ManagerScope: scope, ExpertProfile: p}); err != nil {
		t.Fatal(err)
	}
	run()
	if row.LastState != "expert_invalid" || chat.calls != 1 || row.LastTask != nil || !panel().Schedules[0].ExpertInvalid || panel().Schedules[0].CanRun {
		t.Fatalf("过期角色未阻断 %+v", row)
	}
	req.ID, req.Version = row.ID, row.Version
	assertExpertStatus(t, svc.WriteSchedule(ctx, 1, &req), 409)
	req.Expert = ""
	assertExpertStatus(t, svc.WriteSchedule(ctx, 1, &req), 409)
	req.Expert = panel().ScheduleExperts[0].Ref
	if e := svc.WriteSchedule(ctx, 1, &req); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.ChangeExpert(ctx, 1, aidto.ExpertActionReq{ManagerRecord: aidto.ManagerRecord{ManagerScope: scope, ID: p.ID, Version: 2}, Action: "disable"}); e != nil {
		t.Fatal(e)
	}
	run()
	if row.LastState != "expert_invalid" || chat.calls != 1 || len(panel().ScheduleExperts) != 0 {
		t.Fatalf("停用角色仍运行 %+v", row)
	}
	req.Version = row.Version
	req.Expert = "none"
	if e := svc.WriteSchedule(ctx, 1, &req); e != nil || fetch().ExpertRef != "" {
		t.Fatalf("明确解除绑定失败 %v", e)
	}
}
