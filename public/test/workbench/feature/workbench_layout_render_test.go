package feature

import (
	"context"
	workbenchservice "go_wp/internal/module/workbench/service"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"go_wp/internal/builder/extensions/presets"
	blockcontract "go_wp/internal/module/block/contract"
	blockservice "go_wp/internal/module/block/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	workbenchhttp "go_wp/internal/module/workbench/http"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

type stubPresentationInstances struct {
	presentationcontract.PresentationService
	inst *presentationcontract.InstanceResp
}

func (s stubPresentationInstances) Get(_ context.Context, _ *presentationcontract.GetReq) (*presentationcontract.InstanceResp, error) {
	return s.inst, nil
}

type layoutRenderEnv struct {
	engine                                     *web.Router
	projectID                                  string
	siteID                                     string
	pageID                                     string
	blockID                                    string
	templateID                                 string
	instanceID                                 string
	pageVersion, blockVersion, templateVersion int64
	pageThemeID                                string
	pageThemeSettings                          json.RawMessage
	blockKind, blockCategory, blockReuseMode   string
	defaultLang                                string
}

const layoutPageDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"type":"core.text","id":"t1","props":{"text":"布局回归标记"}}]}`

func newLayoutRenderEnv(t *testing.T) *layoutRenderEnv {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}
	ctx := context.Background()
	projects := projectservice.NewService(db)
	project, err := projects.Create(ctx, &projectdto.CreateReq{Name: "工作台布局回归工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败：%v", err)
	}
	sites := projectservice.NewSiteService(db, nil)
	site, err := sites.GetDefaultSite(ctx, project.ID)
	if err != nil {
		t.Fatalf("读取测试工程默认站点失败：%v", err)
	}
	pages := pageservice.NewService(db, nil, nil, projects, nil, nil, nil, nil)
	pages.Link(pageservice.PageLinkDeps{Sites: sites})
	page, err := pages.Create(ctx, &pagedto.CreateReq{
		ProjectID: project.ID, SiteID: site.ID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/layout-render", DraftDocument: json.RawMessage(layoutPageDoc),
	})
	if err != nil {
		t.Fatalf("创建测试页面失败：%v", err)
	}
	var themeSettings json.RawMessage
	if page.ThemeID != "" {
		theme, err := projects.GetTheme(ctx, page.ThemeID)
		if err != nil {
			t.Fatalf("读取夹具主题失败：%v", err)
		}
		themeSettings = theme.Settings
	}
	blocks := blockservice.NewService(db, projects, nil)
	block, err := blocks.Create(ctx, &blockcontract.CreateReq{
		ProjectID: project.ID, Name: "布局回归块", Document: json.RawMessage(layoutPageDoc),
	})
	if err != nil {
		t.Fatalf("创建测试块失败：%v", err)
	}
	defaultLang, err := projects.DefaultLocale(ctx, project.ID)
	if err != nil {
		t.Fatalf("读取工程默认语种失败：%v", err)
	}
	templatesSvc := contenttemplateservice.NewService(db, projects, core.NewEntitySourceRegistry())
	tpl, err := templatesSvc.Create(ctx, &contenttemplatecontract.CreateReq{
		EntityType: contenttemplatemodel.EntityTypeHeader, Name: "布局回归页眉",
		ProjectID: project.ID, DraftDocument: []byte(layoutPageDoc),
	})
	if err != nil {
		t.Fatalf("创建测试模板失败：%v", err)
	}
	instanceID := "11111111-2222-3333-4444-555555555555"
	h := workbenchhttp.New(workbenchservice.New(pages, projects, blocks, templatesSvc, nil), pages, projects, nil, nil, nil, stubPresentationInstances{inst: &presentationcontract.InstanceResp{
		ID: instanceID, ProjectID: project.ID, EntityType: "product", EntityID: "p-1",
		RenderMode: presentationcontract.RenderModeDocument, Document: json.RawMessage(layoutPageDoc),
	}})

	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	pageview.InstallOnRouter(engine)
	engine.Group("").Scene("workbench").Page().GET("/workbench", h.Workbench)
	if err := engine.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	return &layoutRenderEnv{
		engine: engine, projectID: project.ID, pageID: page.ID, siteID: site.ID,
		blockID: block.ID, templateID: tpl.ID, instanceID: instanceID,
		pageVersion: page.DraftVersion, blockVersion: block.Version, templateVersion: tpl.DraftVersion,
		pageThemeID: page.ThemeID, pageThemeSettings: themeSettings,
		blockKind: block.Kind, blockCategory: block.Category, blockReuseMode: block.ReuseMode,
		defaultLang: defaultLang,
	}
}

func assertLayoutRenderedFully(t *testing.T, mode string, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s：状态码应为 200，实际 %d，body=%s", mode, rec.Code, firstN(rec.Body.String(), 300))
	}
	body := rec.Body.String()

	for _, needle := range []string{"</html>", "id=\"wb-canvas\"", "id=\"wb-save-draft\"", "id=\"wb-promote-template\"", "id=\"wb-promote-panel\"", "data-promote-endpoint=\"/api/contenttemplate/create\"", "id=\"wb-bootstrap\"", "id=\"wb-meta\"", "wb-canvas-toolbar", "id=\"wb-sidebar-restore\"", "data-tab=\"layout\"", "data-tab=\"motion\""} {
		if !strings.Contains(body, needle) {
			t.Fatalf("%s：页面未渲染完整（缺 %q，共 %d 字节）：%s", mode, needle, len(body), firstN(body, 400))
		}
	}

	boot, styles := strings.Index(body, "/static/js/ui/theme-boot.js"), strings.Index(body, "/static/css/theme.min.css")
	if !strings.Contains(body, `data-ui-surface="console"`) || !strings.Contains(body, `data-theme-toggle`) || boot < 0 || styles < 0 || boot > styles {
		t.Fatalf("%s：工作台必须使用控制台主题，且在首个样式表之前恢复主题", mode)
	}
	t.Logf("%s：整页渲染完整，共 %d 字节", mode, len(body))
	return body
}

// canvasIsland 读取真实布局的 JSON 数据岛，不经客户端镜像类型。
func canvasIsland[T any](t *testing.T, body, id string) (decoded T) {
	t.Helper()
	_, tail, start := strings.Cut(body, `<script type="application/json" id="`+id+`">`)
	raw, _, end := strings.Cut(tail, "</script>")
	if !start || !end {
		t.Fatalf("缺少完整数据岛 %s", id)
	}
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("数据岛 %s 不是预期 JSON：%v", id, err)
	}
	return decoded
}

func TestWorkbenchLayoutRendersFullyInAllModes(t *testing.T) {
	env := newLayoutRenderEnv(t)
	if env == nil {
		return
	}
	assert := func(t *testing.T, kind, id, target string, metaWant map[string]any, wants ...string) {
		t.Helper()
		rec := httptest.NewRecorder()
		env.engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		body := assertLayoutRenderedFully(t, kind, rec)
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Fatalf("%s：缺少该模式应有的标记 %q", kind, want)
			}
		}
		meta := canvasIsland[map[string]any](t, body, "wb-meta")
		blocks, ok := meta["blocks"].([]any)
		if !ok {
			t.Fatalf("块摘要应为数组，实际 %T", meta["blocks"])
		}
		var blockFound bool
		for _, row := range blocks {
			block, ok := row.(map[string]any)
			if !ok || block["id"] != env.blockID {
				continue
			}
			blockFound = true
			want := map[string]any{
				"id": env.blockID, "projectId": env.projectID, "name": "布局回归块", "kind": env.blockKind,
				"category": env.blockCategory, "reuseMode": env.blockReuseMode, "presetKey": nil, "presetVersion": nil,
			}
			if !reflect.DeepEqual(block, want) {
				t.Fatalf("块摘要的字段和值不符：实际 %v，期望 %v", block, want)
			}
		}
		if !blockFound {
			t.Fatal("画布数据岛没有工程里已创建的区块")
		}
		delete(meta, "blocks")
		targetSpec, ok := workbenchhttp.EditTargetFor(kind)
		if !ok {
			t.Fatalf("未注册编辑目标 %s", kind)
		}
		metaWant["pageId"], metaWant["projectId"] = id, env.projectID
		metaWant["target"], metaWant["businessPresets"] = targetSpec, presets.BusinessPresets()
		// 画布元数据带当前编辑语种：没传 lang 时回落到工程默认语种。
		metaWant["lang"] = env.defaultLang
		metaWant["mediaBaseUrl"], metaWant["componentActions"] = upload.BaseURL(), builder.ComponentActions()
		encoded, err := json.Marshal(metaWant)
		if err != nil {
			t.Fatal(err)
		}
		var want map[string]any
		if err := json.Unmarshal(encoded, &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(meta, want) {
			t.Fatalf("元数据字段和值不符：\n实际 %v\n期望 %v", meta, want)
		}
		// 控件表必须是数组；特意查一个选项字段，同时验证 jsonx 对 0 / false 的编码。
		schemas := canvasIsland[map[string][]map[string]any](t, body, "wb-schemas")
		for _, ctl := range schemas["core.text"] {
			if ctl["key"] != "mode" {
				continue
			}
			options := []any{map[string]any{"value": "richtext", "label": "富文本"}, map[string]any{"value": "plaintext", "label": "纯文本"}}
			if ctl["min"] != float64(0) || ctl["hidden"] != false || !reflect.DeepEqual(ctl["options"], options) {
				t.Fatalf("控件的零值或可选项编码不符：%v", ctl)
			}
			return
		}
		t.Fatal("未找到文本组件的 mode 控件")
	}

	t.Run("页面模式", func(t *testing.T) {
		assert(t, "page", env.pageID, "/workbench?id="+env.pageID,
			map[string]any{"siteId": env.siteID, "draftPath": "/layout-render", "version": env.pageVersion, "themeId": env.pageThemeID, "themeSettings": env.pageThemeSettings},
			"id=\"wb-publish\"", "/workbench/preview?id=")
	})
	t.Run("块模式", func(t *testing.T) {
		assert(t, "block", env.blockID, "/workbench?block="+env.blockID+"&returnUrl=%2Fadmin%2Fblocks",
			map[string]any{"draftPath": "", "version": env.blockVersion, "saveBase": "block", "blockName": "布局回归块", "kind": env.blockKind, "returnUrl": "/admin/blocks"},
			`src="/workbench/block/preview?editor=1&amp;id=`+env.blockID)
	})
	t.Run("模板模式", func(t *testing.T) {
		assert(t, "template", env.templateID, "/workbench?template="+env.templateID+"&projectId="+env.projectID,
			map[string]any{"draftPath": "", "version": env.templateVersion, "saveBase": "template", "templateName": "布局回归页眉", "entityType": "header", "entityId": "", "noEntity": true},
			"id=\"wb-template-mode\"", "/workbench/template/preview?")
	})
	t.Run("实例模式", func(t *testing.T) {
		assert(t, "instance", env.instanceID, "/workbench?instance="+env.instanceID,
			map[string]any{"draftPath": "", "version": 0, "saveBase": "instance", "entityType": "product", "entityId": "p-1", "instanceMode": true, "renderMode": presentationcontract.RenderModeDocument},
			"id=\"wb-instance-mode\"", "instance=")
	})
}

