package builder

import (
	"io"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
)

func TestCarouselPriorityAcrossSubtrees(t *testing.T) {
	const image = `{"id":"photo","type":"core.image","props":{"src":"https://example.test/photo.jpg","alt":"首图"}}`
	const explicit = `{"id":"photo","type":"core.image","props":{"src":"https://example.test/photo.jpg","alt":"指定首图","loading":"off","fetchPriority":"high"}}`
	const slides = `{"id":"slides","type":"core.imagecarousel","props":{"effect":"fade","items":[{"url":"https://example.test/slide.jpg","mobileUrl":"https://example.test/small.jpg","alt":"首屏"},{"url":"https://example.test/slide2.jpg","alt":"次屏"}]}}`
	const arc = `{"id":"arc","type":"core.arcgallery","props":{"items":[{"url":"https://example.test/arc.jpg","alt":"弧面图"}]}}`
	const info = `{"id":"info","type":"core.infoboxcarousel","props":{"items":[{"visualType":"icon","image":"https://example.test/info.jpg","title":"图标"}]}}`
	const noImage = `{"id":"empty","type":"core.infoboxcarousel","props":{"items":[{"title":"无图"},{"visualType":"icon","image":"https://example.test/later.jpg","title":"非首屏"}]}}`
	const gallery = `{"id":"thumb","type":"core.gallery","props":{"mode":"carousel","items":[{"url":"https://example.test/gallery.jpg","alt":"画廊"}]}}`
	const optOut = `{"id":"skip","type":"core.gallery","props":{"mode":"carousel","carousel":{"firstEagerOff":true},"items":[{"url":"https://example.test/skip.jpg","alt":"关闭首图"}]}}`
	const custom = `{"id":"custom","type":"core.gallery","props":{"mode":"carousel","loading":"on","items":[{"url":"https://example.test/lazy.jpg","alt":"按组件加载"},{"url":"https://example.test/custom.jpg","alt":"指定优先级","loading":"off","fetchPriority":"high"}]}}`
	container := func(nodes ...string) string {
		return `{"id":"group","type":"core.container","props":{"tag":"section"},"children":[` + strings.Join(nodes, ",") + `]}`
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	probe := func(url string) []core.AssetVariant {
		return []core.AssetVariant{{URL: "https://example.test/thumb.jpg", Width: 640, Height: 360, OriginalWidth: 1200, OriginalHeight: 675}}
	}
	cache := NewMemoryNodeCache(32)
	for _, tc := range []struct {
		name, first string
		nodes       []string
		n           int
	}{
		{"大图在前", "https://example.test/photo.jpg", []string{image, container(slides, arc, info, gallery)}, 7},
		{"显式首图在前", "https://example.test/photo.jpg", []string{explicit, container(arc, slides, info, gallery)}, 7},
		{"叠层在前", "https://example.test/slide.jpg", []string{container(slides, arc), info, gallery, image}, 7},
		{"前置无图卡片", "https://example.test/arc.jpg", []string{noImage, container(arc, info), slides, gallery, image}, 8},
		{"图标在前", "https://example.test/info.jpg", []string{info, slides, gallery, image}, 6},
		{"画廊在前", "https://example.test/gallery.jpg", []string{gallery, slides, arc, image}, 6},
		{"作者指定", "https://example.test/slide.jpg", []string{optOut, custom, slides, image}, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := `{"settings":{"layout":{"mode":"full"}},"root":[` + strings.Join(tc.nodes, ",") + `]}`
			for _, mode := range []CompileMode{CompileModePublish, CompileModePreview} {
				opts := []CompileOption{WithAssetProbe(probe), WithCompileMode(mode), WithNodeCache(cache), WithThemeSettings(&ThemeSettings{Images: ThemeImages{LazyLoad: "on"}})}
				page := compileDoc(t, set, doc, opts...)
				again := compileDoc(t, set, doc, opts...)
				if again.HTML != page.HTML || page.CSS != again.CSS {
					t.Fatalf("%v 重复编译输出不一致", mode)
				}
				z := html.NewTokenizer(strings.NewReader(page.HTML))
				n := 0
				for {
					kind := z.Next()
					if kind == html.ErrorToken {
						if z.Err() != io.EOF {
							t.Fatal(z.Err())
						}
						break
					}
					if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
						continue
					}
					tok := z.Token()
					if tok.Data != "img" {
						continue
					}
					n++
					attr := map[string]string{}
					for _, a := range tok.Attr {
						attr[a.Key] = a.Val
					}
					priority := attr["src"] == tc.first || attr["src"] == "https://example.test/custom.jpg"
					sizer := attr["src"] == "https://example.test/slide.jpg" && attr["alt"] == ""
					if (attr["fetchpriority"] == "high") != (priority && !sizer) || (attr["loading"] == "eager") != priority || !priority && attr["loading"] != "lazy" {
						t.Errorf("%v 首图应为 %s，实际图片属性 %v", mode, tc.first, attr)
					}
				}
				if n != tc.n || !strings.Contains(page.HTML, "sky-ifc-sizer") || strings.Count(page.HTML, "srcset=\"https://example.test/small.jpg\"") != 2 {
					t.Fatalf("%v 轮播图片、占位或移动端来源异常，共 %d 张：%s", mode, n, page.HTML)
				}
			}
		})
	}
}

