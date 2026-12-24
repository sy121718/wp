package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/publish"
)

func TestPublishedRuntimeAvoidsConfigurationWithoutConsumer(t *testing.T) {
	p := &CompiledPage{HTML: "<h1>正文</h1>", CSS: "h1{color:red}", UISources: realUISources(t), TrackConfig: buildTrackConfig("p1", "zh-CN")}
	doc, err := RenderDocumentWithRuntime(p, func(string) (string, error) { t.Fatal("无采集程序时不应单独发布配置"); return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(doc, "<script") || !strings.Contains(doc, p.CSS) || !strings.Contains(doc, p.HTML) {
		t.Fatal("纯展示页面应内联样式、正文且没有脚本")
	}
	p.TrackSource = "report();"
	script := ""
	doc, err = RenderDocumentWithRuntime(p, func(src string) (string, error) { script = src; return "/runtime.js", nil })
	if err != nil || script != p.TrackConfig+p.TrackSource || !strings.Contains(renderOrFatal(t, p), script) || !strings.Contains(doc, `defer src="/runtime.js"`) {
		t.Fatalf("有采集脚本时应保留配置与程序顺序: %v", err)
	}
}

func TestPublishedRuntimeRejectsMissingURL(t *testing.T) {
	p := &CompiledPage{TrackSource: "report();"}
	if doc, err := RenderDocumentWithRuntime(p, func(string) (string, error) { return "", nil }); err == nil || doc != "" {
		t.Fatal("发布未返回有效地址时不能产出文档")
	}
}

// 真实访客表单依赖。冷写只计入首次落盘，复用测量相同脚本在后续页面上的代价。
func BenchmarkPublishRuntime(b *testing.B) {
	p := &CompiledPage{HTML: `<form data-user-form data-write><button data-requires-js>登录</button></form>`, CSS: "form{display:grid}", UISources: realUISources(b), TrackConfig: buildTrackConfig("project", "zh-CN"), TrackSource: "report();"}
	script := ""
	_, err := RenderDocumentWithRuntime(p, func(src string) (string, error) { script = src; return publish.RuntimeScriptURL(src), nil })
	if err != nil || !strings.Contains(script, p.UISources["native-form.js"]) {
		b.Fatalf("未装配访客脚本: %v", err)
	}
	url := publish.RuntimeScriptURL(script)
	b.Run("document", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := RenderDocumentWithRuntime(p, func(string) (string, error) { return url, nil }); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, kind := range []string{"cold", "reuse"} {
		b.Run(kind, func(b *testing.B) {
			b.Setenv("GO_WP_ARTIFACT_ROOT", b.TempDir())
			if kind == "reuse" {
				if _, err := publish.EnsureRuntimeAsset(script); err != nil {
					b.Fatal(err)
				}
			}
			b.SetBytes(int64(len(script)))
			b.ReportAllocs()
			for b.Loop() {
				if got, err := publish.EnsureRuntimeAsset(script); err != nil || got != url {
					b.Fatalf("运行时资产异常: %q %v", got, err)
				}
				if kind == "cold" {
					b.StopTimer()
					if err := os.RemoveAll(filepath.Join(publish.SharedAssetRoot(), "_assets")); err != nil {
						b.Fatal(err)
					}
					b.StartTimer()
				}
			}
		})
	}
}
