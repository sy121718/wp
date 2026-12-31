package templates

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/public/test/architecture/internal/source"
)

// 直接读模板才能定位指令源行。普通与筛选 x-field 仅包裹字段，仍要校验其中的原生类。
// ExpandAdminSugar 展开后的校验见 TestAdminFormControlBaseCoverageAllMigrated。
var (
	uiRetiredButton = regexp.MustCompile(`(?:^|[^\w-])wb-(?:btn(?:-[\w-]+)?|icon-btn)\b`)
	uiElement       = regexp.MustCompile(`(?is)<(input|textarea|select|button|a|nav|div|section|ul|span)\b(?:\{\{.*?\}\}|"(?:(?:\{\{.*?\}\})|[^"])*"|'(?:(?:\{\{.*?\}\})|[^'])*'|[^'"><])*?>`)
	uiComments      = regexp.MustCompile(`(?s)<!--.*?-->|\{\*.*?\*\}`)
	uiClass         = regexp.MustCompile(`(?is)\s:?class\s*=\s*(?:"((?:\{\{.*?\}\}|[^"])*)"|'((?:\{\{.*?\}\}|[^'])*)'|([^\s>'"]+))`)
	uiType          = regexp.MustCompile(`(?i)\stype\s*=\s*["']?([\w-]+)`)
	uiPager         = regexp.MustCompile(`(?i)(?:^|[-_\s])(pagination|pager|pages)(?:$|[-_\s])`)
	uiPageItem      = regexp.MustCompile(`(?i)(?:^|[-_\s])(?:pager?-?(?:btn|item|link|num|number|prev|next|current|first|last)|(?:prev|next)-?page)(?:$|[-_\s])`)
	uiPageAttrs     = regexp.MustCompile(`(?i)\sdata-(?:(?:catalog|loop)-page|page|pick-(?:prev|next))(?:[=\s>])`)
	uiAction        = regexp.MustCompile(`(?i)(?:^|[-_\s])(?:submit|save|cancel|confirm|apply|reset|checkout|buy|delete|remove|send|upload|download|add|create|edit|update|primary|secondary)(?:$|[-_\s])`)
	uiWord          = regexp.MustCompile(`[[:alnum:]_-]+`)
	uiField         = regexp.MustCompile(`\sx-field(?:[\s>])`)
	uiParts         = regexp.MustCompile(`\sx-(?:drawer-trigger|pagination|row-check|search|segmented|multiselect|tab)(?:[\s=>])`)
	uiTheme         = regexp.MustCompile(`\{\{\s*yield\s+themeControl\(\s*(?:className="(form-input|form-select)")?\s*\)\s*\}\}`)
	uiNative        = regexp.MustCompile(`(?s)\{\{\s*yield\s+native(Checkbox|Radio|Select|Textarea)\((.*?)\)\s*\}\}`)
	uiNativeClass   = regexp.MustCompile(`(?:className|labelClass)\s*=\s*["']([^"']+)["']`)
	uiComposite     = regexp.MustCompile(`(?:\srole\s*=\s*["'](?:tab|switch|menuitem)["']|\sdata-wb-pop-trigger=|\sdata-palette-swatch\b)`)
	uiHidden        = regexp.MustCompile(`\shidden(?:[\s>]|=)`)
	uiToggle        = regexp.MustCompile(`(?:^|\s)[\w-]+-toggle(?:\s|$)`)
	uiDOM           = regexp.MustCompile(`\b(createElement|el|element|makeElement|dom|h)\s*\(\s*['"](input|textarea|select|button|nav|a)['"]`)
	uiVar           = regexp.MustCompile(`([\w$]+)\s*(?::[^;={}\n]+)?=\s*(?:[\w$.]+\s*\.\s*)?$`)
	uiChoice        = regexp.MustCompile(`([\w$]+)\s*=\s*[\w$.]+\s*\?[^;\n]*$`)
	uiAssign        = regexp.MustCompile(`(?:\b(?:let|const|var)\s+|[;\n]\s*)([\w$]+)\s*(?::[^;={}\n]+)?=\s*[^=]`)
	uiAttr          = regexp.MustCompile(`\b([\w$]+)\s*\.\s*(className\s*=|classList\s*\.\s*add\s*\(|type\s*=|setAttribute\s*\(\s*['"](?:class|type)['"]\s*,)\s*([^;\n]+)`)
	uiAppend        = regexp.MustCompile(`\b([\w$]+)\s*\.\s*append(?:Child)?\s*\(\s*([\w$]+)\s*[,)]`)
	uiShadow        = regexp.MustCompile(`([\w$]+)\s*=\s*[\w$.]+\.attachShadow\s*\(`)
)

