package feature

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	orderhttp "go_wp/internal/module/order/inbound/http"
	orderservice "go_wp/internal/module/order/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

type scopeProjects struct {
	aicontract.WorkbenchContextPort
	rows  []aicontract.WorkbenchProject
	sites projectcontract.SiteReader
	kb    knowledgecontract.SearchService
	calls int
}

func (p *scopeProjects) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return p.rows, nil
}

func (p *scopeProjects) ListSkills(context.Context, string) ([]aicontract.WorkbenchSkill, error) {
	return []aicontract.WorkbenchSkill{{Key: "knowledge_search"}}, nil
}

func (p *scopeProjects) ListSites(ctx context.Context, projectID string) ([]aicontract.WorkbenchSite, error) {
	p.calls++
	rows, err := p.sites.ListSites(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var out []aicontract.WorkbenchSite
	for _, r := range rows {
		out = append(out, aicontract.WorkbenchSite{ID: r.ID, ProjectID: r.ProjectID, Name: r.Name})
	}
	return out, nil
}
func (p *scopeProjects) GetSite(ctx context.Context, projectID, siteID string) (*aicontract.WorkbenchSite, error) {
	row, err := p.sites.GetSite(ctx, projectID, siteID)
	if err != nil || row == nil {
		return nil, err
	}
	return &aicontract.WorkbenchSite{ID: row.ID, ProjectID: row.ProjectID, Name: row.Name}, nil
}
func (p *scopeProjects) SearchKnowledge(ctx context.Context, projectID, siteID, query string, limit int) ([]aicontract.WorkbenchKnowledge, error) {
	rows, err := p.kb.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, SiteID: siteID, Query: query, Limit: limit, NaturalLanguage: true})
	if err != nil {
		return nil, err
	}
	var out []aicontract.WorkbenchKnowledge
	for _, r := range rows {
		out = append(out, aicontract.WorkbenchKnowledge{Scope: r.Scope, SiteID: r.SiteID, SourceType: r.SourceType, DocKey: r.DocKey, Title: r.Title, VersionNo: r.VersionNo, ChunkNo: r.ChunkNo, Snippet: r.Snippet})
	}
	return out, nil
}