func TestEditorTextsUseEditingLocale(t *testing.T) {
	env := newLayoutRenderEnv(t)
	if env == nil {
		return
	}
	i18n.InjectForTest(map[string]map[string]string{
		"pageHeadingLink": {"zh-CN": "中文编辑", "en-US": "Editing <header> & {name}"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	for _, tc := range []struct{ lang, cookie, want string }{
		{"en-US", "zh-CN", "Editing &lt;header&gt; &amp; {name}"},
		{"zh-CN", "en-US", "中文编辑"},
	} {
		r := httptest.NewRequest("GET", "/workbench?id="+env.pageID+"&lang="+tc.lang, nil)
		r.AddCookie(&http.Cookie{Name: "lang", Value: tc.cookie})
		rec := httptest.NewRecorder()
		env.engine.ServeHTTP(rec, r)
		body := assertLayoutRenderedFully(t, tc.lang, rec)
		if !strings.Contains(body, `<template id="wb-editor-texts">`) || !strings.Contains(body, `data-wb-text="pageHeadingLink">`+tc.want+`</span>`) || strings.Contains(body, `data-wb-text="wbCat001"`) {
			t.Fatalf("词典命中、转义或缺词回退错误，编辑 %s 后台 %s", tc.lang, tc.cookie)
		}
		if strings.Count(body, `<option value="`+tc.lang+`" selected`) != 1 {
			t.Fatalf("编辑语种选择器应选中 %s 一次", tc.lang)
		}
		meta := canvasIsland[map[string]any](t, body, "wb-meta")
		if _, has := meta["i18n"]; has || meta["lang"] != tc.lang || !strings.Contains(body, "editor=1&amp;lang="+tc.lang) {
			t.Fatalf("编辑语种、预览链接或元数据契约不一致")
		}
	}
}
