package feature

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	skilldto "go_wp/internal/module/skill/dto"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/public/test/support"
)

func seedProject(t *testing.T, db *gorm.DB, id, name string) {
	t.Helper()
	if err := db.Table("projects").Create(&struct {
		ID        string    `gorm:"column:id;primaryKey"`
		Name      string    `gorm:"column:name"`
		Settings  []byte    `gorm:"column:settings;type:jsonb"`
		CreatedAt time.Time `gorm:"column:create_time;autoCreateTime"`
		UpdatedAt time.Time `gorm:"column:update_time;autoUpdateTime"`
	}{ID: id, Name: name, Settings: []byte(`{}`)}).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
}

// TestNativeKnowledgeSkill 验证内置技能只依赖原生知识检索，且运行快照可追溯版本与参数。
func TestNativeKnowledgeSkill(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "eeeeeeee-1111-1111-1111-111111111111"
	seedProject(t, db, projectID, "技能测试站")
	ctx := context.Background()
	knowledge := knowledgeservice.New(db, nil)
	if err := knowledge.Import(ctx, &knowledgedto.KnowledgeImportReq{
		Project: projectID, DocKey: "policy", Title: "退款政策",
		Content: "退款需要订单号，退款期限为签收后七天。",
	}); err != nil {
		t.Fatalf("导入知识失败: %v", err)
	}
	svc := skillservice.New(db, knowledge, nil)
	if err := svc.EnsureBuiltins(ctx); err != nil {
		t.Fatalf("登记内置技能失败: %v", err)
	}
	if err := svc.Toggle(ctx, &skilldto.SkillToggleReq{
		Project: projectID, Skill: "knowledge_search", Enabled: "true",
	}); err != nil {
		t.Fatalf("启用技能失败: %v", err)
	}
	result, err := svc.Run(ctx, &skilldto.SkillRunReq{
		Project: projectID, Skill: "knowledge_search", Params: `{"query":"退款期限","limit":5}`,
	}, 7)
	if err != nil {
		t.Fatalf("运行技能失败: %v", err)
	}
	if len(result.Hits) == 0 {
		t.Fatalf("技能没有返回知识引用: %+v", result)
	}
	page, err := svc.Page(ctx, projectID)
	if err != nil || len(page.Runs) != 1 || page.Runs[0].Status != "completed" {
		t.Fatalf("运行快照不符: %+v %v", page, err)
	}
	enabled := map[string]bool{}
	for _, row := range page.Skills {
		if row.NextEnabled == row.Enabled {
			t.Fatalf("技能切换目标不能等于当前状态：%+v", row)
		}
		enabled[row.Key] = row.Enabled
	}
	if len(enabled) != 8 || !enabled["knowledge_search"] || !enabled["page_design"] || !enabled["on_page_seo_checker"] {
		t.Fatalf("技能启用状态不符: %+v", page.Skills)
	}
}

// TestDisabledSkillRejected 钉住：未启用的技能不执行。
func TestDisabledSkillRejected(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "ffffffff-1111-1111-1111-111111111111"
	seedProject(t, db, projectID, "停用技能站")
	ctx := context.Background()
	svc := skillservice.New(db, knowledgeservice.New(db, nil), nil)
	if err := svc.EnsureBuiltins(ctx); err != nil {
		t.Fatalf("登记内置技能失败: %v", err)
	}
	if _, err := svc.Run(ctx, &skilldto.SkillRunReq{
		Project: projectID, Skill: "knowledge_search", Params: `{"query":"x"}`,
	}, 7); err == nil {
		t.Fatal("未启用技能不应执行")
	}
}
