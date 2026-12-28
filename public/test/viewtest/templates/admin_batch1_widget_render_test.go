package templates

import (
	analyticsdto "go_wp/internal/module/analytics/dto"
	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
	"go_wp/pkg/view"
	"golang.org/x/net/html"
	"net/url"
	"testing"
)

// Batch 1：三页四处懒加载占位改为声明式 div x-widget 后的真实渲染契约。
func TestBatch1WidgetPagesRenderAuthzAndRequest(t *testing.T) {
	seoData := func() map[string]any {
		return defectPageData(&analyticsdto.SEOOverview{
			Projects:        []projectcontract.ProjectResp{{ID: "p1", Name: "站点"}},
			SelectedProject: "p1",
			Paths:           []analyticsdto.PathCount{},
			HasPaths:        false,
		})
	}
	settingsData := func() map[string]any {
		return settingsRenderData([]map[string]any{{"ID": "p1", "Name": "站点"}}, "p1")
	}
	indexingData := func(run int64) func() map[string]any {
		return func() map[string]any {
			return defectPageData(&seodto.IndexingPageResp{
				Projects: []seodto.ProjectOption{{ID: "p1", Name: "站点"}},
				Selected: "p1",
				Run:      run,
			})
		}
	}

	cases := []struct {
		name     string
		tpl      string
		data     func() map[string]any
		path     string
		trigger  string
		swap     string
		run      string
		widgetID string
	}{
		{
			name: "SEO 抓取证据", tpl: "admin/analytics/seo.html", data: seoData,
			path: "/admin/traffic/index/crawl/evidence", trigger: "load", swap: "innerHTML",
		},
		{
			name: "站点设置流量绑定", tpl: "admin/project/settings.html", data: settingsData,
			path: "/admin/system/traffic-bindings", trigger: "load", swap: "innerHTML",
		},
		{
			name: "收录页 Sitemap", tpl: "admin/traffic/indexing.html", data: indexingData(0),
			path: "/admin/traffic/index/sitemap", trigger: "load", swap: "innerHTML",
		},
		{
			name: "收录页抓取记录（无 run）", tpl: "admin/traffic/indexing.html", data: indexingData(0),
			path: "/admin/traffic/index/crawl", trigger: "intersect", swap: "outerHTML", widgetID: "crawl-panel",
		},
		{
			name: "收录页抓取记录（带 run）", tpl: "admin/traffic/indexing.html", data: indexingData(7),
			path: "/admin/traffic/index/crawl", trigger: "intersect", swap: "outerHTML", run: "7", widgetID: "crawl-panel",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/授权", func(t *testing.T) {
			data := tc.data()
			var checked []string
			data["canAccess"] = func(raw string, method ...string) bool {
				u, err := url.Parse(raw)
				p := raw
				if err == nil {
					p = u.Path
				}
				checked = append(checked, p)
				return p == tc.path
			}
			root := defectDOM(t, tc.tpl, data)
			widgets := peAll(root, func(n *html.Node) bool {
				if n.Type != html.ElementNode || !peHasAttr(n, "data-widget") {
					return false
				}
				u, err := url.Parse(peAttr(n, "data-read-src"))
				return err == nil && u.Path == tc.path
			})
			if len(widgets) != 1 {
				t.Fatalf("应渲染 1 个 %s 组件，实际 %d 个", tc.path, len(widgets))
			}
			foundAuthz := false
			for _, a := range checked {
				if a == tc.path {
					foundAuthz = true
					break
				}
			}
			if !foundAuthz {
				t.Fatalf("canAccess 应直接按组件自身 src 判定，收到 %v，期望含 %q", checked, tc.path)
			}
			w := widgets[0]
			if peAttr(w, "data-widget-state") != "loading" {
				t.Errorf("占位状态 = %q，期望 loading", peAttr(w, "data-widget-state"))
			}
			if peAttr(w, "data-read-trigger") != tc.trigger {
				t.Errorf("data-read-trigger = %q，期望 %q", peAttr(w, "data-read-trigger"), tc.trigger)
			}
			if peAttr(w, "data-read-target") != "this" {
				t.Errorf("data-read-target = %q，期望 this", peAttr(w, "data-read-target"))
			}
			if peAttr(w, "data-read-swap") != tc.swap {
				t.Errorf("data-read-swap = %q，期望 %q", peAttr(w, "data-read-swap"), tc.swap)
			}
			for _, cls := range []string{"ui-widget", "card", "card-body"} {
				if !peClass(w, cls) {
					t.Errorf("占位缺少类 %q（swap=%s 后卡片样式会丢）", cls, tc.swap)
				}
			}
			if tc.widgetID != "" {
				if peAttr(w, "id") != tc.widgetID {
					t.Errorf("占位 id = %q，期望 %q", peAttr(w, "id"), tc.widgetID)
				}
			} else if peAttr(w, "id") != "" {
				t.Errorf("非抓取记录占位不应带 id，实际 %q", peAttr(w, "id"))
			}

			// data-read-src 经 HTML 属性解码后再核对路径与查询参数。
			parsed, err := url.Parse(peAttr(w, "data-read-src"))
			if err != nil {
				t.Fatalf("解析 data-read-src 失败: %v", err)
			}
			if parsed.Path != tc.path {
				t.Errorf("data-read-src 路径 = %q，期望 %q", parsed.Path, tc.path)
			}
			q := parsed.Query()
			if q.Get("project") != "p1" {
				t.Errorf("project = %q，期望 p1", q.Get("project"))
			}
			if tc.run != "" {
				if q.Get("run") != tc.run {
					t.Errorf("run = %q，期望 %q", q.Get("run"), tc.run)
				}
			} else if q.Has("run") {
				t.Errorf("无 run 时不应带 run 参数，实际 data-read-src=%q", peAttr(w, "data-read-src"))
			}
		})

		t.Run(tc.name+"/拒绝", func(t *testing.T) {
			data := tc.data()
			var checked []string
			data["canAccess"] = func(raw string, method ...string) bool {
				u, err := url.Parse(raw)
				p := raw
				if err == nil {
					p = u.Path
				}
				checked = append(checked, p)
				return false
			}
			root := defectDOM(t, tc.tpl, data)
			assertNoWidgetRequest(t, root, tc.path)
			foundDenyAuthz := false
			for _, a := range checked {
				if a == tc.path {
					foundDenyAuthz = true
					break
				}
			}
			if !foundDenyAuthz {
				t.Fatalf("拒绝分支 canAccess 收到 %v，期望含 %q", checked, tc.path)
			}
		})

		t.Run(tc.name+"/未注入权限", func(t *testing.T) {
			data := tc.data()
			delete(data, "canAccess")
			root := defectDOM(t, tc.tpl, data)
			assertNoWidgetRequest(t, root, tc.path)
		})
	}
}

