package aiworkspace_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/internal/routers/aiworkspace"
	"go_wp/pkg/database/sqlsplit"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
	"go_wp/pkg/web/actor"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

func TestPersonalWorkspaceWithoutProjectTables(t *testing.T) {
	db, err := support.NewPGTestDB(t)
	if err != nil {
		t.Skipf("测试库不可用：%v", err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	modules := aiworkspace.PersonalManifests()
	must(modulekit.Validate(modules))
	var tables []string
	for _, m := range modules {
		tables = append(tables, m.Tables...)
	}
	ddl, err := schema.TableStructureSQL(tables)
	must(err)
	must(db.Transaction(func(tx *gorm.DB) error {
		for _, sql := range sqlsplit.Split("CREATE SCHEMA IF NOT EXISTS ext_shared; CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA ext_shared;\n" + ddl) {
			if err := tx.Exec(sql).Error; err != nil {
				return err
			}
		}
		return nil
	}))
	for _, absent := range []string{"projects", "sites", "kb_documents", "skill_bindings", "ai_operation", "ai_tool_reuse"} {
		if db.Migrator().HasTable(absent) {
			t.Fatalf("个人装配不应引入 %s", absent)
		}
	}
	const uid = 37
	ctx := actor.WithActor(context.Background(), actor.Actor{ID: uid})
	other := actor.WithActor(context.Background(), actor.Actor{ID: 38})
	kb := knowledgeservice.New(db, nil)
	skills := skillservice.New(db, kb, nil)
	must(skills.EnsureBuiltins(ctx))
	work := aiworkspace.New(kb, skills, nil)
	must(kb.Import(ctx, &knowledgedto.KnowledgeImportReq{Title: "快递说明", Content: "清晨发车，傍晚到达。"}))
	hits, err := work.SearchKnowledge(ctx, "", "", "清晨", 3)
	must(err)
	if len(hits) != 1 || hits[0].Scope != "personal" {
		t.Fatalf("个人知识检索异常 %+v", hits)
	}
	hits, err = work.SearchKnowledge(other, "", "", "清晨", 3)
	must(err)
	if len(hits) != 0 {
		t.Fatal("跨账号命中个人知识")
	}
	result, err := work.RunSkill(ctx, "", "knowledge_search", `{"query":"清晨"}`, uid)
	must(err)
	if !strings.Contains(result, "傍晚到达") {
		t.Fatalf("知识技能未返回个人资料 %s", result)
	}
	if _, err = work.RunSkill(other, "", "knowledge_search", `{"query":"清晨"}`, uid); err == nil {
		t.Fatal("允许冒用账号运行")
	}
	pid, sid := uuid.NewString(), uuid.NewString()
	if _, err = work.SearchKnowledge(ctx, pid, "", "清晨", 3); err == nil {
		t.Fatal("无目录仍从工程检索")
	}
	if _, err = work.SearchKnowledge(ctx, "", sid, "清晨", 3); err == nil {
		t.Fatal("无工程仍能携带站点")
	}
	if _, err = work.ListSkills(ctx, pid); err == nil {
		t.Fatal("无目录仍列出工程技能")
	}
	if _, err = work.RunSkill(ctx, pid, "knowledge_search", `{"query":"清晨"}`, uid); err == nil {
		t.Fatal("无目录仍能运行工程技能")
	}
	if _, err = work.RecallDesign(ctx, pid, "键盘", "清晨"); err == nil {
		t.Fatal("无目录仍可回忆工程设计")
	}
	module := aihttp.NewAIModule(aihttp.AIDeps{Platform: &platform.Platform{DB: db}, WorkbenchCtx: work})
	module.Service.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{
		Context: work, Access: func(int64) (aiservice.WorkbenchAccess, error) {
			return aiservice.WorkbenchAccess{
				Chat: true, ListProjects: true, ListSites: true, ListSkills: true, RunSkills: true, ReadKnowledge: true, ListSessions: true,
			}, nil
		},
	}})
	boot, err := module.TaskService.WorkbenchBootstrap(ctx, uid, &aidto.WorkbenchBootstrapQueryReq{}, module.OpenAPITools)
	must(err)
	if len(boot.Skills) == 0 || len(boot.Projects) != 0 || len(boot.Sites) != 0 {
		t.Fatalf("初始化不符合个人范围 %+v", boot)
	}
	if err = module.Service.ValidateWorkbenchScope(ctx, uid, pid, sid); err == nil {
		t.Fatal("允许绑定不存在的工程和站点")
	}
	ev, err := module.Sessions.AppendEvent(ctx, aidto.AppendEventReq{SessionKey: "personal-qa", UserID: uid, Kind: "user", Content: "个人工作台如何导入文档？"})
	must(err)
	events, total, err := module.Sessions.ListEvents(ctx, ev.Session.ID, 1, 20, uid)
	must(err)
	if total != 1 || len(events) != 1 {
		t.Fatalf("个人会话事件数错误 %d", total)
	}
	task, err := module.TaskService.CreateWorkbenchTask(ctx, uid, &aidto.TaskCreateReq{Goal: "核对快递时间"})
	must(err)
	history, err := module.TaskService.ListWithCounts(ctx, uid, "", "", "", "", 20)
	must(err)
	if len(history.Tasks) != 1 || history.Tasks[0].ID != task.ID {
		t.Fatal("历史任务未保存")
	}
	_, err = module.TaskService.Get(ctx, uid, task.ID)
	must(err)
	id, err := module.Service.CreateDailySchedule(ctx, uid, "", "", "08:30", "核对快递时间", "local", "test")
	must(err)
	daily, err := module.Service.ListDailySchedules(ctx, uid, "", "")
	must(err)
	if len(daily) != 1 || daily[0].ID != id {
		t.Fatal("个人计划未保存")
	}
	must(module.Service.StopDailySchedule(ctx, uid, "", "", id))
}
