package builder

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"

	"go_wp/pkg/builder/core"
)

type uiBlock struct {
	file  string
	attrs []string
	class string

	noStyle       bool
	previewOnly   bool
	publishedOnly bool
	// 纯行为控件也可通过 WBUI.register 登记，不因没有样式而跳过扫描基座。
	scanControl     bool
	needsPrimitives bool
}

var uiBaseClasses = []string{

	"btn", "btn-primary", "btn-secondary", "btn-ghost", "btn-danger", "btn-sm", "btn-icon",

	"wb-btn", "wb-btn-primary", "wb-btn-secondary", "wb-btn-ghost", "wb-icon-btn",

	"form-input", "form-select", "form-textarea", "form-label", "form-hint", "form-error",
	"form-group", "checkbox", "radio",

	"wbs",

	"form-inline", "form-row",

	"card", "card-header", "card-title", "card-body",

	"table-wrap", "data-table", "data-table-wide",

	"pagination-pages",

	"badge", "badge-success", "badge-warning", "badge-danger", "badge-info", "badge-mute",
	"dot",

	"wb-stepper", "wb-seg", "wb-reset-dot",
	"wb-guarded-switch", "wb-count-ring", "wb-inline-edit", "wb-chip", "wb-split-btn",
	"wb-push-range", "wb-aspect-lock", "wb-tok-search", "wb-private",
	"wb-gauge", "wb-donut", "wb-dotbars", "wb-forecast", "wb-scan-ring",
}

