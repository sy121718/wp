package pagehttp

import (
	"context"
	"errors"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	"go_wp/pkg/pagination"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	projectcontract "go_wp/internal/module/project/contract"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type filterProjectList struct {
	projectcontract.ProjectService
	list []projectcontract.ProjectResp

	enabled []string

	themeFor *string
}

func (f filterProjectList) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return f.list, nil
}

func (f filterProjectList) EnabledLangs(context.Context, string) ([]string, error) {
	return f.enabled, nil
}

type filterPageList struct {
	pagecontract.PageService
	got  *pagedto.ListReq
	rows []pagedto.PageResp

	staleRes *pagedto.StalePageListResp
	staleErr error

	staleGot *pagedto.StalePageListReq
}

func (f *filterPageList) ListPaged(ctx context.Context, req *pagedto.ListReq) (*pagination.Result[pagedto.PageResp], error) {
	rows, err := f.List(ctx, req)
	res := pagination.NewResult(rows, int64(len(rows)), req.Page, req.Limit)
	return &res, err
}
func (f *filterPageList) List(_ context.Context, req *pagedto.ListReq) ([]pagedto.PageResp, error) {
	f.got = req
	return f.rows, nil
}

func (f *filterPageList) ListStalePages(_ context.Context, req *pagedto.StalePageListReq) (*pagedto.StalePageListResp, error) {
	f.staleGot = req
	if f.staleErr != nil {
		return nil, f.staleErr
	}
	if f.staleRes != nil {
		return f.staleRes, nil
	}
	return &pagedto.StalePageListResp{Pages: []pagedto.StalePageResp{}, Limit: staleOverviewTestLimit}, nil
}

const staleOverviewTestLimit = 8

func twoProjects() []projectcontract.ProjectResp {
	return []projectcontract.ProjectResp{
		{ID: "p1", Name: "官网"},
		{ID: "p2", Name: "活动站"},
	}
}

func renderPagesList(t *testing.T, h *pagesAdminHandle, query string) *httptest.ResponseRecorder {
	t.Helper()
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(newPageErrTestRender(t))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/test/pages", h.PagesList).Page("admin/page/pages.html")
	if err := router.Group("/test/pages").BindViews(); err != nil {
		t.Fatal(err)
	}

	target := "/test/pages"
	if query != "" {
		target += "?" + query
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("渲染 /admin/pages?%s 失败：%d，body=%s", query, rec.Code, rec.Body.String())
	}
	return rec
}

func newFilterPagesHandle(t *testing.T, projects []projectcontract.ProjectResp) (*pagesAdminHandle, *filterPageList, *string) {
	t.Helper()
	themeFor := new(string)
	pages := &filterPageList{}
	h := &pagesAdminHandle{
		projects: filterProjectList{list: projects, themeFor: themeFor},
		pages:    pages,
	}
	return h, pages, themeFor
}

func TestPagesListFilterPassesProjectToService(t *testing.T) {
	t.Run("空站不调用需要工程的页面查询", func(t *testing.T) {
		h, pages, _ := newFilterPagesHandle(t, nil)
		rec := renderPagesList(t, h, "")
		if pages.got != nil || strings.Contains(rec.Body.String(), "上一次操作未完成") {
			t.Fatal("首次进入不能把没有工程误报成先前操作失败")
		}
	})

	t.Run("指定第二个工程→service 收到它", func(t *testing.T) {
		h, pages, _ := newFilterPagesHandle(t, twoProjects())
		renderPagesList(t, h, "project=p2")

		if pages.got == nil {
			t.Fatal("handler 没有调用 service.List：筛选条件没有进查询")
		}
		if pages.got.ProjectID != "p2" {
			t.Fatalf("ListReq.ProjectID = %q，期望 p2（筛选栏选了第二个工程，查询却还停在别的工程）", pages.got.ProjectID)
		}
	})

	t.Run("未指定→仍是第一个工程（默认语义不变）", func(t *testing.T) {
		h, pages, _ := newFilterPagesHandle(t, twoProjects())
		renderPagesList(t, h, "")

		if pages.got == nil || pages.got.ProjectID != "p1" {
			t.Fatalf("未指定时 ListReq.ProjectID = %+v，期望第一个工程 p1（改筛选不能改默认语义）", pages.got)
		}
	})

	t.Run("指定一个不存在的工程→回退到第一个（陈旧 URL 不是错误页）", func(t *testing.T) {
		h, pages, _ := newFilterPagesHandle(t, twoProjects())
		rec := renderPagesList(t, h, "project=gone")

		if pages.got == nil || pages.got.ProjectID != "p1" {
			t.Fatalf("不存在的工程应回退到 p1，实际 %+v", pages.got)
		}

		if strings.Contains(rec.Body.String(), "这个站点工程还没有页面") {
			t.Error("伪造 / 陈旧的工程 id 被当成一次真筛选：空态会说「这个工程还没有页面」，而用户并没有筛过")
		}
	})
}

