package pipeline

import (
	"context"
	"errors"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
)

func TestCompileSiteMetadataStaysOnTargetHost(t *testing.T) {
	t.Setenv("WP_SITE_BASE_URL", "https://global.example")
	set, err := ComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	project := stubLivechatProjectReader{settings: []byte(`{"domain":"project.example","siteName":"工程名"}`)}
	for _, tc := range []struct {
		site       projectcontract.SiteResp
		host, name string
	}{
		{projectcontract.SiteResp{ID: "a", ProjectID: "proj-1", Name: "站点甲", PrimaryDomain: "a.example", Settings: []byte(`{"domain":"old.example","siteName":"甲商城"}`)}, "a.example", "甲商城"},
		{projectcontract.SiteResp{ID: "b", ProjectID: "proj-1", Name: "站点乙", Settings: []byte(`{"domain":"b.example"}`)}, "b.example", "站点乙"},
		{projectcontract.SiteResp{}, "project.example", "工程名"},
	} {
		t.Run(tc.host, func(t *testing.T) {
			reader := &siteMetadataReader{site: &tc.site}
			site, err := ResolveCompileSite(t.Context(), reader, "proj-1", tc.site.ID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.site.ID != "" && (reader.calls != 1 || reader.projectID != "proj-1" || reader.siteID != tc.site.ID) {
				t.Fatal("未按工程和目标站点读取一次快照")
			}
			if tc.site.ID == "" && reader.calls != 0 {
				t.Fatal("未选择站点的预览不应查询其他站点")
			}
			opts, err := SiteCompileOptions(SiteCompilePorts{Project: project}, SiteCompileParams{
				Ctx: t.Context(), ProjectID: "proj-1", Site: site, Lang: "zh-CN", CurrentPath: "/about", LogicalPath: "/about", TargetLangs: []string{"zh-CN", "en-US"},
			})
			if err != nil {
				t.Fatal(err)
			}
			page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"},"seo":{"title":"介绍","ogImage":"/logo.png"}},"root":[{"id":"h","type":"core.heading","props":{"text":"介绍"}}]}`))
			if err != nil {
				t.Fatal(err)
			}
			cp, err := builder.Compile(page, append(opts, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish), builder.WithLanguage("zh-CN"))...)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := builder.RenderDocument(cp)
			if err != nil {
				t.Fatal(err)
			}
			base := "https://" + tc.host
			for _, want := range []string{
				`rel="canonical" href="` + base + `/about"`,
				`property="og:url" content="` + base + `/about"`,
				`property="og:image" content="` + base + `/logo.png"`,
				`property="og:site_name" content="` + tc.name + `"`,
				`"url":"` + base + `/about"`,
				`hreflang="en-US" href="` + base + `/en/about"`,
				`hreflang="x-default" href="` + base + `/about"`,
			} {
				if !strings.Contains(doc, want) {
					t.Fatalf("缺少 %s，实际为 %s", want, cp.SEOHead)
				}
			}
		})
	}
}

type siteMetadataReader struct {
	projectcontract.SiteReader
	site              *projectcontract.SiteResp
	err               error
	projectID, siteID string
	calls             int
}

func (r *siteMetadataReader) GetSite(_ context.Context, projectID, siteID string) (*projectcontract.SiteResp, error) {
	r.projectID, r.siteID = projectID, siteID
	r.calls++
	return r.site, r.err
}

func TestResolveCompileSiteFailsClosed(t *testing.T) {
	readErr := errors.New("读取失败")
	for _, tc := range []struct {
		name   string
		reader projectcontract.SiteReader
	}{
		{"无站点服务", nil},
		{"站点查询失败", &siteMetadataReader{err: readErr}},
		{"无此站点", &siteMetadataReader{}},
		{"跨工程", &siteMetadataReader{site: &projectcontract.SiteResp{ProjectID: "other", ID: "a"}}},
		{"同工程跨站点", &siteMetadataReader{site: &projectcontract.SiteResp{ProjectID: "proj-1", ID: "b"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site, err := ResolveCompileSite(t.Context(), tc.reader, "proj-1", "a")
			if err == nil || site != nil {
				t.Fatal("站点读取失败或归属错误时不得回退到工程或其他站点")
			}
			if r, ok := tc.reader.(*siteMetadataReader); ok && r.err != nil && !errors.Is(err, r.err) {
				t.Fatal("未保留站点查询错误")
			}
		})
	}
}