var uiBlocks = []uiBlock{
	{file: "site-pointer.js", class: "sky-pointer", noStyle: true},
	{file: "site-preview.js", attrs: []string{"data-site-read", "data-write", "data-component-instance"}, noStyle: true, previewOnly: true},
	{file: "site-actions.js", attrs: []string{"data-component-action"}, noStyle: true},
	{file: "site-data.js", attrs: []string{"data-site-read"}, noStyle: true},
	{file: "site-loop.js", attrs: []string{"data-loop-page"}, noStyle: true, publishedOnly: true},
	{file: "site-catalog.js", attrs: []string{"data-site-catalog", "data-site-search"}, noStyle: true},
	{file: "site-product.js", attrs: []string{"data-site-product"}, noStyle: true},
	{file: "site-variant.js", attrs: []string{"data-sky-variant-field"}, noStyle: true},
	// 先注册写请求基座，再挂载原生表单监听器。纯展示和本地浮层不加载两者。
	{file: "request.js", attrs: []string{"data-write", "data-write-host", "data-read-target"}, noStyle: true},
	{file: "read.js", attrs: []string{"data-read-target"}, noStyle: true, scanControl: true, publishedOnly: true},
	{file: "native-form.js", attrs: []string{"data-write", "data-write-host"}, noStyle: true},
	{file: "site-business.js", attrs: []string{"data-user-business-nav"}, noStyle: true, scanControl: true},
	{file: "site-recent.js", attrs: []string{"data-recent-form"}, noStyle: true, publishedOnly: true},
	{file: "site-saved.js", attrs: []string{"data-saved-panel"}, noStyle: true, scanControl: true},
	{file: "site-user.js", attrs: []string{"data-user-form"}, noStyle: true, scanControl: true},
	{file: "site-gift-payment.js", attrs: []string{"data-gift-pay"}, noStyle: true},
	{file: "site-commerce.js", attrs: []string{"data-site-cart"}, noStyle: true, scanControl: true},
	{file: "site-order-tools.js", attrs: []string{"data-order-tools"}, noStyle: true, publishedOnly: true},
	{file: "site-orders.js", attrs: []string{"data-site-orders"}, noStyle: true},
	{file: "requires_js.js", attrs: []string{"data-requires-js"}, noStyle: true},
	{file: "spring.js", needsPrimitives: true, attrs: []string{"data-hold-confirm", "data-wb-vernier", "data-wb-seg"}, scanControl: true},
	{file: "scrub.js", attrs: []string{"data-wb-scrub", "data-wb-scrub-for", "data-wb-stepper"}, scanControl: true},
	{file: "vernier.js", attrs: []string{"data-wb-vernier"}, scanControl: true},
	{file: "segmented.js", attrs: []string{"data-wb-seg"}, scanControl: true},
	{file: "reset_dot.js", attrs: []string{"data-wb-reset-dot"}, scanControl: true},
	{file: "swipe_check.js", attrs: []string{"data-selectable", "data-swipe-check"}, scanControl: true},
	{file: "guarded_switch.js", attrs: []string{"data-wb-guarded-switch", "data-wb-opt-switch"}, scanControl: true},
	{file: "count_ring.js", attrs: []string{"data-wb-count-ring"}, scanControl: true},
	{file: "inline_edit.js", needsPrimitives: true, attrs: []string{"data-wb-inline-edit", "data-wb-dismiss-chip"}, scanControl: true},
	{file: "split_button.js", needsPrimitives: true, attrs: []string{"data-wb-split-btn"}, scanControl: true},
	{file: "push_range.js", attrs: []string{"data-wb-push-range"}, scanControl: true},
	{file: "aspect_lock.js", attrs: []string{"data-wb-aspect-lock"}, scanControl: true},
	{file: "priority_toolbar.js", needsPrimitives: true, attrs: []string{"data-wb-priority-bar"}, scanControl: true},
	{file: "token_search.js", attrs: []string{"data-wb-token-search", "data-wb-ghost-complete"}, scanControl: true},
	{file: "privacy_mask.js", attrs: []string{"data-wb-private", "data-wb-dropzone"}, scanControl: true},
	{file: "micro_charts.js", attrs: []string{"data-wb-sparkline", "data-wb-gauge", "data-wb-donut", "data-wb-dot-bars", "data-wb-forecast", "data-wb-scan-ring"}, scanControl: true},
	{file: "select.js", needsPrimitives: true, attrs: []string{"data-ui-select"}},
	{file: "showif.js", attrs: []string{"data-show-if-field"}, noStyle: true, scanControl: true},
	{file: "modal.js", needsPrimitives: true, attrs: []string{"data-modal", "data-modal-open", "data-modal-close"}},
	{file: "drawer.js", needsPrimitives: true, attrs: []string{"data-drawer-open", "data-drawer-close", "data-drawer", "data-drawer-mask"}},
	{file: "confirm.js", needsPrimitives: true, attrs: []string{"data-confirm", "data-saved-panel"}},
	{file: "colorfield.js", attrs: []string{"data-color-field"}},
	{file: "iconfield.js", attrs: []string{"data-icon-field", "data-icon-name"}},
	{file: "themetoggle.js", attrs: []string{"data-theme-toggle"}},
}

func UIAssetFiles() []string {
	files := make([]string, 0, len(uiBlocks)+3)
	files = append(files, "_util.js", "primitives.js")
	for _, block := range uiBlocks {
		files = append(files, block.file)
	}
	return append(files, "index.js")
}

type htmlFeatures map[string]struct{}

type htmlScan struct {
	attrs   htmlFeatures
	classes htmlFeatures
}

func (c *CompiledPage) featureScan() htmlScan {
	if c.Features != nil {
		attrs := htmlFeatures(c.Features.Attrs())
		return htmlScan{
			attrs:   attrs,
			classes: htmlFeatures(c.Features.Classes()),
		}
	}
	return collectHTMLScan(c.HTML)
}

func collectHTMLFeatures(content string) htmlFeatures {
	return collectHTMLScan(content).attrs
}