func assertNoWidgetRequest(t *testing.T, root *html.Node, path string) {
	t.Helper()
	if n := len(peAll(root, func(n *html.Node) bool { return n.Type == html.ElementNode && peHasAttr(n, "data-widget") })); n != 0 {
		t.Fatalf("无权限或未注入时不应输出占位，实际 %d 个", n)
	}
	if n := len(peAll(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return false
		}
		u, err := url.Parse(peAttr(n, "data-read-src"))
		return err == nil && u.Path == path
	})); n != 0 {
		t.Fatalf("无权限或未注入时不应输出请求 %q", path)
	}
}

// 原工程选择条件保留：无可用工程时三页都不输出对应占位与请求。
func TestBatch1WidgetPagesRespectProjectGuard(t *testing.T) {
	allowAll := func(string, ...string) bool { return true }
	cases := []struct {
		name string
		tpl  string
		data map[string]any
		path string
	}{
		{
			name: "SEO 无工程", tpl: "admin/analytics/seo.html", path: "/admin/traffic/index/crawl/evidence",
			data: defectPageData(&analyticsdto.SEOOverview{Projects: []projectcontract.ProjectResp{}, Paths: []analyticsdto.PathCount{}, HasPaths: false}),
		},
		{
			name: "站点设置无工程", tpl: "admin/project/settings.html", path: "/admin/system/traffic-bindings",
			data: settingsRenderData(nil, ""),
		},
		{
			name: "收录页无选中工程", tpl: "admin/traffic/indexing.html", path: "/admin/traffic/index/crawl",
			data: defectPageData(&seodto.IndexingPageResp{Projects: []seodto.ProjectOption{{ID: "p1", Name: "站点"}}, Selected: ""}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.data["canAccess"] = allowAll
			assertNoWidgetRequest(t, defectDOM(t, tc.tpl, tc.data), tc.path)
		})
	}
}

