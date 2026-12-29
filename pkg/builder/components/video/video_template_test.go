package video

import (
	"strings"
	"testing"
	"testing/fstest"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
)

type videoRenderCtx struct {
	Classes string
	NodeID  string
	V       View
}

func renderVideoTemplate(t *testing.T, v View) string {
	t.Helper()
	return renderVideoTemplateT(t, v, nil)
}

// renderVideoTemplateT 用给定的取词函数渲染；translate 为 nil 时按模板兜底输出。
func renderVideoTemplateT(t *testing.T, v View, translate func(key, fallback string) string) string {
	t.Helper()
	src, ok := core.OwnedTemplate("video")
	if !ok {
		t.Fatal("video 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"video.html": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("video.html")
	if err != nil {
		t.Fatalf("解析 video 模板失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(key, fallback string) string {
		if translate != nil {
			if got := translate(key, fallback); got != "" {
				return got
			}
		}
		return fallback
	})
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, videoRenderCtx{Classes: "sky-c-v1", NodeID: "v1", V: v}); err != nil {
		t.Fatalf("渲染 video 模板失败: %v", err)
	}
	return buf.String()
}

func TestVideoEmbedIframeHardening(t *testing.T) {
	html := renderVideoTemplate(t, BuildView(&Props{URL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ"}))
	for _, want := range []string{
		"<iframe",
		`src="https://www.youtube.com/embed/dQw4w9WgXcQ"`,
		`referrerpolicy="strict-origin-when-cross-origin"`,
		`sandbox="allow-scripts allow-same-origin allow-presentation allow-popups"`,
		`title="视频"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("iframe 缺少 %q: %s", want, html)
		}
	}
	if strings.Contains(html, "allow-forms") || strings.Contains(html, "allow-top-navigation") {
		t.Fatalf("sandbox 不应给多余权限: %s", html)
	}
}

// 标题文案只在模板里取词：缺词输出中文兜底，有译文输出译文。
func TestVideoEmbedTitleFromTemplateT(t *testing.T) {
	if html := renderVideoTemplate(t, BuildView(&Props{URL: "https://youtu.be/dQw4w9WgXcQ"})); !strings.Contains(html, `title="视频"`) {
		t.Fatalf("缺词时应输出中文兜底标题: %s", html)
	}

	var seenKey string
	html := renderVideoTemplateT(t, BuildView(&Props{URL: "https://youtu.be/dQw4w9WgXcQ"}), func(key, fallback string) string {
		seenKey = key
		return "Video"
	})
	if seenKey != "videoembed" {
		t.Fatalf("取词 key = %q, want videoembed", seenKey)
	}
	if !strings.Contains(html, `title="Video"`) {
		t.Fatalf("有译文时应输出译文标题: %s", html)
	}
}

func TestVideoTemplateVideoElement(t *testing.T) {
	on := true
	html := renderVideoTemplate(t, BuildView(&Props{URL: "/storage/clip.mp4", Controls: &on, Autoplay: true, Loop: true}))
	for _, want := range []string{"<video", " controls", " autoplay", " muted", " loop", "playsinline", `preload="metadata"`, `<source src="/storage/clip.mp4">`} {
		if !strings.Contains(html, want) {
			t.Fatalf("video 元素缺少 %q: %s", want, html)
		}
	}
}

func TestVideoFacadeWithLazyOrPoster(t *testing.T) {
	vLazy := BuildView(&Props{URL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ", LazyFacade: true})
	if !vLazy.IsFacade {
		t.Fatalf("YouTube 开启 LazyFacade 后应走封面点击加载模式")
	}
	if vLazy.Poster != "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg" {
		t.Fatalf("自动推导 YouTube 封面地址错误: %q", vLazy.Poster)
	}
	if vLazy.EmbedPlaySrc != "https://www.youtube.com/embed/dQw4w9WgXcQ?autoplay=1" {
		t.Fatalf("点击播放地址未附带 autoplay=1: %q", vLazy.EmbedPlaySrc)
	}
	html := renderVideoTemplate(t, vLazy)
	for _, want := range []string{`class="sky-video-facade"`, `data-video-embed="https://www.youtube.com/embed/dQw4w9WgXcQ?autoplay=1"`, `class="sky-video-poster"`, `class="sky-video-play"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("封面模式模板缺少 %q: %s", want, html)
		}
	}
	if strings.Contains(html, "<iframe") {
		t.Fatalf("封面模式下首屏不应直接渲染 iframe: %s", html)
	}
}

func TestVideoLightbox(t *testing.T) {
	v := BuildView(&Props{URL: "/storage/film.mp4", Poster: "/storage/film.webp", Lightbox: true, CaptionsSrc: "/storage/film.vtt"})
	if !v.IsLightbox {
		t.Fatal("Lightbox=true 应置位 IsLightbox")
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-video-lightbox" {
		t.Fatalf("DeclareFeatures 应声明 data-video-lightbox，实际 %v", attrs)
	}
	html := renderVideoTemplate(t, v)
	for _, want := range []string{`data-video-lightbox="/storage/film.mp4"`, `data-video-lightbox-kind="video"`, `class="sky-video-play"`, `<template data-video-dialog>`, `<dialog data-sky-video-overlay`, `<video controls autoplay playsinline>`, `src="/storage/film.vtt"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("灯箱模板缺少 %q: %s", want, html)
		}
	}
}

func TestVideoAmbientToggle(t *testing.T) {
	noControls := false
	v := BuildView(&Props{URL: "/storage/loop.mp4", Autoplay: true, Loop: true, Controls: &noControls})
	if !v.IsAmbient {
		t.Fatal("自动循环且无原生控件的视频应置位 IsAmbient")
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-video-ambient-toggle" {
		t.Fatalf("DeclareFeatures 应声明 data-video-ambient-toggle，实际 %v", attrs)
	}
	html := renderVideoTemplate(t, v)
	for _, want := range []string{`data-video-ambient-toggle`, `aria-pressed="false"`, `class="sky-video-ico-pause"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("环境视频暂停微钮缺少 %q: %s", want, html)
		}
	}
}

func TestVideoPosterWrappedSafeURL(t *testing.T) {
	html := renderVideoTemplate(t, BuildView(&Props{URL: "https://example.test/v.mp4", Poster: "javascript:alert(1)"}))
	if strings.Contains(html, "javascript:") {
		t.Fatalf("poster 未经过 safeURL 过滤: %s", html)
	}
	if !strings.Contains(html, `poster="#"`) {
		t.Fatalf("危险 poster 应回落为 #: %s", html)
	}
}
