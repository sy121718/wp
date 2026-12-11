package contenthttp

import (
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
)

func TestArticleCategoryTemplatesRender(t *testing.T) {
	listData := &contentdto.ArticleCategoryListPageResp{
		ProjectID:        "proj-1",
		PublishAvailable: true,
		ClearFilterURL:   "/admin/article-categories?projectId=proj-1",
		Rows: []contentdto.ArticleCategoryRowResp{
			{
				ID:               "cat-1",
				ProjectID:        "proj-1",
				Title:            "行业资讯",
				Slug:             "new",
				ArchivePath:      "/blog/new",
				ArticleCount:     3,
				Published:        true,
				PublicURL:        "/blog/new",
				HasCustomLanding: false,
			},
		},
		Total: 1,
		Empty: false,
	}
	body := renderAdminTemplate(t, ArticleCategoriesPageTemplate, articleLayoutData(listData))
	if strings.Contains(body, "%!") {
		t.Errorf("文章分类列表页存在格式化占位符乱码: %s", body)
	}
	for _, want := range []string{
		"行业资讯", "/blog/new", "默认归档筛选",
		"/admin/article-categories/detail?projectId=proj-1&amp;id=cat-1",
		"/admin/article-categories/delete",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("文章分类列表页缺少 %q", want)
		}
	}
	if strings.Contains(body, `class="card-title"`) {
		t.Error("文章分类单列表页不应重复输出 .card-title")
	}
	for _, unwanted := range []string{"/admin/article-categories/visual", "/admin/article-categories/publish"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("文章分类列表页不应再包含 %q", unwanted)
		}
	}

	drawer := renderAdminTemplate(t, ArticleCategoryDrawerTemplate, map[string]any{
		"IsNew": true,
		"Form":  contentdto.ArticleCategoryDrawerForm{ProjectID: "proj-1"},
	})
	for _, want := range []string{
		`hx-post="/admin/article-categories/create"`,
		`name="title"`, `name="slug"`, `name="sortOrder"`, `name="featuredImage"`,
	} {
		if !strings.Contains(drawer, want) {
			t.Errorf("文章分类新建抽屉缺少 %q", want)
		}
	}

	inlineDrawer := renderAdminTemplate(t, ArticleCategoryDrawerTemplate, map[string]any{
		"IsNew":        true,
		"InlineSelect": true,
		"Form":         contentdto.ArticleCategoryDrawerForm{ProjectID: "proj-1"},
	})
	for _, want := range []string{
		`hx-target="#article-category-select-wrap"`,
		`name="mode" value="inline"`,
	} {
		if !strings.Contains(inlineDrawer, want) {
			t.Errorf("文章分类就地新建抽屉缺少 %q", want)
		}
	}
	if strings.Contains(inlineDrawer, "data-write-reload") {
		t.Errorf("就地新建抽屉不应携带 data-write-reload")
	}

	selectFrag := renderAdminTemplate(t, ArticleCategorySelectTemplate, map[string]any{
		"SelectedID":  "cat-2",
		"SelectedIDs": []string{"cat-1", "cat-2"},
		"CategoryOptions": []contentdto.ArticleCategoryOptionResp{
			{ID: "cat-1", Title: "新闻", Slug: "news"},
			{ID: "cat-2", Title: "教程", Slug: "guides"},
			{ID: "cat-3", Title: "公告", Slug: "notice"},
		},
	})
	for _, want := range []string{
		`data-ui-multiselect`,
		`name="categoryIds" value="cat-1" checked`,
		`name="categoryIds" value="cat-2" checked`,
		`教程 (/blog/guides)`,
	} {
		if !strings.Contains(selectFrag, want) {
			t.Errorf("分类多选下拉局部片段缺少 %q: %s", want, selectFrag)
		}
	}
	if strings.Contains(selectFrag, `name="categoryIds" value="cat-3" checked`) {
		t.Errorf("未选中的 cat-3 不应输出 checked: %s", selectFrag)
	}
}