// 对照真实片段响应：抓取记录保留 id 与轮询/批次切换目标，抓取证据保留轮询。
func TestBatch1CrawlFragmentsKeepPollingAndTargets(t *testing.T) {
	run := seodto.CrawlRunRow{ID: 7, Status: "running", CanCancel: true, StartURL: "https://example.com", StartedAt: "2026-01-01 10:00"}
	panel := &seodto.CrawlPanelResp{
		ProjectID:   "p1",
		Running:     true,
		HasRun:      true,
		Runs:        []seodto.CrawlRunRow{run},
		SelectedRun: run,
		Findings:    []seodto.CrawlFindingRow{},
		HasFindings: false,
	}
	crawlRoot := defectDOM(t, "admin/traffic/components/crawl.html", defectPageData(panel))
	panels := peAll(crawlRoot, func(n *html.Node) bool {
		return n.Type == html.ElementNode && peAttr(n, "id") == "crawl-panel"
	})
	if len(panels) != 1 {
		t.Fatalf("#crawl-panel 应唯一，实际 %d 个", len(panels))
	}
	p := panels[0]
	if !peClass(p, "card") || !peClass(p, "card-body") {
		t.Errorf("抓取记录根节点应保留 card card-body，实际 class=%q", peAttr(p, "class"))
	}
	if peAttr(p, "data-read-trigger") != "poll" || peAttr(p, "data-read-interval") != "2000" || peAttr(p, "data-read-target") != "this" || peAttr(p, "data-read-swap") != "outerHTML" {
		t.Errorf("抓取记录轮询属性变化: trigger=%q target=%q swap=%q",
			peAttr(p, "data-read-trigger"), peAttr(p, "data-read-target"), peAttr(p, "data-read-swap"))
	}
	u, err := url.Parse(peAttr(p, "data-read-src"))
	if err != nil {
		t.Fatalf("解析抓取记录轮询地址失败: %v", err)
	}
	if u.Path != "/admin/traffic/index/crawl" || u.Query().Get("project") != "p1" || u.Query().Get("run") != "7" {
		t.Errorf("抓取记录轮询地址变化: %q", peAttr(p, "data-read-src"))
	}
	switches := peAll(crawlRoot, func(n *html.Node) bool {
		return n.Type == html.ElementNode && peAttr(n, "data-read-target") == "#crawl-panel"
	})
	if len(switches) != 1 {
		t.Fatalf("批次切换链接应指向 #crawl-panel 且唯一，实际 %d 个", len(switches))
	}
	switchURL, err := url.Parse(peAttr(switches[0], "data-read-src"))
	if err != nil {
		t.Fatalf("解析批次切换地址失败: %v", err)
	}
	if peAttr(switches[0], "data-read-swap") != "outerHTML" ||
		switchURL.Path != "/admin/traffic/index/crawl" ||
		switchURL.Query().Get("project") != "p1" || switchURL.Query().Get("run") != "7" {
		t.Errorf("批次切换目标变化: data-read-src=%q data-read-swap=%q", peAttr(switches[0], "data-read-src"), peAttr(switches[0], "data-read-swap"))
	}

	evidence := &seodto.CrawlPanelResp{
		ProjectID:   "p1",
		Running:     true,
		HasRun:      true,
		SelectedRun: run,
	}
	evidenceRoot := defectDOM(t, "admin/traffic/components/crawl_evidence.html", defectPageData(evidence))
	evs := peAll(evidenceRoot, func(n *html.Node) bool {
		return n.Type == html.ElementNode && peAttr(n, "id") == "crawl-evidence"
	})
	if len(evs) != 1 {
		t.Fatalf("#crawl-evidence 应唯一，实际 %d 个", len(evs))
	}
	ev := evs[0]
	if peAttr(ev, "data-read-trigger") != "poll" || peAttr(ev, "data-read-interval") != "3000" || peAttr(ev, "data-read-target") != "this" || peAttr(ev, "data-read-swap") != "outerHTML" {
		t.Errorf("抓取证据轮询属性变化: trigger=%q target=%q swap=%q",
			peAttr(ev, "data-read-trigger"), peAttr(ev, "data-read-target"), peAttr(ev, "data-read-swap"))
	}
	evURL, err := url.Parse(peAttr(ev, "data-read-src"))
	if err != nil {
		t.Fatalf("解析抓取证据轮询地址失败: %v", err)
	}
	if evURL.Path != "/admin/traffic/index/crawl/evidence" || evURL.Query().Get("project") != "p1" {
		t.Errorf("抓取证据轮询地址变化: %q", peAttr(ev, "data-read-src"))
	}
}

