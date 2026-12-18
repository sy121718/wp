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

	prefixes []string

	noStyle     bool
	previewOnly bool
	// 纯行为控件也可通过 WBUI.register 登记，不因没有样式而跳过扫描基座。
	scanControl bool
}

var uiBaseClasses = []string{

	"btn", "btn-primary", "btn-secondary", "btn-ghost", "btn-danger", "btn-sm", "btn-icon",

	"wb-btn", "wb-btn-primary", "wb-btn-secondary", "wb-btn-ghost", "wb-icon-btn",

	"form-input", "form-select", "form-textarea", "form-label", "form-hint", "form-error",
	"form-group", "checkbox",

	"wbs",

	"form-inline", "form-row",

	"card", "card-header", "card-title", "card-body",

	"table-wrap", "data-table", "data-table-wide",

	"badge", "badge-success", "badge-warning", "badge-danger", "badge-info", "badge-mute",
	"dot",

	"wb-stepper", "wb-seg", "wb-reset-dot",
	"wb-guarded-switch", "wb-count-ring", "wb-inline-edit", "wb-chip", "wb-split-btn",
	"wb-push-range", "wb-aspect-lock", "wb-tok-search", "wb-private",
	"wb-gauge", "wb-donut", "wb-dotbars", "wb-forecast", "wb-scan-ring",
}

var uiBlocks = []uiBlock{
	{file: "htmx.min.js", attrs: []string{"data-write"}, prefixes: []string{"hx-"}, noStyle: true},
	{file: "site-preview.js", attrs: []string{"data-site-read", "data-write", "data-component-instance"}, prefixes: []string{"hx-"}, noStyle: true, previewOnly: true},
	{file: "site-actions.js", attrs: []string{"data-component-action"}, noStyle: true},
	{file: "site-data.js", attrs: []string{"data-site-read"}, noStyle: true},
	{file: "site-catalog.js", attrs: []string{"data-site-catalog", "data-site-search"}, noStyle: true},
	{file: "site-product.js", attrs: []string{"data-site-product"}, noStyle: true},
	{file: "site-variant.js", attrs: []string{"data-sky-variant-field"}, noStyle: true},
	// 写入扩展必须与 HTMX 本体成对选取，纯客户端弹窗和抽屉不需要传输层。
	{file: "wp-htmx.js", attrs: []string{"data-write"}, prefixes: []string{"hx-"}, noStyle: true},
	{file: "site-user.js", attrs: []string{"data-user-form"}, noStyle: true},
	{file: "site-commerce.js", attrs: []string{"data-site-cart"}, noStyle: true},
	{file: "site-orders.js", attrs: []string{"data-site-orders"}, noStyle: true},
	{file: "requires_js.js", attrs: []string{"data-requires-js"}, noStyle: true},
	{file: "spring.js", attrs: []string{"data-hold-confirm", "data-wb-vernier", "data-wb-seg"}, scanControl: true},
	{file: "scrub.js", attrs: []string{"data-wb-scrub", "data-wb-scrub-for", "data-wb-stepper"}, scanControl: true},
	{file: "vernier.js", attrs: []string{"data-wb-vernier"}, scanControl: true},
	{file: "segmented.js", attrs: []string{"data-wb-seg"}, scanControl: true},
	{file: "reset_dot.js", attrs: []string{"data-wb-reset-dot"}, scanControl: true},
	{file: "swipe_check.js", attrs: []string{"data-selectable", "data-swipe-check"}, scanControl: true},
	{file: "guarded_switch.js", attrs: []string{"data-wb-guarded-switch", "data-wb-opt-switch"}, scanControl: true},
	{file: "count_ring.js", attrs: []string{"data-wb-count-ring"}, scanControl: true},
	{file: "inline_edit.js", attrs: []string{"data-wb-inline-edit", "data-wb-dismiss-chip"}, scanControl: true},
	{file: "split_button.js", attrs: []string{"data-wb-split-btn"}, scanControl: true},
	{file: "push_range.js", attrs: []string{"data-wb-push-range"}, scanControl: true},
	{file: "aspect_lock.js", attrs: []string{"data-wb-aspect-lock"}, scanControl: true},
	{file: "priority_toolbar.js", attrs: []string{"data-wb-priority-bar"}, scanControl: true},
	{file: "token_search.js", attrs: []string{"data-wb-token-search", "data-wb-ghost-complete"}, scanControl: true},
	{file: "privacy_mask.js", attrs: []string{"data-wb-private", "data-wb-dropzone"}, scanControl: true},
	{file: "micro_charts.js", attrs: []string{"data-wb-gauge", "data-wb-donut", "data-wb-dot-bars", "data-wb-forecast", "data-wb-scan-ring", "data-wb-live-tasks"}, scanControl: true},
	{file: "select.js", attrs: []string{"data-ui-select"}},
	{file: "showif.js", attrs: []string{"data-show-if-field"}, noStyle: true, scanControl: true},
	{file: "modal.js", attrs: []string{"data-modal", "data-modal-open", "data-modal-close"}},
	{file: "drawer.js", attrs: []string{"data-drawer-open", "data-drawer-close", "data-drawer", "data-drawer-mask"}},
	{file: "confirm.js", attrs: []string{"data-confirm"}},
	{file: "colorfield.js", attrs: []string{"data-color-field"}},
	{file: "iconfield.js", attrs: []string{"data-icon-field", "data-icon-name"}},
	{file: "themetoggle.js", attrs: []string{"data-theme-toggle"}},
}