func collectHTMLScan(content string) htmlScan {
	out := htmlScan{attrs: make(htmlFeatures), classes: make(htmlFeatures)}
	z := html.NewTokenizer(strings.NewReader(content))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		_, more := z.TagName()
		for more {
			var key, val []byte
			key, val, more = z.TagAttr()
			name := strings.ToLower(string(key))
			if strings.HasPrefix(name, "data-") {
				out.attrs[name] = struct{}{}
			}

			if name == "class" {
				for _, token := range strings.Fields(string(val)) {
					if c := strings.ToLower(strings.TrimSpace(token)); c != "" {
						out.classes[c] = struct{}{}
					}
				}
			}
		}
	}
	return out
}

func relevantAttrs(attrs htmlFeatures) htmlFeatures {
	out := make(htmlFeatures)
	for name := range attrs {
		single := htmlFeatures{name: struct{}{}}
		if relevantAttr(single) {
			out[name] = struct{}{}
		}
	}
	return out
}

func relevantAttr(single htmlFeatures) bool {
	for _, block := range uiBlocks {
		if block.hit(htmlScan{attrs: single}) {
			return true
		}
	}
	return len(core.MatchingEnhanceBlocks(single)) > 0
}

func hasUIBaseClass(classes htmlFeatures) bool {
	for _, c := range uiBaseClasses {
		if _, ok := classes[c]; ok {
			return true
		}
	}
	return false
}

func (b uiBlock) hit(scan htmlScan) bool {
	if b.class != "" {
		if _, ok := scan.classes[b.class]; ok {
			return true
		}
	}
	for _, attr := range b.attrs {
		if _, ok := scan.attrs[attr]; ok {
			return true
		}
	}
	return false
}

func usedUIFiles(scan htmlScan, previewReadOnly bool) (files []string, needStyle bool) {
	var needScan, primitivesLoaded bool
	for _, block := range uiBlocks {
		if (block.publishedOnly && previewReadOnly) || (block.previewOnly && !previewReadOnly) || !block.hit(scan) {
			continue
		}
		// 动效扩展与浮层共享同一套原语，必须在首个消费者之前初始化。
		if block.needsPrimitives && !primitivesLoaded {
			files = append(files, "primitives.js")
			primitivesLoaded = true
		}
		files = append(files, block.file)
		needStyle = needStyle || !block.noStyle
		needScan = needScan || block.scanControl
	}
	if needStyle || needScan {
		files = append(append([]string{"_util.js"}, files...), "index.js")
	}
	return files, needStyle
}

func documentUIAssets(scan htmlScan, css string, sources map[string]string, previewReadOnly, compact bool) (string, string, error) {
	files, needStyleFromAttrs := usedUIFiles(scan, previewReadOnly)
	needStyle := needStyleFromAttrs || hasUIBaseClass(scan.classes)

	var fragCSS string
	if _, ok := scan.attrs["data-site-cart"]; ok {
		fragCSS = cartFragmentBaseCSS()
	}
	if len(files) == 0 && !needStyle && fragCSS == "" {
		return "", "", nil
	}

	baseCSS, err := selectUIStyles(pickCSS(needStyle, css), scan, compact)
	if err != nil {
		return "", "", fmt.Errorf("切分控件基座样式失败: %w", err)
	}
	if sources == nil {
		return joinCSS(baseCSS, fragCSS), "", nil
	}
	parts := make([]string, 0, len(files))
	for _, file := range files {
		src := sources[file]
		if strings.TrimSpace(src) == "" {
			return "", "", fmt.Errorf("控件资源缺失: %s", file)
		}
		parts = append(parts, src)
	}
	if needStyle && strings.TrimSpace(css) == "" {
		return "", "", fmt.Errorf("控件资源缺失: ui.css")
	}
	return joinCSS(baseCSS, fragCSS), strings.Join(parts, "\n"), nil
}

func pickCSS(need bool, css string) string {
	if need {
		return css
	}
	return ""
}

func joinCSS(first, second string) string {
	switch {
	case first == "":
		return second
	case second == "":
		return first
	}
	return first + "\n\n" + second
}
