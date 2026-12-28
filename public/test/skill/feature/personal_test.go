package feature

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	skillcontract "go_wp/internal/module/skill/contract"
	skilldto "go_wp/internal/module/skill/dto"
	skillmodel "go_wp/internal/module/skill/model"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/database"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

func TestPersonalSkills(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	alice := actor.WithActor(t.Context(), actor.Actor{ID: 7})
	bob := actor.WithActor(t.Context(), actor.Actor{ID: 8})
	svc := skillservice.New(db, nil, nil)
	if err := svc.EnsureBuiltins(t.Context()); err != nil {
		t.Fatal(err)
	}
	read := func(ctx context.Context, project string) *skilldto.SkillPageResp {
		t.Helper()
		page, err := svc.Page(ctx, project)
		if err != nil || page.Selected != project {
			t.Fatalf("范围错误 %+v %v", page, err)
		}
		return page
	}
	if page := read(alice, ""); len(page.Skills) != 7 || len(page.Projects) != 0 || len(page.Runs) != 0 {
		t.Fatal("不依赖工程即可查看七个原生分析技能", page)
	}
	req := skillcontract.RunRequest{SkillKey: "content_auditor", Params: `{"query":"核对证据","text":"计划说明禁止保存"}`}
	if _, err := svc.Page(t.Context(), ""); repoStatus(err) != 403 {
		t.Fatal("匿名读取", err)
	}
	if _, err := svc.Page(alice, uuid.NewString()); repoStatus(err) != 403 {
		t.Fatal("无工程模块时不得接受指定工程", err)
	}
	req.ActorID = 7
	for _, ctx := range []context.Context{t.Context(), bob} {
		if _, err := svc.RunForJob(ctx, req); repoStatus(err) != 403 {
			t.Fatal("任务外部伪造身份", err)
		}
	}
	req.ActorID = 0
	if out, err := svc.RunForJob(alice, req); err != nil || out.Status != "completed" {
		t.Fatalf("个人原生运行 %+v %v", out, err)
	}
	if a, b := read(alice, ""), read(bob, ""); len(a.Runs) != 1 || len(b.Runs) != 0 {
		t.Fatal("个人历史串读")
	}
	switchSkill := func(ctx context.Context, key, next string) {
		t.Helper()
		if err := svc.Toggle(ctx, &skilldto.SkillToggleReq{Skill: key, Enabled: next}); err != nil {
			t.Fatal(err)
		}
	}
	switchSkill(alice, req.SkillKey, "false")
	if _, err := svc.RunForJob(alice, req); repoStatus(err) != 409 {
		t.Fatal("停用的技能仍可用", err)
	}
	if _, err := svc.RunForJob(bob, req); err != nil {
		t.Fatal("其他账号被联动停用", err)
	}
	pid := uuid.NewString()
	seedProject(t, db, pid, "技能工程")
	svc = skillservice.New(db, nil, repositoryProjects{{ID: pid, Name: "技能工程"}})
	if page := read(alice, ""); len(page.Projects) != 1 || len(page.Runs) != 1 {
		t.Fatal("存在工程时未保留个人空间")
	}
	req.ProjectID = pid
	if _, err := svc.RunForJob(alice, req); err != nil {
		t.Fatal("工程误用个人设置", err)
	}
	if page := read(bob, pid); len(page.Runs) != 1 {
		t.Fatal("有权工程成员无法查看工程运行记录")
	}
	if page := read(alice, ""); len(page.Runs) != 1 {
		t.Fatal("个人目录混入工程历史")
	}

	preview := func(ctx context.Context, value string) *skilldto.RepositoryPreview {
		t.Helper()
		p, err := svc.PreviewRepository(ctx, &skilldto.RepositoryPreviewReq{Repository: "https://github.com/example/design", Archive: repositoryUpload(t, value)}, 0)
		if err != nil || p.Project != "" {
			t.Fatal("个人预览", err)
		}
		return p
	}
	first := preview(alice, "180ms")
	cmd := &skilldto.RepositoryActivateReq{Skill: first.Skill, Version: first.Version}
	if err := svc.ActivateRepository(bob, cmd, 8, false); repoStatus(err) != 409 {
		t.Fatal("跨账号确认预览", err)
	}
	cmd.Project = pid
	if err := svc.ActivateRepository(alice, cmd, 7, false); repoStatus(err) != 409 {
		t.Fatal("将个人预览装入工程", err)
	}
	cmd.Project = ""
	if err := svc.ActivateRepository(alice, cmd, 7, false); err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context, want string) {
		t.Helper()
		res, err := svc.RunForJob(ctx, skillcontract.RunRequest{SkillKey: first.Skill, Params: `{"query":"悬停动效"}`})
		if err != nil || !bytes.Contains(res.Result, []byte(want)) || bytes.Contains(res.Result, []byte("do not run")) {
			t.Fatal("版本隔离或脚本过滤错误", err)
		}
	}
	run(alice, "180ms")
	if _, err := svc.RunForJob(bob, skillcontract.RunRequest{SkillKey: first.Skill, Params: "hover"}); repoStatus(err) != 404 {
		t.Fatal("跨账号读取个人版本", err)
	}
	if _, err := svc.RunForJob(alice, skillcontract.RunRequest{ProjectID: pid, SkillKey: first.Skill, Params: "hover"}); repoStatus(err) != 404 {
		t.Fatal("工程读取个人版本", err)
	}
	cmd.Version = preview(bob, "350ms").Version
	if err := svc.ActivateRepository(bob, cmd, 8, false); err != nil {
		t.Fatal(err)
	}
	cmd.Version = preview(alice, "240ms").Version
	if err := svc.ActivateRepository(alice, cmd, 7, false); err != nil {
		t.Fatal(err)
	}
	run(alice, "240ms")
	run(bob, "350ms")
	rows := read(alice, "").Skills
	row := rows[len(rows)-1]
	if row.Key != first.Skill || len(row.History) != 1 || row.History[0].Version != first.Version {
		t.Fatal("个人历史版本错误", row)
	}
	cmd.Generation, cmd.Version = row.Generation, first.Version
	if err := svc.ActivateRepository(bob, cmd, 8, true); repoStatus(err) != 409 {
		t.Fatal("跨账号恢复", err)
	}
	if err := svc.ActivateRepository(alice, cmd, 7, true); err != nil {
		t.Fatal(err)
	}
	run(alice, "180ms")
	switchSkill(alice, first.Skill, "false")
	run(bob, "350ms")
	if _, err := svc.RunForJob(alice, skillcontract.RunRequest{SkillKey: first.Skill, Params: "hover"}); repoStatus(err) != 409 {
		t.Fatal("个人仓库停用失败", err)
	}
}