func UIAssetFiles() []string {
	files := make([]string, 0, len(uiBlocks)+2)
	files = append(files, "_util.js")
	for _, block := range uiBlocks {
		files = append(files, block.file)
	}
	return append(files, "index.js")
}

type htmlFeatures map[string]struct{}

type htmlScan struct {
	attrs   htmlFeatures
	classes htmlFeatures

	frags htmlFeatures
}

func (c *CompiledPage) featureScan() htmlScan {
	if c.Features != nil {
		attrs := htmlFeatures(c.Features.Attrs())
		scan := htmlScan{
			attrs:   attrs,
			classes: htmlFeatures(c.Features.Classes()),
		}

		if hasHXAttr(attrs) || strings.Contains(c.HTML, fragmentPathPrefix) {
			scan.frags = fragmentCapsFromHTML(c.HTML)
		}
		return scan
	}
	return collectHTMLScan(c.HTML)
}

func collectHTMLFeatures(content string) htmlFeatures {
	return collectHTMLScan(content).attrs
}

func collectHTMLScan(content string) htmlScan {
	out := htmlScan{attrs: make(htmlFeatures), classes: make(htmlFeatures), frags: make(htmlFeatures)}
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
			if strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "hx-") {
				out.attrs[name] = struct{}{}
			}

			if strings.HasPrefix(name, "hx-") {
				for _, cap := range fragmentCapsIn(string(val)) {
					out.frags[cap] = struct{}{}
				}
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
		if block.hit(single) {
			return true
		}
	}
	for _, block := range core.OwnedEnhanceBlocks() {
		for _, feat := range block.Feats {
			if _, ok := single[feat]; ok {
				return true
			}
		}
	}
	return false
}

func hasUIBaseClass(classes htmlFeatures) bool {
	for _, c := range uiBaseClasses {
		if _, ok := classes[c]; ok {
			return true
		}
	}
	return false
}

func (b uiBlock) hit(attrs htmlFeatures) bool {
	for _, attr := range b.attrs {
		if _, ok := attrs[attr]; ok {
			return true
		}
	}
	for _, prefix := range b.prefixes {
		for name := range attrs {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
	}
	return false
}

func usedUIFiles(attrs htmlFeatures, previewReadOnly bool) (files []string, needStyle bool) {
	var needScan bool
	for _, block := range uiBlocks {
		if (block.previewOnly && !previewReadOnly) || !block.hit(attrs) {
			continue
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

func uiAssetsForScan(scan htmlScan, css string, sources map[string]string, previewReadOnly bool) (string, string, error) {
	files, needStyleFromAttrs := usedUIFiles(scan.attrs, previewReadOnly)
	needStyle := needStyleFromAttrs || hasUIBaseClass(scan.classes)

	fragCSS := fragmentBaseCSSFor(scan.frags)
	if _, ok := scan.attrs["data-site-cart"]; ok {
		fragCSS = joinCSS(fragCSS, cartFragmentBaseCSS())
	}
	if len(files) == 0 && !needStyle && fragCSS == "" {
		return "", "", nil
	}

	baseCSS, err := uiCSSFor(pickCSS(needStyle, css), scan)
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
