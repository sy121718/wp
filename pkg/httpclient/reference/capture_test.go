package reference

import (
	"bytes"
	"context"
	"image/png"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/httpclient/reference/referencetest"
)

func TestCaptureGuards(t *testing.T) {
	for _, test := range []struct{ target, source string }{
		{"https://198.18.0.1/", "<main>test</main>"},
		{"https://a.example.org/?token=bad", "<main>test</main>"},
		{"https://a.example.org/", "<base href='https://b.example.org/'><main>test</main>"},
		{"https://a.example.org/", "Snapshot-Content-Location: https://b.example.org/\r\nContent-Type: multipart/related; boundary=bound\r\n\r\n--bound\r\nContent-Type: text/html\r\nContent-Location: https://b.example.org/\r\n\r\n<main>test</main>\r\n--bound--"},
		{"https://a.example.org/", "<p>" + strings.Repeat("x", 12<<20)},
	} {
		if _, err := Capture(context.Background(), test.target, []byte(test.source)); err == nil {
			t.Fatal("未拦截异常来源", test.target)
		}
	}
}

func TestCaptureBrowser(t *testing.T) {
	if os.Getenv("GOWP_CHROME") == "" {
		t.Skip("指定 GOWP_CHROME 可验证真实隔离浏览器")
	}
	const raw = "https://public.example.org/"
	const source = `<!doctype html><title>页面</title><style>body{margin:0}main{background:#ffeedd}section{max-width:920px;margin:auto}h1{font-size:54px}@media(max-width:500px){h1{font-size:24px}}</style><main><section><h1>标题</h1><p>正文</p><form><input value="敏感"><p>隐藏</p></form><script>document.body.innerText="敏感"</script></section><section><details><summary>常见问题</summary><p>解答</p></details></section></main>`
	got, err := Capture(WithRenderer(t.Context(), referencetest.Render), raw, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "页面" || len(got.Sections) != 2 || got.Sections[0].Desktop.FontSize != 54 || got.Sections[0].Mobile.FontSize != 24 || got.Sections[0].Desktop.Width != 920 || len(got.Sections[1].FAQ) != 1 || got.Sections[1].FAQ[0].Answer != "解答" || strings.Contains(got.Sections[0].Text, "敏感") || strings.Contains(got.Sections[0].Text, "隐藏") {
		t.Fatalf("端侧结果不符 %+v", got.Sections)
	}
	diff, err := Compare(WithRenderer(t.Context(), referencetest.Render), got, source, "h1{color:red;font-size:60px}")
	if err != nil || diff.Desktop.ChangedPct <= 0 || diff.Mobile.MeanError <= 0 || len(diff.Desktop.DiffPNG) == 0 {
		t.Fatalf("差分无效 %v", err)
	}
	same, err := Compare(WithRenderer(t.Context(), referencetest.Render), got, source, "")
	if err != nil || same.Desktop.ChangedPct != 0 || same.Mobile.MeanError != 0 {
		t.Fatalf("相同画面差分不为零 %v", err)
	}
}

// 仅在本地独立保存的双端归档上执行，样本和位图均不写入仓库。
func TestCapturePairLocal(t *testing.T) {
	path := os.Getenv("GOWP_CAPTURE_DESKTOP")
	if path == "" || os.Getenv("GOWP_CHROME") == "" {
		t.Skip("需指定本地桌面归档、可选手机归档及页面 URL")
	}
	desk, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var mobile []byte
	if f := os.Getenv("GOWP_CAPTURE_MOBILE"); f != "" {
		mobile, e = os.ReadFile(f)
		if e != nil {
			t.Fatal(e)
		}
	}
	got, e := CapturePair(WithRenderer(t.Context(), referencetest.Render), os.Getenv("GOWP_CAPTURE_URL"), desk, mobile)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(got.Title, got.Mode, len(got.Images), got.Desktop.Height, got.Mobile.Height, got.Warnings)
	for _, s := range got.Sections {
		t.Log(s.Order, s.ImageEffects, len(s.Tracks), s.Kind, s.Title, s.Desktop, s.Mobile, "图片", len(s.Images), len(s.MobileImages), "文字", len(s.Paragraphs), "FAQ", len(s.FAQ), "链接", len(s.Actions))
		if s.Kind == "carousel" {
			t.Log("轮播", s.Slides, s.MobileSlides)
		}
	}
}

func TestCaptureCSSCarouselBrowser(t *testing.T) {
	if os.Getenv("GOWP_CHROME") == "" {
		t.Skip("指定 GOWP_CHROME 验收隔离轮播")
	}
	const raw = "https://example.org/"
	var css, slides strings.Builder
	css.WriteString(`body{margin:0}.swiper{overflow:hidden}.swiper-wrapper{display:flex;transform:translateX(-200%)}.swiper-slide{flex:0 0 100%;height:200px}.swiper-slide-duplicate{background:#000}`)
	slides.WriteString(`<div class="swiper-slide swiper-slide-duplicate"></div>`)
	for i := 1; i <= 4; i++ {
		c := strconv.Itoa(i)
		css.WriteString(".n" + c + "{background-color:" + []string{"red", "blue", "green", "yellow"}[i-1] + ";background-image:url('/桌" + c + ".jpg')}@media(max-width:767px){.n" + c + "{background-image:url('/手机" + c + ".jpg')}}")
		slides.WriteString(`<div class="swiper-slide n` + c + `"><h2>图` + c + `</h2><p>说明` + c + `</p></div>`)
	}
	source := `<!DOCTYPE html><style>` + css.String() + `</style><main><section class="swiper"><div class="swiper-wrapper">` + slides.String() + `</div></section><section><h2>其他</h2><p>第二部分</p></section></main>`
	got, e := Capture(WithRenderer(t.Context(), referencetest.Render), raw, []byte(source))
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Sections) != 2 {
		t.Fatalf("未提取独立图文 %+v", got.Sections)
	}
	if !slices.Equal(got.Warnings, []string{"imageMissing"}) {
		t.Fatalf("图片缺失未正确标明 %v", got.Warnings)
	}
	hero := got.Sections[0]
	if hero.Kind != "carousel" || len(hero.Images) != 4 || len(hero.MobileImages) != 4 || len(hero.Slides) != 4 || len(hero.Headings) != 4 || len(hero.Paragraphs) != 4 || hero.Slides[0].Title != "图1" || hero.Images[0] != raw+url.PathEscape("桌1.jpg") || hero.MobileImages[0] != raw+url.PathEscape("手机1.jpg") {
		t.Fatalf("未保留两端原序图 %+v", hero)
	}
	for _, vp := range []Viewport{got.Desktop, got.Mobile} {
		img, e := decodeView(vp)
		if e != nil {
			t.Fatal(e)
		}
		r, g, b, _ := img.At(vp.Width/2, 150).RGBA()
		if r == 0 || g != 0 || b != 0 {
			t.Errorf("%d 宽未对齐到红色首帧", vp.Width)
		}
	}
}

