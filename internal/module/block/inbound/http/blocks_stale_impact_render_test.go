package blockhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func blocksLayoutData(base map[string]any) map[string]any {
	lang := "zh-CN"
	base["csrf_token"] = "test-token"
	base["lang"] = lang
	base["t"] = templates.TranslateFunc(lang)
	base["langs"] = templates.LanguageOptions(lang)
	base["lang_redirect"] = "/admin/blocks"
	base["canAccess"] = func(path string, method ...string) bool {
		m := "GET"
		if len(method) > 0 && method[0] != "" {
			m = method[0]
		}
		switch m + " " + path {
		case "GET /admin/pages/stale", "POST /api/block/create", "POST /api/block/delete", "POST /api/block/bulk-delete":
			return true
		}
		return false
	}
	base["resource"] = func(path, method string) *pageview.Resource {
		switch method + " " + path {
		case "POST /api/block/create", "POST /api/block/delete", "POST /api/block/bulk-delete":
			return &pageview.Resource{URL: path, Title: "区块"}
		}
		return nil
	}
	return base
}

func blocksRow(id, name, kind, reuseMode string) map[string]any {
	return map[string]any{
		"ID": id, "Name": name, "Kind": kind, "ReuseMode": reuseMode,
		"UpdatedAt": utils.NewJSONTime(time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)), "RefCount": int64(2),
	}
}

func renderBlocksPage(t *testing.T, data map[string]any) string {
	t.Helper()
	if err := logger.Init(logger.Config{BaseDir: t.TempDir()}); err != nil {
		t.Fatalf("logger init: %v", err)
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.GET("/page", func(c *web.Ctx) { c.HTML(http.StatusOK, "admin/block/blocks.html", blocksLayoutData(data)) })
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin/blocks 渲染失败，状态 %d", rec.Code)
	}
	body := rec.Body.String()

	if !strings.Contains(body, "</html>") {
		t.Fatalf("admin/blocks 未渲染到布局尾部（模板在某一行中断，列表可能整块消失）")
	}
	return body
}

func blocksBaseData(rows bool) map[string]any {
	data := map[string]any{
		"title": "区块管理", "menu": "blocks",
		"Projects": []map[string]any{{"ID": "prj", "Name": "站点"}}, "SelectedProject": "prj",
		"Headers": []map[string]any{}, "Footers": []map[string]any{}, "Blocks": []map[string]any{},
	}
	if rows {
		data["Headers"] = []map[string]any{blocksRow("b1", "站点页眉", "header", "global")}
		data["Footers"] = []map[string]any{blocksRow("b2", "站点页脚", "footer", "global")}
		data["Blocks"] = []map[string]any{
			blocksRow("b3", "信任徽章", "trust", "global"),
			blocksRow("b4", "商品卡", "block", "template"),
		}
	}
	return data
}

func TestBlocksListIsSingleTable(t *testing.T) {
	cases := []struct {
		name string
		rows bool
	}{
		{"三类都有行", true},
		{"三类全空", false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			body := renderBlocksPage(t, blocksBaseData(tc.rows))

			if n := strings.Count(body, `class="data-table"`); n != 1 {
				t.Errorf("data-table 数量 = %d，期望 1（三段合并成一张表）", n)
			}
			if n := strings.Count(body, "table-scroll"); n != 1 {
				t.Errorf("table-scroll 数量 = %d，期望 1", n)
			}

			wantCheckAll := 0
			if tc.rows {
				wantCheckAll = 1
			}
			if n := strings.Count(body, "data-check-all"); n != wantCheckAll {
				t.Errorf("data-check-all 数量 = %d，期望 %d（唯一性必须由结构保证，不再依赖跨段 if）", n, wantCheckAll)
			}

			if !strings.Contains(body, "<thead") || !strings.Contains(body, "类型") {
				t.Error("空态/有数据两种形态下表头都必须在，且含「类型」列")
			}

			if !tc.rows && !strings.Contains(body, `colspan="6"`) {
				t.Error("空态行的 colspan 应为 6（名称/类型/复用方式/更新时间/影响面/操作；无数据时不声明批量选择列）")
			}
			if !tc.rows && !strings.Contains(body, "还没有全局块") {
				t.Error("三类全空时缺合并后的唯一空态")
			}
		})
	}
}

func TestBlocksListKeepsSelectionAndDeleteWiring(t *testing.T) {
	body := renderBlocksPage(t, blocksBaseData(true))

	for _, want := range []string{

		`method="post" action="/api/block/bulk-delete"`, `data-write-status`,
		`name="ids"`, "data-check-item", "data-bulk-bar", "data-bulk-count",
		"data-filter-input", "data-filter-text", "data-filter-empty",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("合并表后缺少 %q：批量选择 / 筛选链路断了", want)
		}
	}

	for _, id := range []string{"b1", "b2", "b3", "b4"} {
		if !strings.Contains(body, `id="block-del-`+id+`"`) {
			t.Errorf("缺少 id=block-del-%s 的行内删除表单（表格外的 form 关联不到按钮）", id)
		}
		if !strings.Contains(body, `form="block-del-`+id+`"`) {
			t.Errorf("缺少 form=block-del-%s 的删除按钮关联", id)
		}
	}
	if n := strings.Count(body, `id="block-del-`); n != 4 {
		t.Errorf("行内删除表单数量 = %d，期望 4（每个块一个，id 不得重复）", n)
	}
}