func uiHas(classes string, names ...string) bool {
	for _, token := range uiWord.FindAllString(classes, -1) {
		for _, name := range names {
			if token == name {
				return true
			}
		}
	}
	return false
}

func uiClassOf(tag string) string {
	m := uiClass.FindStringSubmatch(tag)
	if m != nil {
		return strings.Join(m[1:], "")
	}
	return ""
}

// 仅认仍未闭合的上层元素及其自身 class，不把前一个控件的 type 或说明文字当类名。
func uiParent(context, tag string) string {
	at := strings.LastIndex(context, "<"+tag)
	if at < 0 || strings.Contains(context[at:], "</"+tag+">") {
		return ""
	}
	open, _, _ := strings.Cut(context[at:], ">")
	return open
}

func uiNeed(tag, kind, classes, markup, context string) string {
	if kind == "hidden" || uiParts.MatchString(markup) {
		return ""
	}
	if tag == "nav" || tag == "div" || tag == "ul" || tag == "section" {
		if uiPager.MatchString(classes) && !uiHas(classes, "pagination", "pagination-pages", "pagination-info") {
			return "分页容器用 x-pagination 或 .pagination-pages"
		}
		return ""
	}
	if tag == "button" || tag == "a" || tag == "span" || tag == "input" && (kind == "submit" || kind == "reset" || kind == "button") {
		if uiHas(classes, "pagination-btn") {
			return ""
		}
		if uiPageItem.MatchString(classes) || uiPageAttrs.MatchString(markup) || tag != "span" && (uiHas(uiClassOf(uiParent(context, "nav")), "pagination-pages") || uiHas(uiClassOf(uiParent(context, "div")), "pagination-pages")) {
			return "页码、上下页用 .pagination-btn"
		}
		if tag == "span" || uiHas(classes, "btn", "wb-stepper-btn", "wb-seg-btn", "wb-seg-item", "list-tool-btn", "user-menu-item") {
			return ""
		}
		// 页签、弹出菜单、胶囊删除键、属性复位点和图文选项不是普通提交按钮。
		if kind == "button" && (uiComposite.MatchString(markup) || uiHidden.MatchString(markup) || uiHas(uiClassOf(uiParent(context, "div")), "wb-document-options") || uiHas(classes, "filter-chip-remove", "theme-field-reset", "wb-device-reset", "wb-prop-reset", "wb-reset-dot", "variant-gen-option")) {
			return ""
		}
		if kind == "submit" || kind == "reset" || tag != "a" && (classes == "" || uiAction.MatchString(classes)) {
			return "普通操作按钮用 .btn 或共享按钮部件"
		}
		return ""
	}
	if kind == "checkbox" || kind == "radio" {
		if uiHas(classes, "form-checkbox", "form-check-input", "form-check") {
			return "使用 label.checkbox / label.radio 或 x-field type=checkbox"
		}
		if tag == "input" && kind == "checkbox" && uiField.MatchString(markup) {
			return ""
		}
		label := uiParent(context, "label")
		if uiHas(uiClassOf(label), kind, "wb-seg-item", "wbms-option") ||
			kind == "checkbox" && (uiHas(uiClassOf(label), "wb-check-field", "ui-switch") ||
				label != "" && uiHas(uiClassOf(uiParent(context, "div")), "wb-field-check")) ||
			uiHas(uiClassOf(uiParent(context, "td")), "col-check") || uiHas(uiClassOf(uiParent(context, "th")), "col-check") {
			return ""
		}
		// 仅承载交互状态的隐藏开关、整卡选择及颜色样本由其可见宿主负责焦点和选中态。
		if uiComposite.MatchString(markup) || uiComposite.MatchString(label) || uiToggle.MatchString(classes) || uiHas(classes, "sr-only", "sky-sr-only", "sky-selector-radio", "sky-cardstack-close", "sky-mc-check", "media-card-check") || strings.Contains(markup, `aria-hidden="true"`) && strings.Contains(markup, `tabindex="-1"`) {
			return ""
		}
		return "复选与单选复用 label.checkbox / label.radio 或公共选择部件"
	}
	if tag == "input" && adminFormSkipTypes[kind] {
		return ""
	}
	if uiHidden.MatchString(markup) && strings.Contains(markup, `aria-hidden="true"`) && strings.Contains(markup, `tabindex="-1"`) {
		return ""
	}
	wanted := map[string]string{"input": "form-input", "select": "form-select", "textarea": "form-textarea"}[tag]
	if tag == "input" && (uiHas(classes, "wb-stepper-input", "wb-tok-input", "wbs-search", "sky-form-tags-entry") || strings.Contains(markup, `name="_hp"`) && strings.Contains(markup, `aria-hidden="true"`)) {
		return ""
	}
	if uiHas(classes, wanted) || tag == "select" && uiHas(classes, "wbs-native") {
		return ""
	}
	return "常规 " + tag + " 使用 ." + wanted
}

