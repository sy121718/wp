package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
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

func TestPublishedRuntimeGalleryOptions(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	set := crosscheckSet(t)
	for _, row := range []struct {
		mode, action       string
		carousel, lightbox int
	}{{"grid", "none", 0, 0}, {"carousel", "none", 1, 0}, {"grid", "lightbox", 0, 1}, {"carousel", "lightbox", 1, 1}} {
		t.Run(row.mode+row.action, func(t *testing.T) {
			props := `{"items":[{"url":"/storage/a.jpg","alt":"甲"},{"url":"/storage/b.jpg","alt":"乙"}],"mode":"` + row.mode + `","clickAction":"` + row.action + `"}`
			var previous string
			for i := 0; i < 3; i++ {
				nodes := []*core.Node{probeNode("first", "core.gallery", props)}
				if i != 0 {
					nodes = append(nodes, probeNode("second", "core.gallery", props), probeNode("title", "core.heading", `{"text":"标题"}`))
				}
				cp := crosscheckCompile(t, set, nodes, WithCompileMode(CompileModePublish))
				var script string
				doc, err := RenderDocumentWithRuntime(cp, func(src string) (string, error) { script = src; return publish.EnsureRuntimeAsset(src) })
				if err != nil {
					t.Fatal(err)
				}
				if strings.Count(script, "function initCarousels(") != row.carousel || strings.Count(script, "function initLightboxes(") != row.lightbox {
					t.Fatalf("图集增强选择错误: %d 字节", len(script))
				}
				if row.carousel+row.lightbox == 0 {
					if strings.Contains(doc, "<script") {
						t.Fatal("静态图集不应带脚本")
					}
				} else {
					if script == "" || strings.Count(doc, publish.RuntimeScriptURL(script)) != 1 {
						t.Fatal("增强脚本必须仅引用一次")
					}
					cp.EnhanceSource = ""
					if html, err := RenderDocumentWithRuntime(cp, publish.EnsureRuntimeAsset); err == nil || html != "" {
						t.Fatal("缺失增强入口仍可发布")
					}
				}
				if i == 2 && doc != previous {
					t.Fatal("相同输入发布字节变化")
				}
				previous = doc
			}
		})
	}
}

func TestPublishedRuntimeFeaturesAreIsolated(t *testing.T) {
	blocks := core.OwnedEnhanceBlocks()
	if len(blocks) == 0 {
		t.Fatal("缺少真实增强登记")
	}
	blocks[0].Fns[0], blocks[0].Feats[0] = "modified", "data-other"
	if current := core.OwnedEnhanceBlocks()[0]; current.Fns[0] == "modified" || current.Feats[0] == "data-other" {
		t.Fatal("外部快照可改写全局登记")
	}
	files, _ := usedUIFiles(htmlScan{attrs: htmlFeatures{"data-wb-sparkline": {}, "data-wb-gauge": {}}}, false)
	if strings.Count(strings.Join(files, " "), "micro_charts.js") != 1 {
		t.Fatalf("图表资源选择异常：%v", files)
	}
	files, _ = usedUIFiles(htmlScan{attrs: htmlFeatures{"data-wb-sparkline": {}}}, false)
	if !strings.Contains(strings.Join(files, " "), "micro_charts.js") {
		t.Fatal("单独的迷你折线图缺少增强")
	}
}

// 发布路径会再次裁剪并拼接运行时，不能只检查预览内联代码。
func TestPublishedMotionRuntimeSelection(t *testing.T) {
	var combined string
	const plain = `{"id":"title","type":"core.heading","props":{"text":"标题","advanced":{"interaction":{"entrance":"zoom-in","animationTracks":[{"name":"move","preset":"rotate"}]}}}}`
	const wave = `{"id":"wave","type":"core.interactivepad","props":{"variant":"waveglass"}}`
	const pointer = `{"id":"card","type":"core.heading","props":{"text":"卡片","advanced":{"interaction":{"pointerEffect":"tilt"}}}}`
	opts := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePublish), WithUISources(realUISources(t)), WithEnhanceSource(crosscheckEnhanceSource(t)), WithContext(t.Context())}
	for _, tc := range []struct {
		root          string
		wave, pointer bool
	}{
		{plain, false, false}, {wave, true, false}, {pointer, false, true}, {wave + "," + pointer, true, true},
		{wave + "," + strings.Replace(wave, `"wave"`, `"wave2"`, 1) + "," + pointer + "," + strings.Replace(pointer, `"card"`, `"card2"`, 1), true, true},
	} {
		cp, err := Compile(frontendPage(t, "["+tc.root+"]"), opts...)
		if err != nil {
			t.Fatal(err)
		}
		var script string
		doc, err := RenderDocumentWithRuntime(cp, func(src string) (string, error) {
			if script != "" {
				t.Fatal("同页输出多个运行时")
			}
			script = src
			return publish.RuntimeScriptURL(src), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if (script != "") != (tc.wave || tc.pointer) || script != "" && strings.Count(doc, publish.RuntimeScriptURL(script)) != 1 {
			t.Fatalf("发布运行时未按需装配 %s", tc.root)
		}
		if strings.Contains(script, "skyWaveglassBound") != tc.wave || strings.Contains(script, "skyPointerBound") != tc.pointer || strings.Contains(script, "initInteractivePad(") {
			t.Fatalf("增强脚本与节点不对应 %s", tc.root)
		}
		if tc.wave && tc.pointer {
			if combined != "" && script != combined {
				t.Fatal("重复节点不应改变发布脚本及其缓存地址")
			}
			combined = script
		}
	}
}
