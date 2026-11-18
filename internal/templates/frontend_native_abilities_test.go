package templates

import (
	"strings"
	"testing"
)

// 这些断言只覆盖原生能力的「落点契约」：具体行为由真实浏览器用例证明
// （preview-zoom-browser / drawer-reduced-motion-browser / media-admin-browser）。
// 它们防的是「规则被顺手删掉」——没有它们，样式回退不会让任何测试变红。

func readUIAsset(t *testing.T, name string) string {
	t.Helper()
	b, err := AssetFile(name)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", name, err)
	}
	return string(b)
}

func TestSidebarFocusVisibleAndReducedMotion(t *testing.T) {
	css := readUIAsset(t, "css/theme.css")

	for _, sel := range []string{
		".rail-btn:focus-visible",
		".tree-link:focus-visible",
		".tree-toggle:focus-visible",
		".pagination-btn:focus-visible",
		".pin-btn:focus-visible",
		".subnav-overview:focus-visible",
	} {
		if !strings.Contains(css, sel) {
			t.Errorf("theme.css 缺少 %s：侧栏/分页的键盘焦点不可见", sel)
		}
	}

	// 减少动效分支必须覆盖侧栏折叠与窄屏抽屉位移（transition 归零），
	// 否则偏好开启时仍有 220ms 位移动画。
	idx := strings.Index(css, "@media (prefers-reduced-motion: reduce)")
	if idx < 0 {
		t.Fatal("theme.css 缺少 prefers-reduced-motion 分支")
	}
	block := css[idx:]
	if end := strings.Index(block, "}"); end >= 0 {
		block = block[:end]
	}
	for _, want := range []string{".subnav", ".rail", ".tree-toggle .caret"} {
		if !strings.Contains(block, want) {
			t.Errorf("减少动效分支缺少 %s 的 transition: none", want)
		}
	}
}

func TestFormControlsKeepNativeFocusFallback(t *testing.T) {
	css := readUIAsset(t, "css/ui.css")

	// 无 :focus-visible 的基线（Safari 15.0）必须保留原生焦点环：
	// outline: none 只能出现在 @supports selector(:focus-visible) 里。
	if !strings.Contains(css, "@supports selector(:focus-visible)") {
		t.Error("ui.css 缺少 @supports selector(:focus-visible) 守卫，outline: none 会在旧基线丢掉键盘焦点")
	}
	// 共享外观组里不能再出现无条件 outline: none（旧写法）。
	appearance := cssRuleText(t, css, ".form-input,\n.form-select,\n.form-textarea,\n.wbs-trigger,\n.wbd-trigger {")
	if strings.Contains(appearance, "outline: none") {
		t.Error("共享外观组仍写死 outline: none：键盘焦点在旧基线会完全消失")
	}
}

// cssRuleText 取以 sel 开头的规则体；找不到返回空串（调用方据此判定）。
func cssRuleText(t *testing.T, css, sel string) string {
	t.Helper()
	idx := strings.Index(css, sel)
	if idx < 0 {
		return ""
	}
	rest := css[idx:]
	open := strings.Index(rest, "{")
	if open < 0 {
		return ""
	}
	closing := strings.Index(rest[open:], "}")
	if closing < 0 {
		return ""
	}
	return rest[open+1 : open+closing]
}

func TestAspectRatioPlaceholders(t *testing.T) {
	theme := readUIAsset(t, "css/theme.css")
	media, err := AssetFile("css/media-lib.css")
	if err != nil {
		t.Fatalf("读取 media-lib.css 失败: %v", err)
	}
	mediaCSS := string(media)

	cases := []struct {
		name string
		css  string
		sel  string
	}{
		{"预览缩略框", theme, ".preview-thumb {"},
		{"图集缩略图", theme, ".media-gallery-cell img {"},
		{"媒体库卡片缩略框", mediaCSS, ".media-card-thumb {"},
	}
	for _, tc := range cases {
		body := cssRuleText(t, tc.css, tc.sel)
		if body == "" {
			t.Fatalf("找不到规则 %s", tc.sel)
		}
		if !strings.Contains(body, "aspect-ratio") {
			t.Errorf("%s 缺少 aspect-ratio：资源加载前后占位尺寸不一致", tc.name)
		}
		if strings.Contains(body, "height: 120px") || strings.Contains(body, "height: 96px") ||
			strings.Contains(body, "height: var(--preview-outer-height") {
			t.Errorf("%s 仍以固定高度替代比例占位", tc.name)
		}
	}
}

func TestPreviewZoomUsesNativeDialog(t *testing.T) {
	js := readUIAsset(t, "js/ui/preview-zoom.js")
	for _, want := range []string{
		"document.createElement('dialog')",
		"showModal()",
		"dlg.addEventListener('close'",
		"returnFocus",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("preview-zoom.js 缺少 %q（原生 dialog / 焦点回归）", want)
		}
	}
	if strings.Contains(js, "preview-zoom-mask") {
		t.Error("preview-zoom.js 仍使用自绘遮罩类名：应改用原生 dialog + ::backdrop")
	}

	css := readUIAsset(t, "css/theme.css")
	for _, want := range []string{".preview-zoom[open]", ".preview-zoom::backdrop"} {
		if !strings.Contains(css, want) {
			t.Errorf("theme.css 缺少 %s", want)
		}
	}
}

func TestMediaThumbnailsUseNativeLazyLoading(t *testing.T) {
	js, err := AssetFile("js/media-admin.js")
	if err != nil {
		t.Fatalf("读取 media-admin.js 失败: %v", err)
	}
	src := string(js)
	if !strings.Contains(src, "img.loading = 'lazy'") {
		t.Error("media-admin.js 的动态缩略图没有设置原生懒加载")
	}
	if !strings.Contains(src, "img.alt = item.file_name") {
		t.Error("懒加载缩略图必须保留替代文本")
	}
}