func TestBlocksStaleImpactTierStalePage(t *testing.T) {
	data := blocksBaseData(true)
	data["StaleImpact"] = map[string]any{
		"Available": true,
		"Pages":     []map[string]any{{"ID": "pg1", "Path": "/blog/hello-world", "ProjectName": "站点"}},
		"Total":     1, "Truncated": false, "Limit": 8, "Hint": "",
	}
	body := renderBlocksPage(t, data)

	for _, want := range []string{
		"1", "个页面有更新未发布",
		`class="badge badge-warning"`,
		`href="/admin/pages/stale"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("有 stale 时缺少 %q", want)
		}
	}

	for _, notWant := range []string{
		"/blog/hello-world",
		`<details class="section-fold card">`,
		`<section class="card">`,
	} {
		if strings.Contains(body, notWant) {
			t.Errorf("列表页不该再渲染 %q —— 清单已移入抽屉", notWant)
		}
	}
}

func TestBlocksStaleImpactTierNone(t *testing.T) {
	data := blocksBaseData(true)
	data["StaleImpact"] = map[string]any{
		"Available": true, "Pages": []map[string]any{}, "Total": 0, "Truncated": false, "Limit": 30, "Hint": "",
	}
	body := renderBlocksPage(t, data)

	if !strings.Contains(body, "当前没有待重建的页面") {
		t.Error("Total=0 时缺「当前没有待重建的页面」这一档")
	}
	if strings.Contains(body, "个页面有更新未发布") {
		t.Error("没有 stale 时页头不应显示待重建徽章")
	}
	if strings.Contains(body, `class="badge badge-warning"`) {
		t.Error("没有 stale 时不该给待重建入口")
	}
}

func TestBlocksStaleImpactTierUnavailableKeepsHint(t *testing.T) {
	hint := blockImpactProjectReadFailedMsg
	data := blocksBaseData(true)
	data["StaleImpact"] = map[string]any{
		"Available": false, "Pages": []map[string]any{}, "Total": 0, "Truncated": false,
		"Limit": 8, "Hint": hint,
	}
	body := renderBlocksPage(t, data)

	if !strings.Contains(body, hint.Fallback) {
		t.Error("Available=false 时必须展示取词后的可选提示（读失败不能与「无待重建」合并成一档）")
	}
	if strings.Contains(body, "当前没有待重建的页面") {
		t.Error("读失败被显示成了「没有待重建」：故障被静默")
	}
	if strings.Contains(body, "个页面有更新未发布") {
		t.Error("Available=false 时不应显示待重建徽章")
	}
}

func TestBlocksStaleImpactMissingKeyStillRenders(t *testing.T) {
	body := renderBlocksPage(t, blocksBaseData(true))
	if strings.Contains(body, "待重建影响面") || strings.Contains(body, "个页面有更新未发布") {
		t.Error("缺 StaleImpact 键时不该渲染任何影响面元素")
	}
	if !strings.Contains(body, "data-check-all") {
		t.Error("缺可选键影响了列表渲染（整页在某一行中断）")
	}
}

func TestBlocksWriteFormsUseNativePost(t *testing.T) {
	body := renderBlocksPage(t, blocksBaseData(true))

	for _, want := range []string{
		`method="post" action="/api/block/delete"`,
		`method="post" action="/api/block/bulk-delete"`,

		`data-write-status`, `data-write-host`, `data-write-result`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("缺少 %q：写入口没接上 原生 POST + Jet 片段", want)
		}
	}
	newPage, err := os.ReadFile("../../../../templates/admin/block/block_new.html")
	if err != nil {
		t.Fatalf("读新建页模板失败: %v", err)
	}
	for _, want := range []string{`<form x-write`, `action="/api/block/create"`, `nav="[data-block-created-link]"`} {
		if !strings.Contains(string(newPage), want) {
			t.Errorf("新建页缺少 %q", want)
		}
	}

	for _, stale := range []string{
		`action="/admin/blocks/create`, `action="/admin/blocks/delete`,
		`action="/admin/blocks/bulk-delete`, `data-write-url`, `hx-confirm=`,
	} {
		if strings.Contains(body, stale) {
			t.Errorf("仍残留旧协议属性 %q", stale)
		}
	}

	if n := strings.Count(body, `data-write-status`); n < 2 {
		t.Errorf("结果区数量 = %d，期望至少 2（批量 / 行内删除各一）", n)
	}
}

func TestBlocksStaleDrawerUsesFragmentFailure(t *testing.T) {
	h := &Handle{}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	const path = "/admin/blocks/stale/drawer"
	engine.GET(path, web.NoStore, h.BlocksStaleDrawer).Fragment(StalePagesDrawerTemplate)
	if err := engine.Group(path).BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		load   func(context.Context, int) (*StalePageSummary, error)
		status int
	}{
		{"未装配", nil, 404},
		{"读取失败", func(context.Context, int) (*StalePageSummary, error) { return nil, errors.New("SQLSTATE 42P01") }, 500},
		{"契约空结果", func(context.Context, int) (*StalePageSummary, error) { return nil, nil }, 500},
		{"正常空清单", func(context.Context, int) (*StalePageSummary, error) { return &StalePageSummary{}, nil }, 200},
	} {
		h.listStalePages = tc.load
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		body := rec.Body.String()
		if rec.Code != tc.status || body == "" || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "<html") || strings.Contains(body, "data-ui-error") != (tc.status >= 400) {
			t.Errorf("%s 响应状态或片段错误: %d %s", tc.name, rec.Code, body)
		}
	}
}
