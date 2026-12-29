package pipeline

import (
	"context"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/publish"
)

type scopedArticleRows struct{ t *testing.T }

func (r scopedArticleRows) ResolveCollection(ctx context.Context, source string, _ map[string]string) ([]map[string]any, error) {
	if core.BuildSiteID(ctx) != "target" || core.BuildProjectID(ctx) != "project" || core.BuildLang(ctx) != "zh-CN" || source != "content:article" {
		r.t.Fatalf("错误的站点来源 %q %q %q %q", core.BuildSiteID(ctx), core.BuildProjectID(ctx), core.BuildLang(ctx), source)
	}
	return []map[string]any{{"id": "a1", "title": "公开文章", "slug": "guess", "url": "/article-guides/real"}}, nil
}

func TestCompiledLinksRespectActiveSite(t *testing.T) {
	set, err := ComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	project := stubLivechatProjectReader{settings: []byte(`{"domain":"project.example"}`)}
	site := &projectcontract.SiteResp{ID: "target", ProjectID: "project", Name: "甲", PrimaryDomain: "target.example"}
	opts, err := SiteCompileOptions(SiteCompilePorts{Project: project, RoutePublished: func(path string) bool { return path == "/valid" }}, SiteCompileParams{
		Ctx: t.Context(), ProjectID: site.ProjectID, Site: site, Lang: "zh-CN", CurrentPath: "/valid/products/detail",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []string{
		`{"settings":{"layout":{"mode":"full"},"seo":{"title":"文章"}},"root":[{"id":"list","type":"core.articleList","props":{"collectionSource":"content:article"}},{"id":"crumb","type":"core.breadcrumb","props":{"jsonLd":true}}]}`,
		`{"settings":{"layout":{"mode":"full"},"seo":{"title":"文章"}},"root":[{"id":"list","type":"core.articleList","props":{"collectionSource":"content:article"}}]}`,
	} {
		page, err := builder.ParsePage([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		usage := publish.NewCompileUsage()
		cp, err := builder.Compile(page, append(opts, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish), builder.WithLanguage("zh-CN"), builder.WithUsageRecorder(usage), builder.WithCollectionResolver(scopedArticleRows{t}))...)
		if err != nil {
			t.Fatal(err)
		}
		if !usage.L10nEntities["article:a1"] || !strings.Contains(cp.HTML, `href="/article-guides/real"`) || strings.Contains(cp.HTML, "guess") {
			t.Fatalf("文章地址或依赖错误 %v %s", usage.L10nEntities, cp.HTML)
		}
		out := cp.HTML + cp.SEOHead
		if !strings.Contains(out, `"@type":"BreadcrumbList"`) || !strings.Contains(out, `"item":"https://target.example/valid"`) || strings.Contains(out, `"item":"https://target.example/valid/products"`) || strings.Contains(out, `href="https://target.example/valid/products"`) {
			t.Fatalf("页面或结构化数据使用了无效父层 %s", out)
		}
		if strings.Contains(doc, "breadcrumb") && strings.Count(cp.HTML, `aria-current="page"`) != 1 {
			t.Fatal("当前项的无障碍标记缺失")
		}
	}
}
