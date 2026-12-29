package builder

import (
	"io"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"go_wp/pkg/builder/core"
)

func publishedImageAttrs(t *testing.T, raw string) []map[string]string {
	t.Helper()
	var images []map[string]string
	z := html.NewTokenizer(strings.NewReader(raw))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				t.Fatal(z.Err())
			}
			return images
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		if tok.Data != "img" {
			continue
		}
		attrs := map[string]string{}
		for _, a := range tok.Attr {
			attrs[a.Key] = a.Val
		}
		images = append(images, attrs)
	}
}

const articleCovers = `{"id":"art-list","type":"core.articleList","props":{"dataMode":"static","skin":"editorial","columns":"3","columnsTablet":"2","columnsMobile":"1","staticItems":[{"title":"第一篇","featuredImage":"/storage/one.jpg"},{"title":"第二篇","featuredImage":"/storage/two.jpg"},{"title":"重复","featuredImage":"/storage/one.jpg"}]}}`

func TestHeroVisibilityAcrossPageChrome(t *testing.T) {
	set := frontendComponentSet(t)
	const photo = `{"id":"early","type":"core.image","props":{"src":"/storage/early.jpg","alt":"非正文"}}`
	const carousel = `{"id":"hm-hero-carousel","type":"core.imagecarousel","props":{"effect":"slide","aspectRatio":"16:9","items":[{"url":"/storage/desktop.jpg","mobileUrl":"/storage/mobile.jpg","alt":"主图"},{"url":"/storage/later.jpg","alt":"次图"}]}}`
	const nav = `{"id":"menu","type":"core.nav","props":{"items":[{"label":"商品","url":"/shop","panelBlockId":"shared"}]}}`
	const warning = `{"id":"warning","type":"core.heading","props":{"text":"告示"}}`
	const marquee = `{"id":"marquee","type":"core.heading","props":{"text":"滚动条"}}`
	container := func(props, child string) string {
		return `{"id":"before","type":"core.container","props":` + props + `,"children":[` + child + `]}`
	}
	resolver := &mockBlockResolver{roots: map[string][]*core.Node{"shared": {probeNode("product", "core.image", `{"src":"/storage/panel.jpg","alt":"菜单"}`)}}}
	probe := func(url string) []core.AssetVariant {
		return []core.AssetVariant{{URL: "/storage/thumb.jpg", Width: 640, Height: 360, OriginalWidth: 1200, OriginalHeight: 675}}
	}
	for _, tc := range []struct{ name, early, content, want string }{
		{"菜单悬浮面板", nav, carousel, "desktop.jpg"},
		{"告示页眉与跑马灯", warning + "," + container(`{"tag":"header"}`, photo+","+nav) + "," + marquee, carousel, "desktop.jpg"},
		{"对话框", strings.Replace(container(`{"trigger":"打开"}`, photo), "core.container", "core.dialog", 1), carousel, "desktop.jpg"},
		{"底部面板", strings.Replace(container(`{"trigger":"打开"}`, photo), "core.container", "core.bottomsheet", 1), carousel, "desktop.jpg"},
		{"循环滚动副本", strings.Replace(container(`{}`, photo), "core.container", "core.marquee", 1), carousel, "desktop.jpg"},
		{"抽屉", container(`{"drawer":{"enabled":true,"side":"right","triggerId":"open"}}`, photo), carousel, "desktop.jpg"},
		{"父容器仅部分端可见", container(`{"advanced":{"hideOn":{"mobile":true}}}`, photo), carousel, "desktop.jpg"},
		{"隐藏父容器", strings.Replace(container(`{}`, photo), `"props"`, `"hidden":true,"props"`, 1), carousel, "desktop.jpg"},
		{"仅桌面轮播", strings.Replace(carousel, `"effect"`, `"advanced":{"hideOn":{"mobile":true}},"effect"`, 1), articleCovers, "one.jpg"},
		{"文章列表", warning + "," + container(`{"tag":"header"}`, nav) + "," + marquee, articleCovers, "one.jpg"},
		{"轮播之后的文章列表", carousel, articleCovers, "desktop.jpg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := `{"settings":{"layout":{"mode":"full"}},"root":[` + tc.early + `,{"id":"main","type":"core.container","props":{"tag":"main"},"children":[` + tc.content + `]}]}`
			raw := compileDoc(t, set, doc, WithBlockResolver(resolver), WithAssetProbe(probe), WithThemeSettings(&ThemeSettings{Images: ThemeImages{LazyLoad: "on"}})).HTML
			images := publishedImageAttrs(t, raw)
			high := 0
			for _, a := range images {
				if a["fetchpriority"] == "high" {
					high++
					if !strings.HasSuffix(a["src"], tc.want) || a["loading"] != "eager" {
						t.Errorf("应优先 %s，实际 %v", tc.want, a)
					}
				} else if a["loading"] != "lazy" {
					t.Errorf("次图未延迟加载 %v", a)
				}
			}
			if high != 1 {
				t.Errorf("期望仅有一个自动提名，实际 %v", images)
			}
			if strings.Contains(tc.early, nav) && !strings.Contains(raw, "panel.jpg") {
				t.Error("未实际渲染导航面板")
			}
			if tc.content == carousel && (strings.Count(raw, `/storage/mobile.jpg"`) != 1 || strings.Count(raw, `/storage/desktop.jpg"`) != 1) {
				t.Error("桌面/手机图丢失或重复")
			}
		})
	}
}