func TestExplicitImagePriorityOutsideVisibleContent(t *testing.T) {
	set := frontendComponentSet(t)
	const photo = `{"id":"photo","type":"core.image","props":{"src":"https://example.test/photo.jpg","alt":"指定图片","loading":"on","fetchPriority":"high"}}`
	const arc = `{"id":"arc","type":"core.arcgallery","props":{"items":[{"url":"https://example.test/arc.jpg","alt":"弧面图"}]}}`
	for _, tc := range []struct{ name, before string }{
		{"图片部分端隐藏", strings.Replace(photo, `"src"`, `"advanced":{"hideOn":{"mobile":true}},"src"`, 1)},
		{"对话框内图片", `{"id":"popup","type":"core.dialog","props":{"trigger":"打开"},"children":[` + photo + `]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := `{"settings":{"layout":{"mode":"full"}},"root":[` + tc.before + `,` + arc + `]}`
			out := compileDoc(t, set, doc, WithCompileMode(CompileModePublish))
			images := publishedImageAttrs(t, out.HTML)
			if len(images) != 2 || images[0]["fetchpriority"] != "high" || images[0]["loading"] != "lazy" ||
				images[1]["fetchpriority"] != "high" || images[1]["loading"] != "eager" {
				t.Fatalf("保留作者配置并让可见画廊获得自动提名，实际图片属性 %v", images)
			}
		})
	}
}

func TestCarouselHeroDimensions(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, effect, ratio, mobile     string
		probes, desktopTags, mobileTags int
	}{
		{"分端原图及占位", "fade", "original", "mobile", 2, 2, 2},
		{"普通轨道", "slide", "", "mobile", 2, 1, 1},
		{"分端同图", "fade", "", "desktop", 1, 2, 2},
		{"作者指定比例", "fade", "1:1", "mobile", 0, 0, 0},
		{"移动端缺少有效原尺寸", "fade", "original", "unknown", 2, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const base = "https://example.test/"
			probes := 0
			probe := func(url string) []core.AssetVariant {
				probes++
				switch url {
				case base + "desktop.jpg":
					return []core.AssetVariant{{OriginalWidth: 0, OriginalHeight: 200}, {OriginalWidth: 1600, OriginalHeight: 900}}
				case base + "mobile.jpg":
					return []core.AssetVariant{{OriginalWidth: 630, OriginalHeight: 840}}
				case base + "unknown.jpg":
					return []core.AssetVariant{{Width: 200, Height: 200, OriginalWidth: -1, OriginalHeight: 840}}
				default:
					t.Fatalf("不应探测非首图 %q", url)
					return nil
				}
			}
			doc := `{"settings":{"layout":{"mode":"full"}},"root":[
				{"id":"hero","type":"core.imagecarousel","props":{"effect":"` + tc.effect + `","aspectRatio":"` + tc.ratio + `","items":[
					{"url":"https://example.test/desktop.jpg","mobileUrl":"https://example.test/` + tc.mobile + `.jpg"},
					{"url":"https://example.test/next.jpg"}]}},
				{"id":"other","type":"core.imagecarousel","props":{"effect":"fade","items":[{"url":"https://example.test/other.jpg"}]}}
			]}`
			out := compileDoc(t, set, doc, WithAssetProbe(probe)).HTML
			dims := `width="630" height="840"`
			if tc.mobile == "desktop" {
				dims = `width="1600" height="900"`
			}
			if probes != tc.probes || strings.Count(out, `src="https://example.test/desktop.jpg" width="1600" height="900"`) != tc.desktopTags ||
				strings.Count(out, `srcset="https://example.test/`+tc.mobile+`.jpg" `+dims) != tc.mobileTags ||
				strings.Count(out, ` width="`) != tc.desktopTags+tc.mobileTags {
				t.Fatalf("探测 %d 次，期望 %d 次；首图与占位的尺寸应按端输出：%s", probes, tc.probes, out)
			}
		})
	}
}
