package pipeline

import (
	"reflect"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/publish"
)

// 同域名、同路径、同工程也不能让另一个站点命中前一站点的节点产物。
func TestSiteCompileStaticNodeCache(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	set, err := ComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	project := stubLivechatProjectReader{settings: []byte(`{"domain":"project.example","siteName":"测试工程"}`)}
	compile := func(siteID, text string, mode builder.CompileMode, withoutCache bool) (string, *publish.CompileUsage) {
		t.Helper()
		site := &projectcontract.SiteResp{ID: siteID, ProjectID: "cache-project", Name: "测试站点", PrimaryDomain: "example.test"}
		opts, err := SiteCompileOptions(SiteCompilePorts{Project: project}, SiteCompileParams{
			Ctx: t.Context(), Site: site, ProjectID: site.ProjectID, Lang: "zh-CN", CurrentPath: "/test", LogicalPath: "/test", TargetLangs: []string{"zh-CN"},
		})
		if err != nil {
			t.Fatal(err)
		}
		page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"},"seo":{"title":"编译测试"}},"root":[
		{"id":"c1","type":"core.container","props":{"layout":{"engine":"flex"}},"children":[{"id":"t1","type":"core.text","props":{"text":"` + text + `"}}]},
		{"id":"h1","type":"core.heading","props":{"text":"固定根","tag":"h2"}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		usage := publish.NewCompileUsage()
		opts = append(opts, LocaleCompileOptions("zh-CN")...)
		opts = append(opts, ClientAssetOptions()...)
		opts = append(opts, builder.WithComponentSet(set), builder.WithContext(t.Context()), builder.WithCompileMode(mode), builder.WithUsageRecorder(usage))
		if withoutCache {
			opts = append(opts, builder.WithNodeCache(nil))
		}
		compiled, err := builder.Compile(page, opts...)
		if err != nil {
			t.Fatal(err)
		}
		body, err := RenderCompiledDocument(compiled, mode)
		if err != nil {
			t.Fatal(err)
		}
		return body, usage
	}
	counters := siteNodeCache.(builder.NodeCacheCounters)
	id := t.TempDir()
	stores, hits := counters.Stores(), counters.Hits()
	compile(id, "草稿", builder.CompileModePreview, false)
	if counters.Stores() != stores || counters.Hits() != hits {
		t.Fatal("预览参与了发布缓存")
	}
	for _, tc := range []struct {
		site, text string
		hits       int64
	}{
		{id, "初稿", 0}, {id, "改稿", 1}, {id, "改稿", 2}, {id + "b", "改稿", 0},
	} {
		before := counters.Hits()
		got, usage := compile(tc.site, tc.text, builder.CompileModePublish, false)
		want, baseline := compile(tc.site, tc.text, builder.CompileModePublish, true)
		if got != want || !strings.Contains(got, tc.text) || !reflect.DeepEqual(usage, baseline) {
			t.Fatalf("命中产物或依赖与无缓存编译不符 %+v", tc)
		}
		if n := counters.Hits() - before; n != tc.hits {
			t.Fatalf("命中根数量 %d，应为 %d", n, tc.hits)
		}
	}
}