func uiReuseScan(text string, script bool) []string {
	var issues []string
	add := func(at int, tag, kind, classes, markup, context string) {
		hint := uiNeed(tag, kind, classes, markup, context)
		if hint != "" {
			issues = append(issues, fmt.Sprintf("%d %s [%s %s]", 1+strings.Count(text[:at], "\n"), hint, tag, classes))
		}
	}
	blank := func(s string) string { return strings.Repeat("\n", strings.Count(s, "\n")) }
	text = uiComments.ReplaceAllStringFunc(text, blank)
	if loc := uiRetiredButton.FindStringIndex(text); loc != nil {
		issues = append(issues, fmt.Sprintf("%d 工作台按钮请用 .btn 与紧凑密度", 1+strings.Count(text[:loc[0]], "\n")))
	}
	if script {
		// 独立 ShadowRoot 中的模板不能继承宿主样式。保留同一脚本对常规 DOM 的检查。
		for _, m := range uiShadow.FindAllStringSubmatch(text, -1) {
			inner := regexp.MustCompile(regexp.QuoteMeta(m[1]) + "\\.innerHTML\\s*=\\s*\x60[^\x60]*\x60")
			text = inner.ReplaceAllStringFunc(text, blank)
		}
	}
	for _, m := range uiNative.FindAllStringSubmatchIndex(text, -1) {
		tag, kind, classes := strings.ToLower(text[m[2]:m[3]]), "", ""
		if class := uiNativeClass.FindStringSubmatch(text[m[4]:m[5]]); class != nil {
			classes = class[1]
		} else if tag == "radio" {
			classes = "radio"
		}
		if tag == "checkbox" || tag == "radio" {
			tag, kind = "input", tag
		}
		add(m[0], tag, kind, classes, "", `<label class="`+classes+`">`)
	}
	for _, m := range uiElement.FindAllStringSubmatchIndex(text, -1) {
		raw := text[m[0]:m[1]]
		classes, kind := uiClassOf(raw), ""
		if a := uiType.FindStringSubmatch(raw); a != nil {
			kind = strings.ToLower(a[1])
		}
		if a := uiTheme.FindStringSubmatch(raw); a != nil && strings.Contains(text, `block themeControl(className="form-select")`) && strings.Contains(text, `class="{{classList(className,`) {
			classes = a[1]
			if classes == "" {
				classes = "form-select"
			}
		}
		add(m[0], strings.ToLower(text[m[2]:m[3]]), kind, classes, raw, text[max(0, m[0]-1300):m[0]])
	}
	if !script {
		return issues
	}
	for _, m := range uiDOM.FindAllStringSubmatchIndex(text, -1) {
		tag := text[m[4]:m[5]]
		before := text[max(0, m[0]-600):m[0]]
		owner := uiVar.FindStringSubmatch(before)
		if owner == nil {
			owner = uiChoice.FindStringSubmatch(before)
		}
		snippet := text[m[0]:min(len(text), m[1]+1600)]
		call, _, _ := strings.Cut(snippet, ")")
		classes, kind, parent := "", "", ""
		if text[m[2]:m[3]] != "createElement" {
			classes = call
		}
		if owner != nil {
			for _, assignment := range uiAssign.FindAllStringSubmatchIndex(snippet, -1) {
				if snippet[assignment[2]:assignment[3]] == owner[1] {
					snippet = snippet[:assignment[0]]
					break
				}
			}
			for _, attr := range uiAttr.FindAllStringSubmatch(snippet, -1) {
				if attr[1] != owner[1] {
					continue
				}
				if strings.Contains(attr[2], "type") {
					if fields := strings.Fields(attr[3]); len(fields) > 0 {
						kind = strings.Trim(fields[0], "'\")")
					}
				} else {
					classes += " " + attr[3]
				}
			}
			if kind == "checkbox" || kind == "radio" {
				for _, pos := range uiAppend.FindAllStringSubmatchIndex(snippet, -1) {
					if snippet[pos[4]:pos[5]] != owner[1] {
						continue
					}
					for _, attr := range uiAttr.FindAllStringSubmatch(before+snippet[:pos[0]], -1) {
						if attr[1] != snippet[pos[2]:pos[3]] || !strings.Contains(attr[2], "class") {
							continue
						}
						parent = `<label class="` + strings.Join(uiWord.FindAllString(attr[3], -1), " ") + `">`
						if uiHas(attr[3], "col-check") {
							parent = `<td class="col-check">`
						}
					}
					break
				}
			}
		}
		classes = strings.Join(uiWord.FindAllString(classes, -1), " ")
		if tag == "button" && kind != "submit" && kind != "reset" && !uiAction.MatchString(classes) && !uiPageItem.MatchString(classes) {
			continue
		}
		add(m[0], tag, kind, classes, call, parent)
	}
	return issues
}