func TestBatch1ReadonlyFragmentsStripWriteForms(t *testing.T) {
	t.Run("sitemap readonly omits sync form", func(t *testing.T) {
		data := defectPageData(&seodto.SitemapPanelResp{ProjectID: "p1", Source: "https://example.com/sitemap.xml", HasSync: true, Status: "complete", URLCount: 1, Shown: 1})
		data["canAccess"] = func(raw string, method ...string) bool { return raw == "/api/analytics/summary" }
		root := defectDOM(t, "admin/traffic/components/sitemap.html", data)
		if forms := peAll(root, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "form" }); len(forms) != 0 {
			t.Fatalf("只读用户不应收到 sitemap 同步表单，实际 %d 个", len(forms))
		}
		data["canAccess"] = func(raw string, method ...string) bool { return raw == "/admin/traffic/index/sitemap/sync" }
		rootWrite := defectDOM(t, "admin/traffic/components/sitemap.html", data)
		if forms := peAll(rootWrite, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "form" }); len(forms) != 1 {
			t.Fatalf("有写权限用户应收到 1 个 sitemap 同步表单，实际 %d 个", len(forms))
		}
	})

	t.Run("traffic bindings readonly omits form and edit controls", func(t *testing.T) {
		data := defectPageData(&seodto.TrafficBindingsFacts{ProjectID: "p1", GSCProperty: "sc-domain:example.com", GA4Property: "123456"})
		data["canAccess"] = func(raw string, method ...string) bool { return raw == "/api/sysconfig/get" }
		root := defectDOM(t, "admin/system/components/traffic_bindings.html", data)
		if forms := peAll(root, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "form" }); len(forms) != 0 {
			t.Fatalf("只读用户不应收到流量绑定保存表单，实际 %d 个", len(forms))
		}
		if inputs := peAll(root, func(n *html.Node) bool {
			return n.Type == html.ElementNode && (n.Data == "input" || n.Data == "select")
		}); len(inputs) != 0 {
			t.Fatalf("只读用户不应收到编辑控件，实际 %d 个", len(inputs))
		}
		data["canAccess"] = func(raw string, method ...string) bool { return raw == "/admin/system/traffic-bindings/save" }
		rootWrite := defectDOM(t, "admin/system/components/traffic_bindings.html", data)
		if forms := peAll(rootWrite, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "form" }); len(forms) != 1 {
			t.Fatalf("有写权限用户应收到流量绑定保存表单，实际 %d 个", len(forms))
		}
	})

	t.Run("indexing page omits empty crawl tab and unauthorized drawer buttons", func(t *testing.T) {
		data := defectPageData(&seodto.IndexingPageResp{
			Projects: []seodto.ProjectOption{{ID: "p1", Name: "站点"}},
			Selected: "p1",
		})
		// 生产端按抽屉 GET 同时检查流量读取与对应的写权限，再返回资源。
		const crawl = "/admin/traffic/index/crawl"
		const snapshot = "/admin/traffic/index/snapshots"
		for _, tc := range []struct {
			read        bool
			write, want string
		}{
			{false, "", ""}, {false, snapshot, ""}, {true, "", ""},
			{true, snapshot, "/admin/traffic/index/snapshot-form?project=p1"},
			{true, crawl, "/admin/traffic/index/crawl-form?project=p1"},
		} {
			data["canAccess"] = func(path string, method ...string) bool {
				if len(method) > 0 && method[0] == "POST" {
					return tc.write != "" && path == tc.write
				}
				return tc.read && path == crawl
			}
			data["resource"] = func(raw, method string) *view.Resource {
				u, err := url.Parse(raw)
				if err != nil {
					t.Fatal(err)
				}
				write := map[string]string{"/admin/traffic/index/snapshot-form": snapshot, "/admin/traffic/index/crawl-form": crawl}[u.Path]
				if method != "GET" || !tc.read || write == "" || tc.write != write {
					return nil
				}
				return &view.Resource{URL: raw, Title: write}
			}
			root := defectDOM(t, "admin/traffic/indexing.html", data)
			tabs := peAll(root, func(n *html.Node) bool { return n.Type == html.ElementNode && peAttr(n, "aria-controls") == "ix-crawl" })
			if !tc.read && len(tabs) != 0 {
				t.Fatalf("无抓取读权限时不应留下空页签，实际 %d 个", len(tabs))
			}
			btns := peAll(root, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.Data == "button" && peHasAttr(n, "data-drawer-src")
			})
			if tc.want == "" {
				if len(btns) != 0 {
					t.Fatalf("权限不足时不应输出快照/抓取抽屉按钮，实际 %d 个", len(btns))
				}
			} else if len(btns) != 1 || peAttr(btns[0], "data-drawer-src") != tc.want {
				t.Fatalf("仅授予 %s 写权限时应只出现 %s，实际 %d 个按钮", tc.write, tc.want, len(btns))
			}
		}
	})
}