func TestArticleCoverBatchSelection(t *testing.T) {
	set := frontendComponentSet(t)
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[` + articleCovers + "," + strings.Replace(articleCovers, "art-list", "again", 1) + `]}`
	calls := 0
	batch := func(urls []string) (map[string][]core.AssetVariant, error) {
		calls++
		if len(urls) != 2 || !strings.HasSuffix(urls[0], "/one.jpg") || !strings.HasSuffix(urls[1], "/two.jpg") {
			t.Fatalf("未按原顺序去重 %v", urls)
		}
		return map[string][]core.AssetVariant{urls[0]: {
			{URL: "/storage/thumb.jpg", Width: 320, Height: 180, OriginalWidth: 1600, OriginalHeight: 900},
			{URL: "/storage/thumb-again.jpg", Width: 320, Height: 180},
			{URL: "/storage/medium.jpg", Width: 768, Height: 432},
		}}, nil
	}
	for pass := 1; pass <= 2; pass++ {
		page := compileDoc(t, set, doc, WithAssetBatchProbe(batch), WithAssetProbe(func(u string) []core.AssetVariant { t.Fatalf("列表出现逐图查询 %q", u); return nil }))
		images := publishedImageAttrs(t, page.HTML)
		if calls != pass || len(images) != 6 {
			t.Fatalf("批次数 %d，图片 %v", calls, images)
		}
		for i, a := range images {
			if (a["fetchpriority"] == "high") != (i == 0) || (a["loading"] == "eager") != (i == 0) {
				t.Errorf("图片优先级不符 %v", a)
			}
			if i%3 == 1 {
				if !strings.HasSuffix(a["src"], "/two.jpg") || a["width"] != "" || a["srcset"] != "" || a["sizes"] != "" {
					t.Errorf("无候选保留原图 %v", a)
				}
				continue
			}
			if !strings.HasSuffix(a["src"], "/one.jpg") || !strings.Contains(a["srcset"], "/thumb.jpg 320w") || !strings.Contains(a["srcset"], "/medium.jpg 768w") || strings.Count(a["srcset"], "320w") != 1 || a["width"] != "1600" || a["height"] != "900" || a["sizes"] != "(max-width: 767px) 100vw, (max-width: 1024px) 50vw, calc(100vw / 3)" {
				t.Errorf("响应式信息错误 %v", a)
			}
		}
	}
}

func TestArticleCoverDoesNotChangeSingleProbe(t *testing.T) {
	set := frontendComponentSet(t)
	const photo = `{"id":"independent","type":"core.image","props":{"src":"/storage/one.jpg","alt":"原图"}}`
	opts := []CompileOption{
		WithAssetBatchProbe(func(urls []string) (map[string][]core.AssetVariant, error) { return nil, nil }),
		WithAssetProbe(func(string) []core.AssetVariant {
			return []core.AssetVariant{{URL: "/storage/single.jpg", Width: 640, Height: 360}}
		}),
	}
	for _, nodes := range []string{photo + "," + articleCovers, articleCovers + "," + photo} {
		doc := `{"settings":{"layout":{"mode":"full"}},"root":[` + nodes + `]}`
		images := publishedImageAttrs(t, compileDoc(t, set, doc, opts...).HTML)
		for _, a := range images {
			if (a["alt"] == "原图") != strings.Contains(a["srcset"], "single.jpg 640w") {
				t.Errorf("单图和集合探测互相覆盖 %v", a)
			}
		}
	}
}