func TestPagesListFilterEchoesSelection(t *testing.T) {
	h, _, _ := newFilterPagesHandle(t, twoProjects())

	t.Run("指定 p2", func(t *testing.T) {
		body := renderPagesList(t, h, "project=p2").Body.String()
		if !strings.Contains(body, `class="filter-bar"`) {
			t.Fatal("页面里没有 .filter-bar：筛选栏整个缺失（02-L P1-12 的原缺陷）")
		}
		if !strings.Contains(body, `name="project"`) {
			t.Fatal("筛选栏里没有 name=\"project\" 的控件：提交出去的 query 与 handler 读的键对不上")
		}
		if !strings.Contains(body, `<option value="p2" selected>活动站</option>`) {
			t.Fatalf("选中的工程没有回显（期望 p2 带 selected），body 片段=%s", optionSnippet(body))
		}
	})

	t.Run("未指定→第一个工程回显", func(t *testing.T) {
		body := renderPagesList(t, h, "").Body.String()
		if !strings.Contains(body, `<option value="p1" selected>官网</option>`) {
			t.Fatalf("未指定工程时应回显默认聚焦的那个，body 片段=%s", optionSnippet(body))
		}
	})
}

func optionSnippet(body string) string {
	idx := strings.Index(body, `name="project"`)
	if idx < 0 {
		return "（没有 name=\"project\" 的控件）"
	}
	end := idx + 400
	if end > len(body) {
		end = len(body)
	}
	return body[idx:end]
}

func TestPagesListEmptyStateDistinguishesFiltered(t *testing.T) {
	t.Run("指定了工程且没有页面→该工程档（含下一步动作）", func(t *testing.T) {
		h, _, _ := newFilterPagesHandle(t, twoProjects())
		body := renderPagesList(t, h, "project=p2").Body.String()

		if !strings.Contains(body, "这个站点工程还没有页面") {
			t.Error("指定工程后没有页面，应给「这个站点工程还没有页面」这一档")
		}
		if !strings.Contains(body, "重置") {
			t.Error("该档必须给出清掉工程筛选的下一步动作")
		}

		if !strings.Contains(body, "<thead") || !strings.Contains(body, `colspan="5"`) {
			t.Error("只读筛选空态把表头一起吃掉了或 colspan 未同步为 5")
		}
		if strings.Contains(body, "还没有页面，先用上方表单创建一个") {
			t.Error("同一屏出现了两档空态文案：区分失效（用户不知道该按哪句做）")
		}
	})

	t.Run("没指定工程且没有页面→全站档（文案不变）", func(t *testing.T) {
		h, _, _ := newFilterPagesHandle(t, twoProjects())
		body := renderPagesList(t, h, "").Body.String()

		if !strings.Contains(body, "还没有页面") {
			t.Error("未筛选时的空态文案丢了")
		}
		if strings.Contains(body, "这个站点工程还没有页面") {
			t.Error("没筛过的空态显示了「这个工程还没有页面」：用户会去换一个本来就没有问题的工程")
		}
	})
}