func assertWorkbenchKnowledge(t *testing.T, db *gorm.DB, sites projectcontract.SiteReader, kb knowledgecontract.SearchService, project, siteA, siteB string) {
	ctx := context.Background()
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	if _, err := enforcer.AddRoleForUser("101", "role_reader"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddNamedGroupingPolicy("g2", "role_reader", "active"); err != nil {
		t.Fatal(err)
	}
	for _, policy := range [][3]string{
		{"/api/ai/chat", "POST", "ai:chat"},
		{"/api/project/list", "GET", "project:list"},
		{"/api/sites/list", "GET", "project:site_list"},
		{"/admin/knowledge", "GET", "kb:read"},
		{"/admin/ai/skills", "GET", "skill:list"},
		{"/admin/ai/skills/run", "POST", "skill:run"},
	} {
		if _, err := enforcer.AddPolicy("role_reader", policy[0], policy[1], policy[2]); err != nil {
			t.Fatal(err)
		}
	}

	projects := &scopeProjects{sites: sites, kb: kb, rows: []aicontract.WorkbenchProject{{ID: project}}}
	module := aihttp.NewAIModule(aihttp.AIDeps{Platform: &platform.Platform{DB: db}, WorkbenchCtx: projects})
	bootstrap := func(projectID, siteID string) *aidto.WorkbenchBootstrapResp {
		t.Helper()
		res, err := module.TaskService.WorkbenchBootstrap(ctx, 101, &aidto.WorkbenchBootstrapQueryReq{ProjectID: projectID, SiteID: siteID}, module.OpenAPITools)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if b := bootstrap("", ""); len(b.Sites) != 0 || projects.calls != 0 || len(b.Skills) != 1 {
		t.Fatalf("个人范围应可用知识检索技能，且不枚举工程站点 %+v", b)
	}
	if b := bootstrap(project, siteA); len(b.Sites) != 2 || projects.calls != 1 || len(b.Skills) != 1 {
		t.Fatalf("站点或技能目录异常 %+v", b)
	}
	form := &aidto.FabAskFormReq{
		ProjectID: project, SiteID: siteA, Writing: true, Quote: "请打开 https://example.invalid/hidden",
		CtxPath: "/admin/orders?token=private", CtxTitle: "订单管理",
	}
	if err := module.Service.SavePersonalMemory(ctx, 101, project, siteA, "fact", "仓库", "雪梨在华东"); err != nil {
		t.Fatal(err)
	}
	msg, _, err := module.Service.FabInput(ctx, 101, form, "雪梨")
	if err != nil || msg.ExecutionMode != aiservice.ExecModeReadOnly || msg.UserText != "雪梨" || strings.Contains(msg.Input, "https://") || strings.Contains(msg.Input, "华东") || strings.Contains(msg.TurnAdvice, "private") || !strings.Contains(msg.TurnAdvice, `source="page_selection"`) || !strings.Contains(msg.TurnAdvice, "纯文本") || !strings.Contains(msg.MemoryContext, "华东") {
		t.Fatalf("悬浮助手写作或记忆上下文错误 %+v %v", msg, err)
	}
	multiInput := `按以下顺序生成多个字段，仅返回 JSON 二维数组。每项为 [字段名,纯文本]。字段名按顺序为 ["name","subtitle","seoTitle"]`
	multi, _, err := module.Service.FabInput(ctx, 101, form, multiInput)
	if err != nil || multi.ExecutionMode != aiservice.ExecModeReadOnly || multi.UserText != multiInput || !strings.Contains(multi.TurnAdvice, "JSON 字符串二维数组") || !strings.Contains(multi.TurnAdvice, "[字段名,纯文本]") || !strings.Contains(msg.TurnAdvice, "单个字段的纯文本") {
		t.Fatalf("单字段和多字段辅助填写协议不符 %+v %v", multi, err)
	}
	if _, err := module.Sessions.AppendEvent(ctx, aidto.AppendEventReq{SessionKey: msg.SessionKey, UserID: 101, Kind: "user", Content: "本站提问", ProviderKey: "custom", ModelID: "m"}); err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{siteA, siteB, ""} {
		history, err := module.Service.FabHistory(ctx, 101, &aidto.WorkbenchBootstrapQueryReq{ProjectID: project, SiteID: sid}, module.Sessions)
		if err != nil || (sid == siteA) != (len(history.Items) == 1) {
			t.Fatalf("历史跨站或缺失 %s %+v %v", sid, history, err)
		}
	}
	form.Writing, form.SiteID = false, siteB
	second, _, err := module.Service.FabInput(ctx, 101, form, "雪梨")
	if err != nil || second.ExecutionMode != aiservice.ExecModeConfirm || second.MemoryContext != "" || msg.SessionKey == second.SessionKey {
		t.Fatalf("悬浮助手站点隔离错误 %+v %v", second, err)
	}
	form.SiteID = siteA
	if err := module.Service.DeletePersonalMemory(ctx, 101, project, siteA, "fact", "仓库"); err != nil {
		t.Fatal(err)
	}
	again, _, err := module.Service.FabInput(ctx, 101, form, "雪梨")
	if err != nil || again.MemoryContext != "" || msg.SessionKey != again.SessionKey {
		t.Fatalf("删除记忆后同一会话不应重复注入 %+v %v", again, err)
	}
	t.Run("order_source_site", func(t *testing.T) {
		for _, row := range [][3]string{{siteA, "ORDER-A1", "paid"}, {siteA, "ORDER-A2", "pending"}, {siteB, "ORDER-B", "completed"}} {
			if err := db.Exec("INSERT INTO orders (project_id,source_site_id,order_no,status,total,attribution,create_time,update_time) VALUES (?,?,?,?,1000,'{}'::jsonb,now(),now())", project, row[0], row[1], row[2]).Error; err != nil {
				t.Fatal(err)
			}
		}
		r := web.New(nil)
		orders := orderhttp.OrderModule{Service: orderservice.NewService(orderservice.ServiceDeps{DB: db}), Deps: orderhttp.OrderDeps{Platform: &platform.Platform{DB: db, OpenAPI: r.Group("/api/v1").JSON()}}}
		orders.Setup()
		tools := aiservice.NewOpenAPIToolProvider(noopActingIssuer{}, nil)
		tools.LinkAssistant(module.Service)
		tools.SetRouter(r)
		tools.SetRoutes(r.APIEntries())
		for _, tc := range []struct {
			site, page, order string
			total, completed  int
		}{{siteA, "1", "ORDER-A2", 2, 0}, {siteA, "2", "ORDER-A1", 2, 0}, {siteB, "1", "ORDER-B", 1, 1}} {
			scope := aiservice.WithOverview(ctx, 101, project, tc.site)
			res, err := tools.Run(scope, 101, "call_api", `{"method":"GET","path":"/api/v1/orders?limit=1&page=`+tc.page+`"}`)
			if err != nil || res.Status != aienums.ToolCallStatusOK {
				t.Fatalf("订单 API 调用失败 %+v %v", res, err)
			}
			var reply struct {
				Data struct {
					Total, CountsAll int
					Counts           map[string]int
					List             []struct{ OrderNo string }
				}
			}
			if err = json.Unmarshal([]byte(res.Text), &reply); err != nil {
				t.Fatal(err)
			}
			got := reply.Data
			if got.Total != tc.total || got.CountsAll != tc.total || got.Counts["completed"] != tc.completed || got.Counts["paid"] != 1-tc.completed || got.Counts["pending"] != 1-tc.completed || len(got.List) != 1 || got.List[0].OrderNo != tc.order {
				t.Fatalf("订单列表或统计跨站 %+v", got)
			}
		}
		if res, err := tools.Run(aiservice.WithOverview(ctx, 101, project, siteA), 101, "call_api", `{"method":"GET","path":"/api/v1/orders?sourceSiteId=`+siteB+`"}`); err != nil || res.Status != aienums.ToolCallStatusForbidden {
			t.Fatal("越站订单查询未拦截", res, err)
		}
	})
	const args = `{"query":"春日绿植"}`
	check := func(owner int64, projectID, siteID, params string, want aienums.ToolCallStatus) string {
		t.Helper()
		scope := aiservice.WithOverview(ctx, owner, projectID, siteID)
		r, err := module.OpenAPITools.Run(scope, 101, "knowledge_search", params)
		if err != nil || r.Status != want {
			t.Fatalf("知识检索状态 %v %v 期望 %s", r, err, want)
		}
		return r.Text
	}
	for _, test := range []struct{ site, include, exclude string }{{siteA, "site-a-only", "site-b-only"}, {siteB, "site-b-only", "site-a-only"}, {"", "shared-brand", "site-"}} {
		text := check(101, project, test.site, `{"query":"请参考春日绿植品牌关键词优化首页。"}`, aienums.ToolCallStatusOK)
		if !strings.Contains(text, `source="knowledge_search"`) || !strings.Contains(text, "shared-brand") || !strings.Contains(text, test.include) || strings.Contains(text, test.exclude) {
			t.Fatalf("站点知识检索越界或遗漏 %s", text)
		}
	}
	req := &aidto.WorkbenchStreamReq{ProjectID: project, SiteID: siteA, Input: "春日绿植", SkillKey: "knowledge_search"}
	turn, err := module.Service.WorkbenchInput(ctx, 101, req)
	if err != nil || strings.Contains(turn.Input, "site-a-only") || !strings.Contains(turn.Knowledge, "site-a-only") || strings.Contains(turn.Knowledge, "site-b-only") {
		t.Fatalf("知识片段只能作为本轮独立资料 %+v %v", turn, err)
	}
	check(102, project, siteA, args, aienums.ToolCallStatusForbidden)
	check(101, uuid.NewString(), siteA, args, aienums.ToolCallStatusForbidden)
	check(101, project, uuid.NewString(), args, aienums.ToolCallStatusForbidden)
	check(101, project, siteA, `{"query":"春日绿植","siteId":"`+siteB+`"}`, aienums.ToolCallStatusArgsError)
	projects.rows = append(projects.rows, aicontract.WorkbenchProject{ID: uuid.NewString()})
	if text := check(101, "", "", args, aienums.ToolCallStatusOK); strings.Contains(text, "shared-brand") || strings.Contains(text, "site-") {
		t.Fatal("个人检索借用了工程知识", text)
	}

	if ok, err := enforcer.RemovePolicy("role_reader", "/admin/knowledge", "GET", "kb:read"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	check(101, project, siteA, args, aienums.ToolCallStatusForbidden)
	if _, err = module.Service.WorkbenchInput(ctx, 101, req); err == nil {
		t.Fatal("知识权限撤销后仍可显式选择技能")
	}
	if ok, err := enforcer.RemovePolicy("role_reader", "/api/sites/list", "GET", "project:site_list"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	before := projects.calls
	if b := bootstrap(project, ""); len(b.Sites) != 0 || len(b.Skills) != 0 || projects.calls != before {
		t.Fatal("撤销知识和站点权限后不能再查站点或返回知识检索技能")
	}
	if _, err := module.TaskService.WorkbenchBootstrap(ctx, 101, &aidto.WorkbenchBootstrapQueryReq{ProjectID: project, SiteID: siteA}, module.OpenAPITools); err == nil {
		t.Fatal("撤销站点权限后仍接受旧选择")
	}
	if _, _, err := module.Service.FabInput(ctx, 101, form, "雪梨"); err == nil {
		t.Fatal("撤销站点权限后仍可提问")
	}
	if _, err := module.Service.FabHistory(ctx, 101, &aidto.WorkbenchBootstrapQueryReq{ProjectID: project, SiteID: siteA}, module.Sessions); err == nil {
		t.Fatal("撤权后仍可读取本站历史")
	}
	if ok, err := enforcer.RemoveNamedGroupingPolicy("g2", "role_reader", "active"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := module.TaskService.WorkbenchBootstrap(ctx, 101, &aidto.WorkbenchBootstrapQueryReq{}, module.OpenAPITools); err == nil {
		t.Fatal("停用角色后不能初始化")
	}
}
