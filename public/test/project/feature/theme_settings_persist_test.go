package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	pagecontract "go_wp/internal/module/page/contract"
	projectdto "go_wp/internal/module/project/dto"
	projecthttp "go_wp/internal/module/project/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// themePagesStub 只实现保存主题时真正会被调用的三条页面刷新能力。
//
// 其余方法由嵌入的接口提供（未调用即 nil panic），从而不必为一条落库判据
// 伪造整个 PageService。页面刷新本身是另一条业务链，本用例只证明
// 「主题设置经生产处理器写进数据库并可回读」。
type themePagesStub struct {
	pagecontract.PageService
	markedTheme string
}

func (s *themePagesStub) MarkStaleForTheme(_ context.Context, themeID string) ([]string, error) {
	s.markedTheme = themeID
	return nil, nil
}

// themeBlocksStub 只实现主题设置页读取块候选的那一条查询。
type themeBlocksStub struct {
	blockcontract.BlockService
}

func (themeBlocksStub) List(context.Context, *blockdto.ListReq) ([]blockdto.BlockResp, error) {
	return nil, nil
}

// TestThemeSettingsSavePersistsThroughProductionHandler 证明工作台主题保存的真实落库：
// 生产 SaveThemeSettings 处理器 + 真实 project service + 迁移 PG，保存后回读数据库。
func TestThemeSettingsSavePersistsThroughProductionHandler(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := projectservice.NewService(db)
	ctx := context.Background()

	project, err := svc.Create(ctx, &projectdto.CreateReq{Name: "官网"})
	if err != nil {
		t.Fatalf("创建工程失败: %v", err)
	}
	themes, err := svc.ListThemes(ctx, project.ID)
	if err != nil || len(themes) == 0 {
		t.Fatalf("新工程应有初始皮肤: %v", err)
	}
	theme := &themes[0]

	pages := &themePagesStub{}
	h := projecthttp.NewThemeAdminHandle(svc, pages, themeBlocksStub{})

	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Group("").Fragment().POST("/admin/themes/settings/save", h.SaveThemeSettings)

	form := url.Values{
		"id":             {theme.ID},
		"colors.primary": {"#0f766e"},
		"colors.text":    {"#111827"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/themes/settings/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存应成功（200），实际 %d：%s", rec.Code, rec.Body.String())
	}

	// 真实落库：从数据库回读，而不是看响应。
	got, err := svc.GetTheme(ctx, theme.ID)
	if err != nil {
		t.Fatalf("回读主题失败: %v", err)
	}
	raw := string(got.Settings)
	if !strings.Contains(raw, "#0f766e") || !strings.Contains(raw, "#111827") {
		t.Fatalf("主题设置未落库: %s", raw)
	}
	if pages.markedTheme != theme.ID {
		t.Fatalf("保存后应批量标记该主题页面 stale，实际 %q", pages.markedTheme)
	}
}

func TestThemeRejectsUnsafeWritesAndCorruptEdit(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	svc := projectservice.NewService(db)
	p, err := svc.Create(ctx, &projectdto.CreateReq{Name: "主题配置"})
	if err != nil {
		t.Fatal(err)
	}
	themes, err := svc.ListThemes(ctx, p.ID)
	if err != nil || len(themes) == 0 {
		t.Fatalf("初始主题 %v", err)
	}
	theme := themes[0]
	for _, raw := range []string{`{"colors":{"primary":"red;}"}}`, `{"colors":{"colorSchemeMode":"bad"}}`, `null`} {
		if _, err := svc.CreateTheme(ctx, &projectdto.ThemeCreateReq{ProjectID: p.ID, Name: "不安全", Settings: []byte(raw)}); err != projectservice.ErrInvalidThemeSettings {
			t.Fatalf("创建应拒绝 %s %v", raw, err)
		}
		if _, err := svc.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: theme.ID, Settings: []byte(raw)}); err != projectservice.ErrInvalidThemeSettings {
			t.Fatalf("更新应拒绝 %s %v", raw, err)
		}
	}
	got, err := svc.GetTheme(ctx, theme.ID)
	if err != nil || string(got.Settings) != string(theme.Settings) {
		t.Fatalf("拒绝后主题改变 %v", err)
	}
	const broken = `{"colors":{"primary":"red;}"}}`
	if err := db.Table("themes").Where("id = ?", theme.ID).Update("settings", broken).Error; err != nil {
		t.Fatal(err)
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	h := projecthttp.NewThemeAdminHandle(svc, &themePagesStub{}, themeBlocksStub{})
	engine.GET("/admin/themes/settings", h.ThemeSettings).Page(projecthttp.ThemeSettingsPageTemplate)
	if err := engine.Group("/admin/themes/settings").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/themes/settings?id="+theme.ID, nil))
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "red;}") {
		t.Fatalf("损坏配置应受控拒绝 %d %s", rec.Code, rec.Body.String())
	}
	if _, err := projectservice.SaveThemeForm(ctx, svc, theme.ID, &projectdto.ThemeSettingsFormReq{}); err != projectservice.ErrInvalidThemeSettings {
		t.Fatalf("不能静默覆盖损坏主题 %v", err)
	}
}