func TestPersonalKnowledgeSkill(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	alice := actor.WithActor(t.Context(), actor.Actor{ID: 7})
	bob := actor.WithActor(t.Context(), actor.Actor{ID: 8})
	knowledge := knowledgeservice.New(db, nil)
	svc := skillservice.New(db, knowledge, nil)
	if err := svc.EnsureBuiltins(alice); err != nil {
		t.Fatal(err)
	}
	if err := knowledge.Import(alice, &knowledgedto.KnowledgeImportReq{DocKey: "policy", Title: "个人说明", Content: "签收后七天，凭退货凭证申请售后。"}); err != nil {
		t.Fatal(err)
	}
	req := skillcontract.RunRequest{SkillKey: "knowledge_search", Params: `{"query":"退货凭证"}`}
	if got, err := svc.RunForJob(alice, req); err != nil || !bytes.Contains(got.Result, []byte("签收后七天")) || !bytes.Contains(got.Result, []byte(`"scope":"personal"`)) {
		t.Fatal("本人无工程知识检索失败", err)
	}
	if got, err := svc.RunForJob(bob, req); err != nil || bytes.Contains(got.Result, []byte("签收后七天")) {
		t.Fatal("知识跨账号泄漏", err)
	}
	svc.Link(func(int64) (skillservice.Access, error) { return skillservice.Access{}, nil })
	if _, err := svc.RunForJob(alice, req); repoStatus(err) != 403 {
		t.Fatal("知识读取撤权后仍可调用", err)
	}
}