func TestPagesListHidesFilterBarWithSingleProject(t *testing.T) {
	h, _, _ := newFilterPagesHandle(t, []projectcontract.ProjectResp{{ID: "p1", Name: "官网"}})
	body := renderPagesList(t, h, "").Body.String()

	if strings.Contains(body, `id="project-filter"`) {
		t.Error("只有一个工程时不应渲染工程下拉（恒选项下拉是噪声）")
	}
	if !strings.Contains(body, `name="keyword"`) || !strings.Contains(body, `name="status"`) {
		t.Error("单工程时仍应提供关键词与状态筛选")
	}
	if !strings.Contains(body, "还没有页面") {
		t.Error("单工程时列表照常渲染（收口不能过头）")
	}
}

func newLangFilterPagesHandle(t *testing.T, langs []string) (*pagesAdminHandle, *filterPageList) {
	t.Helper()
	themeFor := new(string)
	pages := &filterPageList{}
	h := &pagesAdminHandle{
		projects: filterProjectList{list: oneProject(), themeFor: themeFor, enabled: langs},
		pages:    pages,
	}
	return h, pages
}

func oneProject() []projectcontract.ProjectResp {
	return []projectcontract.ProjectResp{{ID: "p1", Name: "官网"}}
}

func TestPagesListLangFilter(t *testing.T) {
	twoLangs := []string{"zh-CN", "en-US"}

	t.Run("条件进 service", func(t *testing.T) {
		h, pages := newLangFilterPagesHandle(t, twoLangs)
		renderPagesList(t, h, "lang=en-US&state=draft")

		if pages.got == nil {
			t.Fatal("handler 没有调用 service.List")
		}
		if pages.got.Lang != "en-US" || pages.got.LangState != "draft" {
			t.Fatalf("ListReq = {Lang:%q, LangState:%q}，期望 {en-US, draft}", pages.got.Lang, pages.got.LangState)
		}
	})

	t.Run("未指定状态时查询已发布", func(t *testing.T) {
		h, pages := newLangFilterPagesHandle(t, twoLangs)
		renderPagesList(t, h, "lang=en-US")
		if pages.got == nil || pages.got.Lang != "en-US" || pages.got.LangState != "published" {
			t.Fatalf("ListReq = %+v，期望 Lang=en-US 且 LangState 为 published", pages.got)
		}
	})

	t.Run("回显：语言与状态都停在已选项", func(t *testing.T) {
		h, _ := newLangFilterPagesHandle(t, twoLangs)
		body := renderPagesList(t, h, "lang=en-US&state=excluded").Body.String()
		if !strings.Contains(body, `<option value="en-US" selected>`) {
			t.Fatal("语言下拉没有回显 en-US：用户改了筛选，下拉却显示别的语言")
		}
		if !strings.Contains(body, `<option value="excluded" selected>`) {
			t.Fatal("状态下拉没有回显 excluded")
		}
	})

	t.Run("未知状态回退成已发布（手改 URL 等于没筛）", func(t *testing.T) {
		h, pages := newLangFilterPagesHandle(t, twoLangs)
		body := renderPagesList(t, h, "lang=en-US&state=%E4%B9%B1%E5%86%99").Body.String()
		if !strings.Contains(body, `<option value="published" selected>`) {
			t.Error("未知状态没有回显到「已发布」：下拉会显示成没有任何一项被选中")
		}
		if pages.got == nil || pages.got.LangState != "published" {

			t.Fatalf("未知状态应回退到已发布 %+v", pages.got)
		}
	})

	t.Run("不存在于启用清单的语言等于没筛", func(t *testing.T) {
		h, pages := newLangFilterPagesHandle(t, twoLangs)
		body := renderPagesList(t, h, "lang=ja-JP").Body.String()
		if pages.got == nil || pages.got.Lang != "" {
			t.Fatalf("不应按未启用语言筛选 %+v", pages.got)
		}
		if strings.Contains(body, "这个语言下没有符合状态的页面") {
			t.Error("未启用的语言被当成一次真筛选：空态会说是「这个语言下没有页面」，而用户筛的语言站点根本没启用")
		}
	})

	t.Run("站点只有一种语言→整条语言筛选不渲染", func(t *testing.T) {
		h, _ := newLangFilterPagesHandle(t, []string{"zh-CN"})
		body := renderPagesList(t, h, "").Body.String()
		if strings.Contains(body, `id="lang-filter"`) {
			t.Error("单语言站点仍渲染语言下拉：恒为单值的下拉是噪声，不是能力")
		}
	})
}