func TestCaptureClippingBrowser(t *testing.T) {
	if os.Getenv("GOWP_CHROME") == "" {
		t.Skip("指定 GOWP_CHROME 验收可见性")
	}
	const source = `<!doctype html>
 <style>
 body{margin:0}
 .out{position:fixed;left:100vw;top:0;width:80vw;height:100vh}
 .below{position:fixed;left:10px;top:105vh}
 .hidden{visibility:hidden}
 .ghost{opacity:0}
 .clip{overflow:hidden;width:120px;height:60px;position:relative}
 .shift{position:absolute;left:140px;top:0}
 .tiny{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0,0,0,0)}
 .mask{clip-path:inset(50%)}
 .icon{display:inline-block;width:80px;height:25px}
 .gap{margin-top:1200px}
 @keyframes reading {from{opacity:0}to{opacity:1}}
 .story{opacity:0;animation-name:reading;animation-timeline:view()}
 .narrow{display:none}
 @media(max-width:500px){.wide{display:none}.narrow{display:block}}
 </style>
 <header><nav class="wide"><a href="/wide">桌面导航</a></nav><nav class="narrow"><a href="/narrow">手机导航</a></nav></header>
 <aside class="out"><a href="/menu">离屏菜单</a></aside>
 <section class="below">移出文档的浮层</section>
 <section class="ghost">透明区</section>
 <section class="hidden">隐藏区</section>
 <section class="mask">裁剪区</section>
 <main><section><h1>合作伙伴</h1><div class="clip"><a href="/outside" class="shift">超出横向裁剪</a><a href="/ok">查看<span class="tiny">隐藏补充</span>案例</a></div>
 <a href="/only" class="icon" aria-label="无文字图标"></a><a href="/a" class="icon"><span class="tiny">读屏标签</span></a>
 <div class="ghost"><a href="/ghost">透明按钮</a></div><a href="/hidden" class="hidden">隐藏按钮</a>
 <a href="/clipped" class="mask">裁剪按钮</a><a href="/negative" style="position:absolute;left:-9999px">跳转</a>
 </section>
 <section class="gap"><div class="story"><h2>页尾</h2><p>随滚动显现</p></div><a href="/visible">滚动后可见</a><details><summary>测试</summary>折叠答案</details></section></main>`
	got, err := Capture(WithRenderer(t.Context(), referencetest.Render), "https://example.org/", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sections) != 3 {
		t.Fatalf("不应选择隐藏区块 %+v", got.Sections)
	}
	nav, partners, tail := got.Sections[0], got.Sections[1], got.Sections[2]
	if len(nav.Actions) != 1 || nav.Actions[0].Label != "桌面导航" || nav.Mobile.Height <= 0 || nav.Desktop.Height <= 0 {
		t.Fatalf("两端导航错误 %+v", nav)
	}
	if len(partners.Actions) != 1 || strings.ReplaceAll(partners.Actions[0].Label, " ", "") != "查看案例" || strings.Contains(partners.Text, "隐藏") || strings.Contains(partners.Text, "裁剪") {
		t.Fatalf("链接可见性错误 %+v", partners)
	}
	if tail.Title != "页尾" || !slices.Contains(tail.Paragraphs, "随滚动显现") || len(tail.Actions) != 1 || tail.Actions[0].Label != "滚动后可见" || len(tail.FAQ) != 1 || tail.FAQ[0].Answer != "折叠答案" || tail.Mobile.Y < 1000 {
		t.Fatalf("不能丢失纵向滚动内容或折叠问答 %+v", tail)
	}
}