func TestArticleMultiCategoryResolve(t *testing.T) {
	ids, primaryID, primaryName, primarySlug := resolveArticleCategorySelection(map[string]any{
		"categoryIds":  []any{"cat-1", "cat-2"},
		"categoryId":   "cat-1",
		"category":     "新闻",
		"categorySlug": "news",
	}, nil)
	if len(ids) != 2 || ids[0] != "cat-1" || ids[1] != "cat-2" || primaryID != "cat-1" || primaryName != "新闻" || primarySlug != "news" {
		t.Fatalf("多分类解析异常: ids=%v id=%q name=%q slug=%q", ids, primaryID, primaryName, primarySlug)
	}
}

func TestArticlePreviewURLByCategorySlug(t *testing.T) {
	if got := articlePreviewURLOf("new", "post-1"); got != "/blog/new/post-1" {
		t.Fatalf("got %q, want /blog/new/post-1", got)
	}
	if got := articlePreviewURLOf("", "post-1"); got != "/blog/post-1" {
		t.Fatalf("got %q, want /blog/post-1", got)
	}
}

func TestArticleCategoryOnePageListWithDrawers(t *testing.T) {
	listPage := renderAdminTemplate(t, ArticleCategoriesPageTemplate, articleLayoutData(&contentdto.ArticleCategoryListPageResp{
		ProjectID:      "proj-1",
		ClearFilterURL: "/admin/article-categories?projectId=proj-1",
		Rows: []contentdto.ArticleCategoryRowResp{
			{
				ID:          "cat-1",
				ProjectID:   "proj-1",
				Title:       "行业资讯",
				Slug:        "news",
				ArchivePath: "/blog/category/news",
				PreviewURL:  "/admin/article-categories/preview?projectId=proj-1&id=cat-1",
				EditPageURL: "/admin/article-categories/detail?projectId=proj-1&id=cat-1",
			},
			{
				ID:          "cat-2",
				ProjectID:   "proj-1",
				Title:       "厂商动态",
				Slug:        "vendors",
				ArchivePath: "/blog/category/vendors",
				ParentID:    "cat-1",
				ParentTitle: "行业资讯",
				Depth:       1,
			},
		},
		Total: 2,
	}))
	for _, want := range []string{
		"data-drawer-open",
		`hx-get="/admin/article-categories/new?projectId=proj-1"`,
		`hx-post="/admin/article-categories/bulk-delete"`,
		`data-check-all`,
		"批量删除",
		"上级分类",
		"行业资讯",
		"/blog/category/news",
		"/admin/article-categories/detail?projectId=proj-1&amp;id=cat-1",
	} {
		if !strings.Contains(listPage, want) {
			t.Errorf("文章分类一页式列表缺少 %q", want)
		}
	}
	for _, unwanted := range []string{"taxonomy-split", "预览前台", "可视化设计", "发布归档"} {
		if strings.Contains(listPage, unwanted) {
			t.Errorf("文章分类列表页不应再包含 %q", unwanted)
		}
	}

	fullEdit := renderAdminTemplate(t, ArticleCategoryEditPageTemplate, articleLayoutData(&contentdto.ArticleCategoryEditPageResp{
		ProjectID:  "proj-1",
		CancelHref: "/admin/article-categories?projectId=proj-1",
		Form: contentdto.ArticleCategoryDrawerForm{
			ProjectID: "proj-1",
			ID:        "cat-1",
			Title:     "行业资讯",
			Slug:      "news",
		},
		Landing: contentdto.ArticleCategoryLandingView{
			Available:   true,
			EntityID:    "cat-1",
			Kind:        "article_category",
			ArchivePath: "/blog/news",
			PreviewURL:  "/admin/article-categories/preview?projectId=proj-1&id=cat-1",
			Templates: []contentdto.ArticleCategoryTemplateOption{
				{ID: "tpl-1", Name: "资讯画报模板"},
			},
		},
	}))
	for _, want := range []string{
		"预览前台",
		"/admin/article-categories/update",
		"/admin/article-categories/apply-template",
		"/admin/article-categories/visual",
		"/admin/article-categories/publish",
		"资讯画报模板",
	} {
		if !strings.Contains(fullEdit, want) {
			t.Errorf("文章分类完整编辑页缺少 %q", want)
		}
	}
}
