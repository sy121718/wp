package aiservice_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/test/support"
)

func TestSuggestPrompts(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	aiSvc := aiservice.NewService(db, "", nil)
	taskSvc := aiservice.NewTaskService(db, aiSvc)

	seedTask := func(uid int64, proj, site, entry, status, goal string, updated time.Time) {
		t.Helper()
		row, err := taskSvc.Create(ctx, uid, &aidto.TaskCreateReq{
			Goal:        goal,
			ProjectID:   proj,
			SiteID:      site,
			SourceEntry: entry,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&aimodel.AITaskEntity{}).Where("id = ?", row.ID).
			Updates(map[string]any{"status": status, "update_time": updated}).Error; err != nil {
			t.Fatal(err)
		}
	}

	saveMem := func(uid int64, proj, site, text string) {
		t.Helper()
		key, val, _ := strings.Cut(text, "=")
		if err := aiSvc.SavePersonalMemory(ctx, uid, proj, site, "", key, val); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("empty_and_invalid_scope", func(t *testing.T) {
		got, err := taskSvc.SuggestPrompts(ctx, 100, "p1", "s1", 4)
		if err != nil || len(got) != 0 {
			t.Fatalf("expected empty, got %v err=%v", got, err)
		}
		got, err = taskSvc.SuggestPrompts(ctx, 100, "", "s1", 4)
		if err != nil || len(got) != 0 {
			t.Fatalf("expected empty when site without project, got %v err=%v", got, err)
		}
		got, err = taskSvc.SuggestPrompts(ctx, 0, "p1", "", 4)
		if err != nil || len(got) != 0 {
			t.Fatalf("expected empty when uid<=0, got %v err=%v", got, err)
		}
	})

	t.Run("priority_filter_dedup_and_isolation", func(t *testing.T) {
		base := time.Now().UTC().Add(-10 * time.Minute)
		// 高频（频次 2）
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, "盘点本周待发货订单", base.Add(1*time.Minute))
		seedTask(10, "p1", "s1", "workbench", aiservice.TaskStatusCompleted, "盘点本周待发货订单", base.Add(2*time.Minute))
		// 单次有效历史
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, "检查首页流量趋势变化", base.Add(3*time.Minute))
		// 应被过滤：失败、取消、非工作台来源、命令词、超短、超长、URL、UUID
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusFailed, "失败提问不应该出现", base.Add(4*time.Minute))
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCancelled, "取消提问不应该出现", base.Add(5*time.Minute))
		seedTask(10, "p1", "s1", "daily", aiservice.TaskStatusCompleted, "定时任务不应进入建议", base.Add(6*time.Minute))
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, "查看记忆", base.Add(7*time.Minute))
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, "短", base.Add(8*time.Minute))
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, strings.Repeat("长", 50), base.Add(9*time.Minute))
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, "查看 https://example.com 详情", base.Add(10*time.Minute))
		seedTask(10, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, "查询 123e4567-e89b-12d3-a456-426614174000 状态", base.Add(11*time.Minute))
		// 跨用户 / 跨工程 / 跨站点隔离
		seedTask(11, "p1", "s1", "home_workbench", aiservice.TaskStatusCompleted, "其他用户提问绝不能出现", base.Add(12*time.Minute))
		seedTask(10, "p2", "s1", "home_workbench", aiservice.TaskStatusCompleted, "其他工程提问绝不能出现", base.Add(12*time.Minute))
		seedTask(10, "p1", "s2", "home_workbench", aiservice.TaskStatusCompleted, "其他站点提问绝不能出现", base.Add(12*time.Minute))

		saveMem(10, "p1", "s1", "周报格式 = 先列销售额与订单数")
		saveMem(10, "p1", "s1", "经验/库存预警 = 低于十件时标红")
		saveMem(10, "p1", "s1", "事实/主要仓库 = 华东一号仓")
		saveMem(11, "p1", "s1", "他人记忆 = 不能泄漏")
		saveMem(10, "p1", "s2", "他站记忆 = 不能泄漏")

		got, err := taskSvc.SuggestPrompts(ctx, 10, "p1", "s1", 4)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 4 {
			t.Fatalf("expected 4 suggestions, got %d: %v", len(got), got)
		}
		if got[0] != "盘点本周待发货订单" {
			t.Fatalf("expected frequent goal first, got %v", got)
		}
		if !slices.Contains(got, "周报格式：先列销售额与订单数") {
			t.Fatalf("expected preference memory in %v", got)
		}
		if !slices.Contains(got, "库存预警：低于十件时标红") {
			t.Fatalf("expected experience memory in %v", got)
		}
		if !slices.Contains(got, "检查首页流量趋势变化") {
			t.Fatalf("expected recent single goal in %v", got)
		}
		joined := strings.Join(got, "|")
		for _, forbidden := range []string{"失败", "取消", "定时任务", "查看记忆", "https://", "123e4567", "其他用户", "其他工程", "其他站点", "他人记忆", "他站记忆"} {
			if strings.Contains(joined, forbidden) {
				t.Fatalf("unexpected leakage %q in %v", forbidden, got)
			}
		}

		// 删除记忆后不再召回
		if err := aiSvc.DeletePersonalMemory(ctx, 10, "p1", "s1", "", "周报格式"); err != nil {
			t.Fatal(err)
		}
		after, err := taskSvc.SuggestPrompts(ctx, 10, "p1", "s1", 4)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(after, "|"), "周报格式") {
			t.Fatalf("forgotten memory still suggested: %v", after)
		}
		if !slices.Contains(after, "主要仓库：华东一号仓") {
			t.Fatalf("expected fact memory to backfill after delete, got %v", after)
		}
	})
}