func TestCaptureLocalMotion(t *testing.T) {
	if os.Getenv("GOWP_CHROME") == "" {
		t.Skip("需指定隔离浏览器")
	}
	const page = `<!doctype html><style>
article,img{display:block;width:180px;height:100px}
.card{background:url(/card.jpg)}
.card::after{content:"";opacity:0;background:radial-gradient(red, transparent)}
.card:hover::after,.card:focus-within::after{opacity:1}
.card:hover,.card:focus-within{box-shadow:0 6px 20px #f00}
.card:hover img,.photo:hover img{transform:scale(1.05)}
.absent:hover img{transform:scale(1.5)}
@media(max-width:320px){.plain:hover img{transform:scale(2)}}
.stage{height:300vh;view-timeline-name:--read;--story:1;background:white}
.pinned{position:sticky;top:0;height:100vh}
@layer effects{@container style(--story: 1){.copy{background:red;height:100px;animation: show linear both;animation-timeline:--read;animation-range:contain}}}
@keyframes show{0%,35%{opacity:0;transform:translateY(20px)}100%{opacity:1;transform:translateY(0px)}}
</style><main>
<section><article class="card">A</article><article class="photo"><img src="/photo.jpg"></article>
<article class="plain"><img src="/plain.jpg"></article></section>
<section class="stage"><div class="pinned"><div class="copy"><h2>Story</h2></div></div></section></main>`
	got, err := Capture(WithRenderer(t.Context(), referencetest.Render), "https://public.example.org/", []byte(page))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sections) != 2 {
		t.Fatalf("分区有误 %+v", got.Sections)
	}
	fx := got.Sections[0].ImageEffects
	if len(fx) != 2 || !fx[0].Inferred || !fx[0].Glow || !fx[0].Hover || !fx[0].Focus || fx[0].Zoom != 1.05 || fx[1].Zoom != 1.05 || fx[1].Glow || fx[1].Inferred || !slices.Contains(got.Warnings, "backgroundZoomInferred") {
		t.Fatalf("局部动效或推断提示不符 %+v %v", fx, got.Warnings)
	}
	image, err := png.Decode(bytes.NewReader(got.Desktop.PNG))
	if err != nil {
		t.Fatal(err)
	}
	_, green, _, _ := image.At(180, got.Sections[1].Desktop.Y+55).RGBA()
	if green != 65535 || got.Sections[1].Title != "Story" {
		t.Fatal("冻结截图应展示透明首帧，并保留可滚动显示的正文")
	}
	tracks := got.Sections[1].Tracks
	if len(tracks) != 1 || tracks[0].Role != "body" || len(tracks[0].Frames) != 3 || tracks[0].Frames[1].Offset != 35 || tracks[0].Frames[1].Y == nil || *tracks[0].Frames[1].Y != 20 {
		t.Fatalf("滚动轨道不符 %+v", tracks)
	}
}