func TestPagesListLangRowBadge(t *testing.T) {
	h, pages := newLangFilterPagesHandle(t, []string{"zh-CN", "en-US"})
	pages.rows = []pagedto.PageResp{{
		ID: "pg1", ProjectID: "p1", Kind: "page", DraftPath: "/about",
		DraftVersion: 2, LangStatus: pageenums.LangStatusPublished,
	}}
	body := renderPagesList(t, h, "lang=en-US&state=published").Body.String()
	if !strings.Contains(body, "en-US · 已发布") {
		t.Fatalf("行上没有语言维度徽标（en-US · 已发布），列表页没把 LangScope 渲染到状态列：%s", body)
	}
}

func TestPagesListLangEmptyState(t *testing.T) {
	h, _ := newLangFilterPagesHandle(t, []string{"zh-CN", "en-US"})
	body := renderPagesList(t, h, "lang=en-US&state=published").Body.String()
	if strings.Contains(body, "还没有页面，先用上方表单创建一个") {
		t.Error("筛了语言却给出「还没有页面」：用户会去建重复的页面，而真相是这个语言没排上产出")
	}
}

// 预览读取获授权的页面草稿，不依赖访客域名。打开页面只指向当前语言真实的线上产物。
func TestPagesListActionsOneOpenEntry(t *testing.T) {
	published := pageRowForOpen(true)
	changed := published
	changed.Stale = true
	changed.DraftVersion++
	noPath := published
	noPath.ActivePath = nil
	localized := published
	localized.Publications = []pagedto.PagePublicationResp{
		{Lang: "zh-CN", ActivePath: "/zh/about"},
		{Lang: "en-US", ActivePath: "/en/about-us"},
	}
	const preview = "/workbench/preview?id=pg1"
	for _, tc := range []struct {
		name              string
		row               pagedto.PageResp
		query             string
		canPreview        bool
		draftURL, liveURL string
	}{
		{"已发布未修改仍可独立预览", published, "", true, preview, "/zh/about"},
		{"已修改草稿与线上版本分别查看", changed, "", true, preview, "/zh/about"},
		{"未发布只能看草稿", pageRowForOpen(false), "", true, preview, ""},
		{"缺少真实激活路径不猜URL", noPath, "", true, preview, ""},
		{"选定语言的预览和正式地址", localized, "lang=en-US", true, preview + "&amp;lang=en-US", "/en/about-us"},
		{"所选语种没发布不回退主语言", localized, "lang=fr-FR&state=draft", true, preview + "&amp;lang=fr-FR", ""},
		{"无预览权限只能打开正式地址", localized, "lang=en-US", false, "", "/en/about-us"},
		{"未发布且无预览权限", pageRowForOpen(false), "", false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
				if path == "/api/page/draft/save" {
					return tc.canPreview && method == http.MethodPost
				}
				return path == "/admin/pages/form-inbox" && method == http.MethodGet
			}})
			t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
			h, pages := newLangFilterPagesHandle(t, []string{"zh-CN", "en-US", "fr-FR"})
			pages.rows = []pagedto.PageResp{tc.row}
			body := renderPagesList(t, h, tc.query).Body.String()
			_, rows, ok := strings.Cut(body, "<tbody>")
			rows, _, closed := strings.Cut(rows, "</tbody>")
			if !ok || !closed {
				t.Fatal("页面列表未渲染表体")
			}
			checkLink := func(label, want string) {
				t.Helper()
				var count int
				for _, item := range strings.Split(rows, "<a ")[1:] {
					tag, rest, _ := strings.Cut(item, ">")
					text, _, _ := strings.Cut(rest, "</a>")
					if text != label {
						continue
					}
					count++
					if want == "" || !strings.Contains(tag, `href="`+want+`"`) || !strings.Contains(tag, `target="_blank"`) || !strings.Contains(tag, `rel="noopener"`) {
						t.Errorf("%s 地址或打开方式错误，期望 %q，实际 %s", label, want, tag)
					}
				}
				if count > 1 || (count == 1) != (want != "") {
					t.Errorf("%s 出现 %d 次，期望地址 %q", label, count, want)
				}
			}
			checkLink("预览", tc.draftURL)
			checkLink("打开页面", tc.liveURL)
			if strings.Count(rows, `href="/workbench/preview?`) != strings.Count(rows, ">预览</a>") || strings.Contains(rows, `href="/site/about/"`) || strings.Contains(rows, `href="/about"`) {
				t.Errorf("存在重复预览、误用草稿路径或猜测线上地址：%s", rows)
			}
			for _, live := range []string{"/zh/about", "/en/about-us"} {
				count := strings.Count(rows, `href="`+live+`"`)
				if count > 1 || (count == 1) != (live == tc.liveURL) {
					t.Errorf("线上地址 %q 计数错误，期望仅有 %q：%s", live, tc.liveURL, rows)
				}
			}
		})
	}
}