// 真实非绕过角色下验证三张表的读写隔离，并在同一事务内切换账号检验身份清理。
func TestPersonalSkillRLS(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := skillservice.New(db, nil, nil)
	if err := svc.EnsureBuiltins(t.Context()); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	role := "sk_check_" + uuid.NewString()[:8]
	tables := []string{"skill_personal_bindings", "skill_personal_run_snapshots", "skill_personal_repository_versions"}
	for _, stmt := range []string{"CREATE ROLE " + role + " NOLOGIN NOBYPASSRLS", "GRANT USAGE ON SCHEMA public TO " + role, "GRANT SELECT, INSERT, UPDATE, DELETE ON " + strings.Join(tables, ",") + " TO " + role, "SET LOCAL ROLE " + role} {
		if err := tx.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int64) {
		t.Helper()
		for _, table := range tables {
			var n int64
			if err := tx.Table(table).Count(&n).Error; err != nil || n != want {
				t.Fatalf("%s 可见 %d，预期 %d，错误 %v", table, n, want, err)
			}
		}
	}
	for _, uid := range []int64{7, 8} {
		ctx := database.WithTxCtx(actor.WithActor(t.Context(), actor.Actor{ID: uid}), tx, "")
		if err := svc.Toggle(ctx, &skilldto.SkillToggleReq{Skill: "page_design", Enabled: "false"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RunForJob(ctx, skillcontract.RunRequest{SkillKey: "seo_keyword_research", Params: "旅行杯"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.PreviewRepository(ctx, &skilldto.RepositoryPreviewReq{Repository: "https://github.com/example/design", Archive: repositoryUpload(t, "240ms")}, 0); err != nil {
			t.Fatal(err)
		}
		check(0)
	}
	for _, uid := range []int64{7, 8} {
		if err := skillmodel.ScopeOwnerTx(tx, uid); err != nil {
			t.Fatal(err)
		}
		check(1)
		for _, table := range tables {
			if r := tx.Exec("DELETE FROM "+table+" WHERE owner_id <> ?", uid); r.Error != nil || r.RowsAffected != 0 {
				t.Fatal("可删除其他账号记录", r.Error)
			}
		}
	}
}

func TestProjectSkillBackgroundJob(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	project := uuid.NewString()
	seedProject(t, db, project, "后台工程")
	svc := skillservice.New(db, nil, nil)
	if err := svc.EnsureBuiltins(t.Context()); err != nil {
		t.Fatal(err)
	}
	svc.Link(func(int64) (skillservice.Access, error) { return skillservice.Access{}, nil })
	req := skillcontract.RunRequest{ProjectID: project, SkillKey: "seo_keyword_research", Params: "工程测试", ActorID: 7}
	if _, err := svc.RunForJob(t.Context(), req); err != nil {
		t.Fatal("已领取的后台任务必须保留工程归属", err)
	}
	ctx := actor.WithActor(t.Context(), actor.Actor{ID: 7})
	if _, err := svc.RunForJob(ctx, req); repoStatus(err) != 403 {
		t.Fatal("用户请求不能绕过工程授权", err)
	}
	req.ProjectID = ""
	if _, err := svc.RunForJob(t.Context(), req); repoStatus(err) != 403 {
		t.Fatal("后台任务不能仅凭参数探查个人空间", err)
	}
	if page, err := svc.Page(ctx, ""); err != nil || len(page.Runs) != 0 {
		t.Fatal("后台工程任务出现在个人历史", err)
	}
}
