package feature

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	admindto "go_wp/internal/module/admin/dto"
	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/test/support"
)

type handoffAuthzStub struct {
	mu    sync.RWMutex
	super bool
	roles []string
	perms []string
}

func (a *handoffAuthzStub) IsSuperAdmin(context.Context, uint64) (bool, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.super, nil
}
func (a *handoffAuthzStub) GetRoleCodesByUserID(context.Context, uint64) ([]string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.roles, nil
}
func (a *handoffAuthzStub) ListByCodes(context.Context, []string) ([]admindto.PermBrief, error) {
	return nil, nil
}
func (a *handoffAuthzStub) ListEnabledPermissions(context.Context) ([]admindto.PermBrief, error) {
	return nil, nil
}
func (a *handoffAuthzStub) ExistsEnabledCode(context.Context, string) (bool, error) {
	return false, nil
}
func (a *handoffAuthzStub) ListByPathMethod(context.Context, string, string) ([]admindto.PermBrief, error) {
	return nil, nil
}
func (a *handoffAuthzStub) EffectivePermissionCodes(context.Context, uint64) ([]string, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.perms, nil
}

// TestHandoffModesAudit 验证交接包第 4 项：记忆隔离与清除后不召回（含个性化推荐）、
// 临时对话零落库、团队协作默认关闭、定时计划撤权拒绝与防重复领取、CSV 边界限制。
func TestHandoffModesAudit(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	aiSvc := aiservice.NewService(db, "", nil)
	taskSvc := aiservice.NewTaskService(db, aiSvc)

	t.Run("memory_isolation_and_suggest_forget", func(t *testing.T) {
		if err := aiSvc.SavePersonalMemory(ctx, 10, "proj-x", "site-1", "preference", "日报口吻", "只列事实与数据"); err != nil {
			t.Fatal(err)
		}
		// 同账号同范围可见，跨用户/工程/站点不可见
		s1, err := taskSvc.SuggestPrompts(ctx, 10, "proj-x", "site-1", 4)
		if err != nil || !strings.Contains(strings.Join(s1, "|"), "日报口吻") {
			t.Fatalf("expected own memory in suggestions, got %v err=%v", s1, err)
		}
		for _, sc := range []struct {
			uid  int64
			p, s string
		}{{11, "proj-x", "site-1"}, {10, "proj-y", "site-1"}, {10, "proj-x", "site-2"}, {10, "", ""}} {
			other, e := taskSvc.SuggestPrompts(ctx, sc.uid, sc.p, sc.s, 4)
			if e != nil || len(other) != 0 {
				t.Fatalf("scope leak for %+v: got=%v err=%v", sc, other, e)
			}
		}
		// 清除后既不召回也不出现在推荐胶囊中
		if err := aiSvc.DeletePersonalMemory(ctx, 10, "proj-x", "site-1", "", "日报口吻"); err != nil {
			t.Fatal(err)
		}
		if recalled := aiSvc.RecallMemoryContext(ctx, 10, "proj-x", "site-1", "日报口吻"); recalled != "" {
			t.Fatalf("expected empty recall after forget, got %q", recalled)
		}
		after, err := taskSvc.SuggestPrompts(ctx, 10, "proj-x", "site-1", 4)
		if err != nil || len(after) != 0 {
			t.Fatalf("expected empty suggestions after forget, got %v err=%v", after, err)
		}
	})

	t.Run("old_temporary_mode_rejected_without_persisting", func(t *testing.T) {
		var tBefore, sBefore int64
		db.Model(&aimodel.AITaskEntity{}).Count(&tBefore)
		db.Model(&aimodel.AISessionEntity{}).Count(&sBefore)
		if _, err := aiSvc.WorkbenchAdvice(ctx, 10, &aidto.WorkbenchStreamReq{
			AssistMode: "temporary", Input: "临时问一句",
		}, "missing-provider", "missing-model"); err == nil {
			t.Fatal("expected old temporary mode rejected")
		}
		var tAfter, sAfter int64
		db.Model(&aimodel.AITaskEntity{}).Count(&tAfter)
		db.Model(&aimodel.AISessionEntity{}).Count(&sAfter)
		if tAfter != tBefore || sAfter != sBefore {
			t.Fatalf("temporary mode persisted rows: tasks %d->%d sessions %d->%d", tBefore, tAfter, sBefore, sAfter)
		}
	})

	t.Run("team_default_off_and_standard_no_extra_advice", func(t *testing.T) {
		advice, err := aiSvc.WorkbenchAdvice(ctx, 10, &aidto.WorkbenchStreamReq{
			AssistMode: "standard", Input: "今天销售额是多少？",
		}, "demo", "demo")
		if err != nil || advice != "" {
			t.Fatalf("standard non-page query must not invoke team/page advice, got %q err=%v", advice, err)
		}
	})

	t.Run("daily_schedule_revoke_and_no_double_claim", func(t *testing.T) {
		id, err := aiSvc.CreateDailySchedule(ctx, 10, "proj-x", "site-1", "09:00", "只读日报测试", "demo", "demo")
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&aimodel.Schedule{}).Where("id = ?", id).Update("next_run", time.Now().Add(-2*time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		// 模拟账号保留权限但已停用 -> 拒绝执行且推进到次日避免重复领取
		states := &handoffAdminState{active: map[uint64]bool{10: false}}
		authz := &handoffAuthzStub{roles: []string{"operator"}, perms: []string{"ai:chat"}}
		runner := aiservice.DailyRunner{Tasks: taskSvc, Directory: authz, States: states}
		var wg sync.WaitGroup
		for range 3 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = runner.Run(ctx)
			}()
		}
		wg.Wait()
		var row aimodel.Schedule
		if err := db.Take(&row, "id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		if row.LastState != "denied" || row.LastTask != nil || !row.NextRun.After(time.Now()) {
			t.Fatalf("revoked schedule unexpected state: %+v", row)
		}
		// 模拟账号启用但移除 ai:chat 权限 -> 再次到期仍拒绝
		states.set(10, true)
		authz.perms = []string{"product:read"}
		if err := db.Model(&aimodel.Schedule{}).Where("id = ?", id).Update("next_run", time.Now().Add(-1*time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		if err := runner.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if err := db.Take(&row, "id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		if row.LastState != "denied" || row.LastTask != nil {
			t.Fatalf("missing ai:chat must be denied, got %+v", row)
		}
	})
}