func TestPublicUIReuse(t *testing.T) {
	var seenDOM bool
	for _, dir := range []string{"internal/templates", "pkg/builder", "internal/builder/extensions", "pkg/view/ui/src/js", "internal/module/workbench/http/scripts"} {
		root := filepath.Join("../..", dir)
		files := 0
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "static" || d.Name() == "assets" {
					return filepath.SkipDir
				}
				return nil
			}
			ext := filepath.Ext(path)
			if ext != ".html" && ext != ".ts" && ext != ".js" || strings.HasSuffix(path, ".d.ts") || strings.Contains(path, ".test.") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files++
			src := string(raw)
			if ext != ".html" {
				src, err = source.TSCode(src, nil)
				seenDOM = seenDOM || uiDOM.MatchString(src)
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
			}
			for _, issue := range uiReuseScan(src, ext != ".html") {
				t.Errorf("%s:%s", strings.TrimPrefix(filepath.ToSlash(path), "../../"), issue)
			}
			return nil
		})
		if err != nil || files == 0 {
			t.Fatalf("控件扫描 %s 未完成 %v", dir, err)
		}
		t.Logf("%s 已扫描 %d 份模板或脚本", dir, files)
	}
	if !seenDOM {
		t.Fatal("未命中任何动态创建的控件，请检查脚本扫描入口")
	}
}