func pageRowForOpen(active bool) pagedto.PageResp {
	row := pagedto.PageResp{ID: "pg1", ProjectID: "p1", Kind: "page", DraftPath: "/about", DraftVersion: 1}
	if active {
		artifact := "a1"
		row.ActiveArtifactID = &artifact
		activePath := "/zh/about"
		row.ActivePath = &activePath
	}
	return row
}

type filterPageSites struct{ projectcontract.SiteReader }

func (filterPageSites) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	return []projectcontract.SiteResp{{ID: "site-2", Name: "活动站", IsDefault: true}}, nil
}

type scopedBlueprints struct {
	blueprintcontract.BlueprintService
	err error
}

func (b *scopedBlueprints) ListVisibleForProject(_ context.Context, project, _ string) ([]*blueprintdto.BlueprintResp, error) {
	if b.err != nil {
		return nil, b.err
	}
	return []*blueprintdto.BlueprintResp{{ID: "bp-" + project, Name: "工程蓝图"}}, nil
}

func TestPageNewUsesRouteViewAndSelectedProject(t *testing.T) {
	h, _, _ := newFilterPagesHandle(t, twoProjects())
	h.sites = filterPageSites{}
	reader := &scopedBlueprints{}
	h.blueprints = reader
	router := web.New(nil)
	router.SetRenderer(newPageErrTestRender(t))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/pages/new", h.PageNew).Page().Name("admin.page.new")
	router.GET("/admin/pages/new-drawer", h.PageNew).Fragment().Name("admin.page.newDrawer")
	if err := router.Group("/admin/pages").BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, form string
		full       bool
	}{
		{"/admin/pages/new", "page-new-form", true},
		{"/admin/pages/new-drawer", "page-new-drawer-form", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path+"?project=p2", nil))
			body := rec.Body.String()
			if rec.Code != http.StatusOK || strings.Contains(body, "<html") != tc.full ||
				!strings.Contains(body, `id="`+tc.form+`"`) || !strings.Contains(body, `name="projectId" value="p2"`) || strings.Contains(body, `<select name="projectId"`) ||
				!strings.Contains(body, `value="bp-p2"`) || !strings.Contains(body, `name="siteId" value="site-2"`) {
				t.Fatalf("新建页面表单或工程选择错误，状态 %d，正文 %s", rec.Code, body)
			}
		})
	}

	reader.err = errors.New("internal blueprint read failure")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/pages/new-drawer?project=p2", nil))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), reader.err.Error()) {
		t.Fatalf("蓝图读取失败未正确响应 %d", rec.Code)
	}
}

func TestPagesLanguageScopeMatchesFilter(t *testing.T) {
	for _, tc := range []struct{ q, lang string }{{"lang=en-us", "en-US"}, {"lang=ja-JP", ""}} {
		h, pages := newLangFilterPagesHandle(t, []string{"zh-CN", "en-US"})
		renderPagesList(t, h, tc.q)
		if pages.got == nil || pages.got.Lang != tc.lang {
			t.Errorf("%s 查询与回显语言不一致 %+v", tc.q, pages.got)
		}
	}
}
