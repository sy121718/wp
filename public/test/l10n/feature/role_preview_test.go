package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	aicontract "go_wp/internal/module/ai/contract"
	l10ndto "go_wp/internal/module/l10n/dto"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/l10n"
	pageview "go_wp/pkg/view"
	jet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestRolePreviewGuardsAndPreservesDraft(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid := seedL10nProject(t, db, "role-preview")
	other := seedL10nProject(t, db, "role-preview-other")
	page := uuid.NewString()
	seedPageRow(t, db, pid, page, pageChainDoc)
	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	req := l10ndto.RolePreviewReq{ProjectID: pid, EntityType: l10n.EntityPage, EntityID: page, Lang: "en-US", SlotPath: "node/hd1/text", Role: "market_gb"}
	tr := &stubTranslator{text: map[string]string{req.SlotPath: "About us"}}
	inv := &spyInvalidator{}
	svc := newAISvc(t, db, reg, tr, inv, pid)
	svc.SetTranslator(tr, aicontract.MarketRoleKeys, nil)
	if _, err := svc.SaveSettings(ctx, l10nservice.SettingsInput{ProjectID: pid, ProviderKey: "site-provider", Model: "site-model"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{ProjectID: pid, EntityType: req.EntityType, EntityID: page, Lang: req.Lang, SlotPath: req.SlotPath, Text: "Human draft"}); err != nil {
		t.Fatal(err)
	}
	before := l10nRows(t, db, pid, page)
	if len(before) != 1 || before[0].DraftText == nil || *before[0].DraftText != "Human draft" {
		t.Fatalf("缺少人工稿 %+v", before)
	}
	editor, err := svc.Editor(ctx, l10ndto.ListReq{ProjectID: pid, EntityType: req.EntityType, EntityID: page, Lang: req.Lang}, "zh-CN", []string{"zh-CN", "en-US"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(editor.AIRoles, []string{"localization", "market_us", "market_gb"}) || !slices.Contains(editor.AIRoleFields, l10ndto.RoleField{Path: req.SlotPath, Source: "关于我们"}) {
		t.Fatalf("英文角色与已有人工译文的槽位不可见 %+v", editor)
	}
	for _, tc := range []struct {
		bad    func(*l10ndto.RolePreviewReq)
		status int
	}{
		{func(r *l10ndto.RolePreviewReq) { r.Lang = "zh-CN"; r.Role = "localization" }, 400},
		{func(r *l10ndto.RolePreviewReq) { r.Lang = "de-DE"; r.Role = "market_de" }, 400},
		{func(r *l10ndto.RolePreviewReq) { r.Role = "market_jp" }, 400},
		{func(r *l10ndto.RolePreviewReq) { r.Role = "security" }, 400},
		{func(r *l10ndto.RolePreviewReq) { r.SlotPath = "not-a-slot" }, 400},
		{func(r *l10ndto.RolePreviewReq) { r.ProjectID = other }, 404},
	} {
		bad := req
		tc.bad(&bad)
		preview, err := svc.PreviewRole(ctx, bad)
		if code, ok := facing.StatusOf(err); !ok || code != tc.status || preview != nil || tr.callCount() != 0 {
			t.Fatalf("无效请求 %+v，预览 %+v 错误 %v 调用 %d", bad, preview, err, tr.callCount())
		}
	}
	preview, err := svc.PreviewRole(ctx, req)
	if err != nil || preview == nil || preview.Text != "About us" || preview.Source != "关于我们" || preview.Role != req.Role || preview.Lang != req.Lang || tr.callCount() != 1 {
		t.Fatalf("角色预览 %+v 错误 %v 调用 %d", preview, err, tr.callCount())
	}
	in := tr.inputs[0]
	if in.SourceText != "关于我们" || in.Role != req.Role || in.ProviderKey != "site-provider" || in.Model != "site-model" || in.PreviousText != "" || in.PreviousSourceText != "" {
		t.Fatalf("使用错误来源或意外发送旧稿 %+v", in)
	}
	if after := l10nRows(t, db, pid, page); !reflect.DeepEqual(before, after) || len(inv.keys) != 0 {
		t.Fatalf("预览改变了译文或发布状态 %+v %+v %v", before, after, inv.keys)
	}
	if jobs, err := svc.Progress(ctx, pid); err != nil || jobs.Total != 0 {
		t.Fatalf("预览不应排队 %+v %v", jobs, err)
	}
}

func TestRolePreviewRendersWithPermissionAndEscapesCopy(t *testing.T) {
	access := map[string]bool{}
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool { return access[method+" "+path] }})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Next() })
	r.GET("/edit", func(c *web.Ctx) (web.Result, error) {
		return c.View("admin/l10n/translation_editor", l10ndto.EditorFacts{
			ProjectID: "p1", EntityType: "article", EntityID: "a1", DefaultLang: "zh-CN", Lang: "en-US", TargetLangs: []string{"en-US"},
			AIReady: true, AILangEnabled: true, AITargetLangs: []string{"en-US"}, AIRoles: []string{"localization", "market_us", "market_gb"},
			AIExperts:    []aicontract.ExpertOption{{Ref: "expert:test:5", Name: "<晴窗英文>", Base: "market_us"}},
			AIRoleFields: []l10ndto.RoleField{{Path: "title", Source: "陶瓷花盆"}}, AIRoleMaxRunes: 4096,
		}), nil
	})
	r.GET("/result", func(c *web.Ctx) (web.Result, error) {
		return c.Fragment("admin/l10n/components/role_preview", l10nservice.RolePreview{Role: "market_gb", ExpertName: "<晴窗英文>", Lang: "en-US", SlotPath: "title", Source: "陶瓷花盆", Text: "Ceramic pot</textarea><script>bad()</script>"}), nil
	})
	render := func(url string) string {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s 渲染失败 %d %s", url, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	const endpoint = `action="/api/translations/ai/role-preview"`
	access["GET /api/translations/list"] = true
	if strings.Contains(render("/edit"), endpoint) {
		t.Fatal("只有查看权限不应提供预览")
	}
	access["POST /api/translations/ai"] = true
	body := render("/edit")
	for _, want := range []string{endpoint, `name="role"`, `value="expert:test:5"`, "&lt;晴窗英文&gt;", `data-confirm=`, `value="market_gb"`, `value="market_us"`, "陶瓷花盆", `name="slotPath"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("角色入口缺少 %q", want)
		}
	}
	if strings.Contains(body, `value="market_jp"`) {
		t.Fatal("出现不匹配的角色")
	}
	res := render("/result")
	for _, want := range []string{`data-copy="#l10n-role-candidate"`, "&lt;晴窗英文&gt;", "陶瓷花盆", "en-US", "Ceramic pot", "&lt;script&gt;"} {
		if !strings.Contains(res, want) {
			t.Fatalf("角色预览缺少 %q %s", want, res)
		}
	}
	if strings.Contains(res, "<script>") || strings.Contains(res, "<form") {
		t.Fatalf("预览泄漏脚本或提交行为 %s", res)
	}
}