func TestPublicUIReuseExamples(t *testing.T) {
	for _, tc := range []struct {
		src string
		bad int
	}{
		{`<input class="form-input"><button class="btn" type="submit">好</button><select class="form-select"></select><textarea class="form-textarea"></textarea>`, 0},
		{`<summary class="wb-btn wb-btn-secondary">选项</summary>`, 1},
		{`button.className='wb-icon-btn'`, 1},
		{`<span class="ai-wb-btn-ico"></span><button class="btn btn-icon btn-ghost"></button>`, 0},
		{`<textarea class="form-input"></textarea><button type="submit" class="local-submit"></button>`, 2},
		{`<input type="hidden"><input type="range"><select x-segmented></select><label class="checkbox"><input type="checkbox"></label>`, 0},
		{`<input type="checkbox" class="form-check-input"><input type="checkbox">`, 2},
		{`<nav class="news-pager"><a class="news-page-next"></a></nav>`, 2},
		{`<nav class="pagination-pages"><a class="pagination-btn"></a></nav>`, 0},
		{`const a=document.createElement('input'); b.className='form-input';`, 1},
		{`const a=document.createElement('input'); a.className='form-input';`, 0},
		{`const a=document.createElement('a'); a.className='local-page-num';`, 1},
		{`const t='<button type="submit">';`, 1},
		{`<input aria-label="名称"><textarea x-if="ok" aria-label="备注"></textarea><select data-x="v" aria-label="选择"></select>`, 3},
		{`<button x-drawer-trigger src="/admin/items/new"></button><button x-drawer-trigger :class="primary" :src="target"></button>`, 0},
		{`<button data-x-drawer-trigger type="submit"></button>`, 1},
		{`<button x-if="ok" class="box-save" type="button"></button><button x-can type="submit" class="box-ok"></button>`, 2},
		{`<button class="btn" type="submit" x-if="ok"></button><button role="tab" type="button"></button>`, 0},
		{`<label class="checkbox"><input type="checkbox"></label><label><input aria-label="权限" type="checkbox"></label>`, 1},
		{`<label>checkbox <input type="checkbox"><input type="checkbox"></label><input type="radio" aria-label="按钮">`, 3},
		{`<label class="checkbox"><input type="radio"></label><input type="checkbox" data-check-item>`, 2},
		{`<div class="wb-field-check"><label><input type="checkbox"></label></div>`, 0},
		{`<input x-field id="name" type="text" class="form-select" t:label="name|名称">`, 1},
		{`<button x-dropdown-item type="submit"></button><input x-checkbox-field type="checkbox">`, 2},
		{`<input x-field filter id="q" label="搜索"><input x-field type="radio" label="一">`, 2},
		{`<input x-field type="checkbox" t:label="one|一"><input x-search name="keyword"><nav x-pagination></nav>`, 0},
		{`<button type="submit" x-if="enabled" class="local"></button><input type="submit" value="提交">`, 2},
		{`<nav class="pagination-pages"><a href="/?page=1">1</a><button type="button" class="btn">2</button></nav>`, 2},
		{`<div class="news-pages"><button class="pagination-btn" type="button"></button></div>`, 1},
		{`<div class="pagination-pages"><a class="pagination-btn"></a><span class="pagination-btn is-active"></span></div>`, 0},
		{`{{yield nativeSelect(name="type", className="local")}}{{yield nativeTextarea(name="description")}}`, 2},
		{`{{yield nativeCheckbox(labelClass="checkbox")}}{{yield nativeTextarea(className="form-textarea")}}`, 0},
		{`<select x-select></select><button type="submit" x-hold-btn></button><button x-reset-dot></button>`, 3},
		{`<select {{yield themeControl()}}></select>`, 1},
		{`{{block themeControl(className="form-select")}}class="{{classList(className, "form-input--sm", true)}}"{{end}}<select {{yield themeControl()}}></select>`, 0},
		{`{{block themeControl(className="form-select")}}class="local"{{end}}<select {{yield themeControl()}}></select>`, 1},
		{`const field =
		  document
		    .createElement (
		      "input"
		    );
		  field
		    .classList.add(
		       "form-input");`, 0},
		{`const field =
		  document.createElement(
		      "input");
		  other.className =
		    "form-input";`, 1},
		{`const field = document.createElement("input"); field.type = "text"; field.setAttribute("aria-label", "名称");`, 1},
		{`let a = document.createElement("input"); a = document.createElement("input"); a.className="form-input";`, 1},
		{`const field = document.createElement("input"); field.type="checkbox"; parent.className="checkbox"; other.append(field);`, 1},
		{`const label = document.createElement("label");label.className="checkbox"; const c = document.createElement("input"); c.type="checkbox"; label.append(c);`, 0},
		{`const field = document.createElement("button"); field.type = "submit"; field.className="local";`, 1},
		{`const field = document.createElement("button"); field.className="custom-page-next";`, 1},
		{"const root = h.attachShadow({mode:'open'}); root.innerHTML = \x60<input>\x60; normal.innerHTML = \x60<input>\x60;", 1},
	} {
		if issues := uiReuseScan(tc.src, true); len(issues) != tc.bad {
			t.Errorf("%s 预期命中 %d，实际 %v", tc.src, tc.bad, issues)
		}
	}
}

func TestEditorCompactButtonStyles(t *testing.T) {
	for _, rel := range []string{"static/css/ui.css", "static/css/editor.css", "static/css/editor-a11y.css"} {
		css := uiCssStripComments(readBackendStaticCSS(t, rel))
		if uiRetiredButton.MatchString(css) || regexp.MustCompile(`\.wb-body\s+svg\b`).MatchString(css) {
			t.Errorf("%s 重新引入了独立按钮体系或工作台全局 SVG 尺寸", rel)
		}
	}
}
