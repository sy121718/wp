package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ExpandSugar 在模板编译期将类 Blade/Vue 的声明式 HTML 标签与属性语法糖展开为标准 Jet 模板源码：
//
//  1. `<x-组件名 ...>` 与 `<x-slot:插槽名>...</x-slot:插槽名>`：自动按需注入 `/admin/partials/*.html` 的 import，
//     展开为受控的 block/yield 与块级插槽捕获（无需手写 `{{import}}`、`xxxOpen/xxxClose` 或 `slotRaw(sprintf(...))`）；
//  2. `:attr="expr"` 动态属性绑定：URL 属性（`:href` / `:src` / `:action` / `:formaction`）自动包裹 `safeURL((expr))`，
//     布尔属性（`:checked` / `:selected` / `:disabled` / `:hidden` / `:required` / `:readonly` / `:multiple` / `:open`）
//     按条件输出属性名，其余属性输出 `attr="{{ expr }}"`；
//  3. `t="key"` 与 `t:attr="key|兜底"` 原生取词糖：`<th t="colTitle">标题</th>` 展开为 `<th>{{ t("colTitle", "标题") }}</th>`，
//     `t:placeholder="k|兜底"` 展开为 `placeholder="{{ t("k", "兜底") }}"`；
//  4. `x-if="cond"` 标签级条件指令：编译期自动在外层包裹 `{{if (cond)}}...{{end}}`。
//
// 展开严格保持与原模板 1:1 的换行数（`\n`），保证后续词法/语法报错与 `Diagnose` 源码定位行号完全精准。
func ExpandSugar(templateName, src string) (string, error) {
	if !mightContainSugar(src) {
		return src, nil
	}
	p := &sugarParser{
		name:    templateName,
		src:     src,
		imports: make(map[string]struct{}),
	}
	body, err := p.transformRange(0, len(src), "", nil)
	if err != nil {
		return "", err
	}
	if len(p.imports) == 0 {
		return body, nil
	}
	return injectAutoImports(body, p.imports), nil
}

// mightContainSugar 快速短路不含任何语法糖特征的存量模板，保持零额外分配。
func mightContainSugar(src string) bool {
	return strings.Contains(src, "<x-") ||
		strings.Contains(src, "x-if=") ||
		strings.Contains(src, "t:") ||
		strings.Contains(src, `t="`) ||
		strings.Contains(src, `t='`) ||
		strings.Contains(src, " :")
}

var htmlVoidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var htmlBoolAttrs = map[string]bool{
	"checked": true, "selected": true, "disabled": true, "hidden": true,
	"readonly": true, "required": true, "multiple": true, "open": true,
	"autofocus": true,
}

var htmlSafeURLAttrs = map[string]bool{
	"href": true, "src": true, "action": true, "formaction": true,
}

type parsedAttr struct {
	rawName  string
	rawValue string
	hasValue bool
	quote    byte
	line     int
	rawText  string // 含前导空白的原始片段，便于普通 HTML 属性无损还原换行
}

type parentOptionCtx struct {
	kind      string // "segmented" | "multiselect" | "select"
	nameExpr  string
	valueExpr string
}

type sugarParser struct {
	name    string
	src     string
	imports map[string]struct{}
}

func (p *sugarParser) lineAt(offset int) int {
	if offset > len(p.src) {
		offset = len(p.src)
	}
	return 1 + strings.Count(p.src[:offset], "\n")
}

func (p *sugarParser) syntaxErr(offset int, format string, args ...any) error {
	return newParseError(p.name, p.lineAt(offset), fmt.Errorf(format, args...))
}

func (p *sugarParser) requireImport(partialPath string) {
	p.imports[partialPath] = struct{}{}
}

func (p *sugarParser) transformRange(start, end int, stopCloseTag string, optCtx *parentOptionCtx) (string, error) {
	var out strings.Builder
	out.Grow(end - start)
	i := start
	for i < end {
		// 1. 跳过 Jet 注释 {* ... *}
		if strings.HasPrefix(p.src[i:], "{*") {
			closeIdx := strings.Index(p.src[i+2:], "*}")
			if closeIdx < 0 {
				out.WriteString(p.src[i:end])
				return out.String(), nil
			}
			next := i + 2 + closeIdx + 2
			out.WriteString(p.src[i:next])
			i = next
			continue
		}
		// 2. 跳过 Jet 原生动作 {{ ... }}
		if strings.HasPrefix(p.src[i:], "{{") {
			next := skipJetAction(p.src, i)
			out.WriteString(p.src[i:next])
			i = next
			continue
		}
		// 3. 跳过 HTML 注释 <!-- ... -->
		if strings.HasPrefix(p.src[i:], "<!--") {
			closeIdx := strings.Index(p.src[i+4:], "-->")
			if closeIdx < 0 {
				out.WriteString(p.src[i:end])
				return out.String(), nil
			}
			next := i + 4 + closeIdx + 3
			out.WriteString(p.src[i:next])
			i = next
			continue
		}

		if p.src[i] != '<' {
			out.WriteByte(p.src[i])
			i++
			nextLT := strings.IndexAny(p.src[i:end], "<{")
			if nextLT < 0 {
				out.WriteString(p.src[i:end])
				break
			}
			out.WriteString(p.src[i : i+nextLT])
			i += nextLT
			continue
		}

		// 检查闭合标签 </...>
		if i+2 < end && p.src[i+1] == '/' {
			closeName, closeEnd, ok := scanCloseTag(p.src, i, end)
			if ok {
				if strings.HasPrefix(closeName, "x-") && closeName != stopCloseTag {
					return "", p.syntaxErr(i, "多余或未配对的闭合组件标签 </%s>", closeName)
				}
				out.WriteString(p.src[i:closeEnd])
				i = closeEnd
				continue
			}
		}

		// 检查开标签 <tagName ...>
		tagName, attrs, selfClosing, openEnd, ok, err := p.scanOpenTag(i, end)
		if err != nil {
			return "", err
		}
		if !ok {
			out.WriteByte(p.src[i])
			i++
			continue
		}

		lowerTag := strings.ToLower(tagName)
		// <script> 与 <style> 原样透传，绝不触碰其中的 JS / CSS 代码
		if lowerTag == "script" || lowerTag == "style" {
			if selfClosing {
				out.WriteString(p.src[i:openEnd])
				i = openEnd
				continue
			}
			bodyEnd, closeEnd, found := p.findMatchingElementEnd(openEnd, end, lowerTag)
			if !found {
				out.WriteString(p.src[i:end])
				return out.String(), nil
			}
			_ = bodyEnd
			out.WriteString(p.src[i:closeEnd])
			i = closeEnd
			continue
		}

		// 处理 <x-...> 组件与 <x-slot:...>
		if strings.HasPrefix(tagName, "x-") {
			if strings.HasPrefix(tagName, "x-slot:") {
				return "", p.syntaxErr(i, "<%s> 只能作为 <x-...> 组件的直接子插槽使用", tagName)
			}
			rendered, nextPos, err := p.expandComponentElement(i, openEnd, end, tagName, attrs, selfClosing)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = nextPos
			continue
		}

		// 处理 <x-segmented> / <x-multiselect> / <x-select> 内部的 <option> 子项自动绑定
		if lowerTag == "option" && optCtx != nil && (optCtx.kind == "segmented" || optCtx.kind == "multiselect" || optCtx.kind == "select") {
			rendered, nextPos, err := p.expandBoundOption(i, openEnd, end, tagName, attrs, selfClosing, optCtx)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = nextPos
			continue
		}

		// 普通 HTML 标签：检查是否携带 x-if / t / t:* / :attr 语法糖
		if !attrsHaveSugar(attrs) {
			out.WriteString(p.src[i:openEnd])
			i = openEnd
			continue
		}
		rendered, nextPos, err := p.expandHTMLSugarElement(i, openEnd, end, tagName, lowerTag, attrs, selfClosing, optCtx)
		if err != nil {
			return "", err
		}
		out.WriteString(rendered)
		i = nextPos
	}
	return out.String(), nil
}

func attrsHaveSugar(attrs []parsedAttr) bool {
	for _, a := range attrs {
		if a.rawName == "x-if" || a.rawName == "t" || strings.HasPrefix(a.rawName, "t:") || strings.HasPrefix(a.rawName, ":") {
			return true
		}
	}
	return false
}

// expandHTMLSugarElement 展开带 `x-if`、`t="key"`、`t:attr="key|兜底"` 或 `:attr="expr"` 的普通 HTML 元素。
func (p *sugarParser) expandHTMLSugarElement(tagStart, openEnd, limit int, tagName, lowerTag string, attrs []parsedAttr, selfClosing bool, optCtx *parentOptionCtx) (string, int, error) {
	var xIfExpr string
	var hasXIf bool
	var innerTKey string
	var hasInnerT bool
	var attrBuf strings.Builder

	for _, a := range attrs {
		leadingNL := preserveNewlinesOnly(a.rawText[:strings.Index(a.rawText, a.rawName)])
		switch {
		case a.rawName == "x-if":
			if !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return "", 0, p.syntaxErr(tagStart, "x-if 属性必须提供非空条件表达式")
			}
			hasXIf = true
			xIfExpr = a.rawValue
			attrBuf.WriteString(leadingNL)
		case a.rawName == "t":
			if !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return "", 0, p.syntaxErr(tagStart, `t="key" 属性必须提供非空词条 key`)
			}
			hasInnerT = true
			innerTKey = strings.TrimSpace(a.rawValue)
			attrBuf.WriteString(leadingNL)
		case strings.HasPrefix(a.rawName, "t:"):
			targetAttr := a.rawName[2:]
			key, fallback, err := splitTranslationSpec(a.rawValue)
			if err != nil {
				return "", 0, newParseError(p.name, a.line, fmt.Errorf("t:%s %w", targetAttr, err))
			}
			space := leadingSpaceOrNewlines(a.rawText, a.rawName)
			fmt.Fprintf(&attrBuf, `%s%s="{{ t(%q, %q) }}"`, space, targetAttr, key, fallback)
		case strings.HasPrefix(a.rawName, ":"):
			targetAttr := a.rawName[1:]
			if targetAttr == "" || !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return "", 0, newParseError(p.name, a.line, fmt.Errorf("动态属性 %s 必须提供表达式", a.rawName))
			}
			space := leadingSpaceOrNewlines(a.rawText, a.rawName)
			lowerAttr := strings.ToLower(targetAttr)
			switch {
			case htmlSafeURLAttrs[lowerAttr]:
				fmt.Fprintf(&attrBuf, `%s%s="{{ safeURL((%s)) }}"`, space, targetAttr, a.rawValue)
			case htmlBoolAttrs[lowerAttr]:
				fmt.Fprintf(&attrBuf, `%s{{if (%s)}} %s{{end}}`, preserveNewlinesOnly(space), a.rawValue, targetAttr)
			default:
				fmt.Fprintf(&attrBuf, `%s%s="{{ %s }}"`, space, targetAttr, a.rawValue)
			}
		default:
			attrBuf.WriteString(a.rawText)
		}
	}

	isVoid := selfClosing || htmlVoidElements[lowerTag]
	if isVoid && hasInnerT {
		return "", 0, p.syntaxErr(tagStart, `<%s t=%q> 自闭合或空元素不能使用标签体取词，请改用 t:属性="key|兜底"`, tagName, innerTKey)
	}

	closeBracket := ">"
	if selfClosing {
		closeBracket = " />"
	}
	// 保留原开标签尾部 `>` 之前的换行
	openTagOrig := p.src[tagStart:openEnd]
	builtOpen := "<" + tagName + attrBuf.String() + closeBracket
	builtOpen = alignNewlineCount(builtOpen, strings.Count(openTagOrig, "\n"))

	if isVoid {
		if hasXIf {
			return fmt.Sprintf("{{if (%s)}}%s{{end}}", xIfExpr, builtOpen), openEnd, nil
		}
		return builtOpen, openEnd, nil
	}

	if !hasXIf && !hasInnerT {
		return builtOpen, openEnd, nil
	}

	bodyEnd, closeEnd, found := p.findMatchingElementEnd(openEnd, limit, lowerTag)
	if !found {
		return "", 0, p.syntaxErr(tagStart, "<%s> 缺少对应的闭合标签 </%s>", tagName, tagName)
	}
	rawBody := p.src[openEnd:bodyEnd]
	rawClose := p.src[bodyEnd:closeEnd]

	var innerRendered string
	if hasInnerT {
		if strings.Contains(rawBody, "<") || strings.Contains(rawBody, "{{") {
			return "", 0, p.syntaxErr(tagStart, `<%s t=%q> 标签体内只允许纯文本默认兜底文案，不可嵌套子标签或模板表达式`, tagName, innerTKey)
		}
		fallback := strings.TrimSpace(rawBody)
		if fallback == "" {
			return "", 0, p.syntaxErr(tagStart, `<%s t=%q> 标签体内必须提供非空默认兜底文案`, tagName, innerTKey)
		}
		innerRendered = fmt.Sprintf("{{ t(%q, %q) }}%s", innerTKey, fallback, strings.Repeat("\n", strings.Count(rawBody, "\n")))
	} else {
		var err error
		innerRendered, err = p.transformRange(openEnd, bodyEnd, "", optCtx)
		if err != nil {
			return "", 0, err
		}
	}

	full := builtOpen + innerRendered + rawClose
	if hasXIf {
		full = fmt.Sprintf("{{if (%s)}}%s{{end}}", xIfExpr, full)
	}
	return full, closeEnd, nil
}

// expandBoundOption 在 `<x-segmented>` / `<x-multiselect>` / `<x-select>` 内部展开 `<option>` 子标签。
func (p *sugarParser) expandBoundOption(tagStart, openEnd, limit int, tagName string, attrs []parsedAttr, selfClosing bool, optCtx *parentOptionCtx) (string, int, error) {
	if selfClosing {
		return "", 0, p.syntaxErr(tagStart, "<option> 不能自闭合，请提供选项显示文本")
	}
	bodyEnd, closeEnd, found := p.findMatchingElementEnd(openEnd, limit, "option")
	if !found {
		return "", 0, p.syntaxErr(tagStart, "<option> 缺少闭合标签 </option>")
	}

	props, xIfExpr, innerTKey, err := p.extractComponentProps(tagStart, attrs)
	if err != nil {
		return "", 0, err
	}
	valExpr, ok := props["value"]
	if !ok {
		valExpr = `""`
	}

	rawBody := p.src[openEnd:bodyEnd]
	var labelExpr string
	if lbl, hasLbl := props["label"]; hasLbl {
		labelExpr = lbl
	} else if innerTKey != "" {
		fallback := strings.TrimSpace(rawBody)
		if fallback == "" {
			return "", 0, p.syntaxErr(tagStart, `<option t=%q> 标签体必须提供默认文案`, innerTKey)
		}
		labelExpr = fmt.Sprintf("t(%q, %q)", innerTKey, fallback)
	} else if trimmed := strings.TrimSpace(rawBody); strings.HasPrefix(trimmed, "{{") && strings.HasSuffix(trimmed, "}}") && strings.Count(trimmed, "{{") == 1 {
		labelExpr = strings.TrimSpace(trimmed[2 : len(trimmed)-2])
	} else {
		labelExpr = fmt.Sprintf("%q", strings.TrimSpace(rawBody))
	}

	checkedExpr := "false"
	if explicit, hasSel := props["selected"]; hasSel {
		checkedExpr = explicit
	} else if explicit, hasChk := props["checked"]; hasChk {
		checkedExpr = explicit
	} else if optCtx.valueExpr != "" {
		checkedExpr = fmt.Sprintf("optMatch(%s, %s)", optCtx.valueExpr, valExpr)
	}

	var code string
	switch optCtx.kind {
	case "segmented":
		code = fmt.Sprintf("{{yield segmentedOpt(name=%s, value=%s, label=%s, checked=%s)}}", optCtx.nameExpr, valExpr, labelExpr, checkedExpr)
	case "multiselect":
		code = fmt.Sprintf("{{yield multiFilterOpt(name=%s, value=%s, label=%s, checked=%s)}}", optCtx.nameExpr, valExpr, labelExpr, checkedExpr)
	case "select":
		disabledExpr := "false"
		if d, hasD := props["disabled"]; hasD {
			disabledExpr = d
		}
		code = fmt.Sprintf("{{yield selectFilterOpt(value=%s, label=%s, selected=%s, disabled=%s)}}", valExpr, labelExpr, checkedExpr, disabledExpr)
	}
	if xIfExpr != "" {
		code = fmt.Sprintf("{{if (%s)}}%s{{end}}", xIfExpr, code)
	}
	totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
	return alignJetActionNewlines(code, totalNL), closeEnd, nil
}

// extractComponentProps 将 `<x-...>` 上的静态属性、`:prop="expr"`、`t:prop="key|兜底"`、`x-if`、`t` 转为 Jet 表达式表。
func (p *sugarParser) extractComponentProps(tagStart int, attrs []parsedAttr) (props map[string]string, xIfExpr string, innerTKey string, err error) {
	props = make(map[string]string, len(attrs))
	for _, a := range attrs {
		nl := strings.Repeat("\n", strings.Count(a.rawText, "\n"))
		switch {
		case a.rawName == "x-if":
			if !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return nil, "", "", p.syntaxErr(tagStart, "x-if 属性必须提供条件表达式")
			}
			xIfExpr = nl + a.rawValue
		case a.rawName == "t":
			innerTKey = strings.TrimSpace(a.rawValue)
		case strings.HasPrefix(a.rawName, "t:"):
			propName := kebabToCamel(a.rawName[2:])
			key, fallback, serr := splitTranslationSpec(a.rawValue)
			if serr != nil {
				return nil, "", "", newParseError(p.name, a.line, fmt.Errorf("t:%s %w", propName, serr))
			}
			props[propName] = nl + fmt.Sprintf("t(%q, %q)", key, fallback)
		case strings.HasPrefix(a.rawName, ":"):
			propName := kebabToCamel(a.rawName[1:])
			if propName == "" || !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return nil, "", "", newParseError(p.name, a.line, fmt.Errorf("动态属性 %s 必须提供表达式", a.rawName))
			}
			props[propName] = nl + "(" + a.rawValue + ")"
		default:
			propName := kebabToCamel(a.rawName)
			if !a.hasValue {
				props[propName] = nl + "true"
			} else {
				props[propName] = nl + fmt.Sprintf("%q", a.rawValue)
			}
		}
	}
	return props, xIfExpr, innerTKey, nil
}

// expandComponentElement 展开 `<x-...>` 内置 UI 标签组件及其直接子 `<x-slot:...>`。
func (p *sugarParser) expandComponentElement(tagStart, openEnd, limit int, tagName string, attrs []parsedAttr, selfClosing bool) (string, int, error) {
	props, xIfExpr, innerTKey, err := p.extractComponentProps(tagStart, attrs)
	if err != nil {
		return "", 0, err
	}

	openNL := strings.Count(p.src[tagStart:openEnd], "\n")
	var bodyRawStart, bodyRawEnd, closeEnd int
	if selfClosing {
		closeEnd = openEnd
	} else {
		var found bool
		bodyRawEnd, closeEnd, found = p.findMatchingElementEnd(openEnd, limit, tagName)
		if !found {
			return "", 0, p.syntaxErr(tagStart, "<%s> 缺少对应的闭合标签 </%s>", tagName, tagName)
		}
		bodyRawStart = openEnd
	}
	closeNL := 0
	if !selfClosing {
		closeNL = strings.Count(p.src[bodyRawEnd:closeEnd], "\n")
	}

	wrapXIf := func(s string) string {
		if xIfExpr == "" {
			return s
		}
		return fmt.Sprintf("{{if (%s)}}%s{{end}}", xIfExpr, s)
	}

	switch tagName {
	case "x-search":
		p.requireImport("/admin/partials/filter_controls.html")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-search> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("searchField", props, []string{"id", "name", "value", "placeholder", "ariaLabel", "label", "btnMode", "debounce"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-filter-reset":
		p.requireImport("/admin/partials/filter_controls.html")
		if _, ok := props["href"]; !ok {
			return "", 0, p.syntaxErr(tagStart, "<x-filter-reset> 必须提供 href 或 :href 属性")
		}
		call := buildYieldCall("filterReset", props, []string{"href", "active"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-segmented":
		p.requireImport("/admin/partials/filter_controls.html")
		nameExpr := propOrDefault(props, "name", `""`)
		valExpr := props["value"]
		openCall := alignJetActionNewlines(buildYieldCall("segmentedOpen", props, []string{"label", "ariaLabel"}), openNL)
		var mid strings.Builder
		if optsExpr, hasOpts := props["options"]; hasOpts {
			selArg := valExpr
			if selArg == "" {
				selArg = `""`
			}
			fmt.Fprintf(&mid, "{{range _, __opt := filterOpts(%s, %s)}}{{yield segmentedOpt(name=%s, value=__opt.Value, label=__opt.Label, checked=__opt.Checked)}}{{end}}", optsExpr, selArg, nameExpr)
		}
		if !selfClosing {
			children, cerr := p.transformRange(bodyRawStart, bodyRawEnd, tagName, &parentOptionCtx{
				kind: "segmented", nameExpr: nameExpr, valueExpr: valExpr,
			})
			if cerr != nil {
				return "", 0, cerr
			}
			mid.WriteString(children)
		}
		closeCall := alignJetActionNewlines("{{yield segmentedClose()}}", closeNL)
		return wrapXIf(openCall + mid.String() + closeCall), closeEnd, nil

	case "x-multiselect":
		p.requireImport("/admin/partials/filter_controls.html")
		nameExpr := propOrDefault(props, "name", `""`)
		if _, hasID := props["id"]; !hasID {
			props["id"] = `"flt-" + ` + nameExpr
		}
		valExpr := props["value"]
		openCall := alignJetActionNewlines(buildYieldCall("multiFilterOpen", props, []string{"id", "label", "placeholder", "searchPlaceholder", "searchable", "threshold", "debounce"}), openNL)
		var mid strings.Builder
		if optsExpr, hasOpts := props["options"]; hasOpts {
			selArg := valExpr
			if selArg == "" {
				selArg = "nil"
			}
			fmt.Fprintf(&mid, "{{range _, __opt := filterOpts(%s, %s)}}{{yield multiFilterOpt(name=%s, value=__opt.Value, label=__opt.Label, checked=__opt.Checked)}}{{end}}", optsExpr, selArg, nameExpr)
		}
		if !selfClosing {
			children, cerr := p.transformRange(bodyRawStart, bodyRawEnd, tagName, &parentOptionCtx{
				kind: "multiselect", nameExpr: nameExpr, valueExpr: valExpr,
			})
			if cerr != nil {
				return "", 0, cerr
			}
			mid.WriteString(children)
		}
		closeCall := alignJetActionNewlines("{{yield multiFilterClose()}}", closeNL)
		return wrapXIf(openCall + mid.String() + closeCall), closeEnd, nil

	case "x-select":
		p.requireImport("/admin/partials/filter_controls.html")
		nameExpr := propOrDefault(props, "name", `""`)
		if _, hasID := props["id"]; !hasID {
			props["id"] = `"flt-" + ` + nameExpr
		}
		valExpr := props["value"]
		openCall := alignJetActionNewlines(buildYieldCall("selectFilterOpen", props, []string{"id", "name", "label", "ariaLabel", "searchable", "threshold"}), openNL)
		var mid strings.Builder
		if !selfClosing {
			children, cerr := p.transformRange(bodyRawStart, bodyRawEnd, tagName, &parentOptionCtx{
				kind: "select", nameExpr: nameExpr, valueExpr: valExpr,
			})
			if cerr != nil {
				return "", 0, cerr
			}
			mid.WriteString(children)
		}
		if optsExpr, hasOpts := props["options"]; hasOpts {
			selArg := valExpr
			if selArg == "" {
				selArg = `""`
			}
			fmt.Fprintf(&mid, "{{range _, __opt := filterOpts(%s, %s)}}{{yield selectFilterOpt(value=__opt.Value, label=__opt.Label, selected=__opt.Checked)}}{{end}}", optsExpr, selArg)
		}
		closeCall := alignJetActionNewlines("{{yield selectFilterClose()}}", closeNL)
		return wrapXIf(openCall + mid.String() + closeCall), closeEnd, nil

	case "x-list-filter":
		p.requireImport("/admin/partials/list_shell.html")
		var inner string
		if !selfClosing {
			inner, err = p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
			if err != nil {
				return "", 0, err
			}
		}
		openCall := alignJetActionNewlines("{{yield listFilterOpen()}}", openNL)
		closeCall := alignJetActionNewlines("{{yield listFilterClose()}}", closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-list-card":
		p.requireImport("/admin/partials/list_shell.html")
		slots, bodyStr, serr := p.extractChildSlots(bodyRawStart, bodyRawEnd, selfClosing, tagName, []string{"actions", "toolbar", "footer"})
		if serr != nil {
			return "", 0, serr
		}
		openCall := alignJetActionNewlines(slots["actions"]+buildYieldCall("listCardOpen", props, []string{"title"})+slots["toolbar"]+"{{yield listCardTools()}}{{yield listCardHeadClose()}}", openNL+countNewlinesInMap(slots, "actions", "toolbar"))
		closeCall := alignJetActionNewlines(slots["footer"]+"{{yield listCardClose()}}", closeNL+countNewlinesInMap(slots, "footer"))
		return wrapXIf(openCall + bodyStr + closeCall), closeEnd, nil

	case "x-card":
		p.requireImport("/admin/partials/card_shell.html")
		slots, bodyStr, serr := p.extractChildSlots(bodyRawStart, bodyRawEnd, selfClosing, tagName, []string{"header", "actions", "footer"})
		if serr != nil {
			return "", 0, serr
		}
		openCall := alignJetActionNewlines(slots["header"]+slots["actions"]+buildYieldCall("cardOpen", props, []string{"title", "hint"}), openNL+countNewlinesInMap(slots, "header", "actions"))
		closeCall := alignJetActionNewlines(slots["footer"]+"{{yield cardClose()}}", closeNL+countNewlinesInMap(slots, "footer"))
		return wrapXIf(openCall + bodyStr + closeCall), closeEnd, nil

	case "x-table":
		p.requireImport("/admin/partials/table_shell.html")
		slots, bodyStr, serr := p.extractChildSlots(bodyRawStart, bodyRawEnd, selfClosing, tagName, []string{"head"})
		if serr != nil {
			return "", 0, serr
		}
		headContent := unwrapSlotCapture(slots["head"])
		openCall := alignJetActionNewlines(buildYieldCall("tableOpen", props, []string{"cls", "wrapCls", "selectable", "key", "ariaLabel", "pinCheck", "pinActions"}), openNL)
		closeCall := alignJetActionNewlines("{{yield tableClose()}}", closeNL)
		return wrapXIf(openCall + headContent + "{{yield tableHeadClose()}}" + bodyStr + closeCall), closeEnd, nil

	case "x-bulk-bar":
		p.requireImport("/admin/partials/bulk_bar.html")
		if _, ok := props["count"]; !ok {
			props["count"] = `t("uiBulkSelected", "已选 {n} 项")`
		}
		var inner string
		if !selfClosing {
			inner, err = p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
			if err != nil {
				return "", 0, err
			}
		}
		openCall := alignJetActionNewlines(buildYieldCall("bulkBarOpen", props, []string{"count"}), openNL)
		closeCall := alignJetActionNewlines("{{yield bulkBarClose()}}", closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-bulk-btn":
		p.requireImport("/admin/partials/bulk_bar.html")
		call := buildYieldCall("bulkBtn", props, []string{"label", "confirm", "cls", "danger", "action", "form"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-form":
		p.requireImport("/admin/partials/form_shell.html")
		if _, ok := props["cancelLabel"]; !ok {
			props["cancelLabel"] = `t("uiActionCancel", "取消")`
		}
		if _, ok := props["saveLabel"]; !ok {
			props["saveLabel"] = `t("uiActionSave", "保存")`
		}
		var inner string
		if !selfClosing {
			inner, err = p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
			if err != nil {
				return "", 0, err
			}
		}
		openCall := alignJetActionNewlines(buildYieldCall("formOpen", props, []string{"id", "action", "next", "reload", "close", "target", "swap", "nav", "builder", "dirtyGuard", "attrs"}), openNL)
		closeCall := alignJetActionNewlines(buildYieldCall("formClose", props, []string{"cancelHref", "cancelLabel", "saveLabel", "allowed", "bare"}), closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-drawer":
		p.requireImport("/admin/partials/drawer_shell.html")
		if _, ok := props["cancelLabel"]; !ok {
			props["cancelLabel"] = `t("uiActionCancel", "取消")`
		}
		if _, ok := props["saveLabel"]; !ok {
			props["saveLabel"] = `t("uiActionSave", "保存")`
		}
		slots, bodyStr, serr := p.extractChildSlots(bodyRawStart, bodyRawEnd, selfClosing, tagName, []string{"header", "footer"})
		if serr != nil {
			return "", 0, serr
		}
		openCall := alignJetActionNewlines(slots["header"]+buildYieldCall("drawerOpen", props, []string{"id", "action", "next", "reload", "close", "target", "swap", "nav", "builder", "dirtyGuard", "attrs"}), openNL+countNewlinesInMap(slots, "header"))
		closeCall := alignJetActionNewlines(slots["footer"]+buildYieldCall("drawerClose", props, []string{"saveLabel", "cancelLabel", "allowed"}), closeNL+countNewlinesInMap(slots, "footer"))
		return wrapXIf(openCall + bodyStr + closeCall), closeEnd, nil

	case "x-field":
		p.requireImport("/admin/partials/form_field.html")
		var inner string
		if !selfClosing {
			inner, err = p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
			if err != nil {
				return "", 0, err
			}
		}
		openCall := alignJetActionNewlines(buildYieldCall("fieldOpen", props, []string{"id", "label", "required", "wide"}), openNL)
		closeCall := alignJetActionNewlines(buildYieldCall("fieldClose", props, []string{"help"}), closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-modal":
		p.requireImport("/admin/partials/modal_shell.html")
		slots, bodyStr, serr := p.extractChildSlots(bodyRawStart, bodyRawEnd, selfClosing, tagName, []string{"header", "footer", "foot"})
		if serr != nil {
			return "", 0, serr
		}
		footContent := unwrapSlotCapture(slots["foot"])
		openCall := alignJetActionNewlines(slots["header"]+buildYieldCall("modalOpen", props, []string{"id", "title", "static", "nokeyboard"}), openNL+countNewlinesInMap(slots, "header"))
		closeCall := alignJetActionNewlines(slots["footer"]+"{{yield modalFoot()}}"+footContent+"{{yield modalClose()}}", closeNL+countNewlinesInMap(slots, "footer", "foot"))
		return wrapXIf(openCall + bodyStr + closeCall), closeEnd, nil

	case "x-hold-btn":
		p.requireImport("/ui/hold_button.jet")
		if !selfClosing && innerTKey != "" {
			fallback := strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd])
			if fallback == "" {
				return "", 0, p.syntaxErr(tagStart, `<x-hold-btn t=%q> 标签体必须提供默认文案`, innerTKey)
			}
			props["label"] = fmt.Sprintf("t(%q, %q)", innerTKey, fallback)
			call := buildYieldCall("holdButton", props, []string{"label", "type", "className", "duration", "name", "value", "disabled", "ariaLabel"})
			totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
			return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil
		}
		if selfClosing || strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) == "" {
			if _, ok := props["label"]; !ok {
				props["label"] = `""`
			}
			call := buildYieldCall("holdButton", props, []string{"label", "type", "className", "duration", "name", "value", "disabled", "ariaLabel"})
			totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
			return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil
		}
		inner, err := p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
		if err != nil {
			return "", 0, err
		}
		openCall := alignJetActionNewlines(buildYieldCall("holdButtonOpen", props, []string{"type", "className", "duration", "name", "value", "disabled", "ariaLabel"}), openNL)
		closeCall := alignJetActionNewlines("{{yield holdButtonClose()}}", closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-stepper":
		p.requireImport("/ui/stepper.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-stepper> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("numberStepper", props, []string{"name", "id", "value", "min", "max", "step", "className", "inputClass", "placeholder", "ariaLabel", "decLabel", "incLabel", "disabled", "required"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-vernier":
		p.requireImport("/ui/vernier_range.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-vernier> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("vernierRange", props, []string{"name", "id", "value", "min", "max", "step", "unit", "className", "ariaLabel", "disabled"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-reset-dot":
		p.requireImport("/ui/reset_dot.jet")
		if !selfClosing && innerTKey != "" {
			fallback := strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd])
			if fallback == "" {
				return "", 0, p.syntaxErr(tagStart, `<x-reset-dot t=%q> 标签体必须提供默认文案`, innerTKey)
			}
			props["label"] = fmt.Sprintf("t(%q, %q)", innerTKey, fallback)
		} else if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-reset-dot> 不支持非 t= 的内部子内容")
		}
		call := buildYieldCall("resetDot", props, []string{"label", "dirty", "className", "ariaLabel"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-guarded-switch":
		p.requireImport("/ui/guarded_switch.jet")
		if !selfClosing && innerTKey != "" {
			fallback := strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd])
			if fallback == "" {
				return "", 0, p.syntaxErr(tagStart, `<x-guarded-switch t=%q> 标签体必须提供默认文案`, innerTKey)
			}
			props["label"] = fmt.Sprintf("t(%q, %q)", innerTKey, fallback)
		} else if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-guarded-switch> 不支持非 t= 的内部子内容")
		}
		call := buildYieldCall("guardedSwitch", props, []string{"name", "id", "label", "checked", "value", "lidLabel", "className", "disabled"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-count-ring":
		p.requireImport("/ui/count_ring.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-count-ring> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("countRing", props, []string{"forId", "max", "className", "ariaLabel"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-inline-edit":
		p.requireImport("/ui/inline_edit.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-inline-edit> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("inlineEdit", props, []string{"name", "value", "placeholder", "type", "className", "ariaLabel"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-dismiss-chip":
		p.requireImport("/ui/dismiss_chip.jet")
		if !selfClosing && innerTKey != "" {
			fallback := strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd])
			if fallback == "" {
				return "", 0, p.syntaxErr(tagStart, `<x-dismiss-chip t=%q> 标签体必须提供默认文案`, innerTKey)
			}
			props["label"] = fmt.Sprintf("t(%q, %q)", innerTKey, fallback)
		} else if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-dismiss-chip> 不支持非 t= 的内部子内容")
		}
		if _, ok := props["label"]; !ok {
			return "", 0, p.syntaxErr(tagStart, "<x-dismiss-chip> 必须提供 label、t:label 或 t=\"key\"")
		}
		call := buildYieldCall("dismissChip", props, []string{"label", "value", "undoLabel", "removeLabel", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-split-btn":
		p.requireImport("/ui/split_button.jet")
		if _, ok := props["label"]; !ok {
			props["label"] = `""`
		}
		var inner string
		if !selfClosing {
			inner, err = p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
			if err != nil {
				return "", 0, err
			}
		}
		openCall := alignJetActionNewlines(buildYieldCall("splitButtonOpen", props, []string{"label", "type", "className", "name", "value", "disabled", "toggleLabel"}), openNL)
		closeCall := alignJetActionNewlines("{{yield splitButtonClose()}}", closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-push-range":
		p.requireImport("/ui/push_range.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-push-range> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("pushRange", props, []string{"nameLow", "nameHigh", "min", "max", "step", "gap", "low", "high", "unit", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-aspect-lock":
		p.requireImport("/ui/aspect_lock.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-aspect-lock> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("aspectLock", props, []string{"nameW", "nameH", "width", "height", "locked", "presets", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-token-search":
		p.requireImport("/ui/token_search.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-token-search> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("tokenSearch", props, []string{"name", "value", "placeholder", "suggestions", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-private-val":
		p.requireImport("/ui/private_value.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-private-val> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("privateValue", props, []string{"value", "timeout", "toggleLabel", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-budget-gauge":
		p.requireImport("/ui/budget_gauge.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-budget-gauge> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("budgetGauge", props, []string{"value", "warn", "danger", "segments", "label", "sub", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-spending-donut":
		p.requireImport("/ui/spending_donut.jet")
		var inner string
		if !selfClosing {
			inner, err = p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
			if err != nil {
				return "", 0, err
			}
		}
		openCall := alignJetActionNewlines(buildYieldCall("spendingDonutOpen", props, []string{"title", "total", "className"}), openNL)
		closeCall := alignJetActionNewlines("{{yield spendingDonutClose()}}", closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-dot-bars":
		p.requireImport("/ui/dot_bars.jet")
		var inner string
		if !selfClosing {
			inner, err = p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
			if err != nil {
				return "", 0, err
			}
		}
		openCall := alignJetActionNewlines(buildYieldCall("dotBarsOpen", props, []string{"title", "unit", "className"}), openNL)
		closeCall := alignJetActionNewlines("{{yield dotBarsClose()}}", closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil

	case "x-forecast-band":
		p.requireImport("/ui/forecast_band.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-forecast-band> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("forecastBand", props, []string{"actual", "forecast", "low", "high", "label", "unit", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-scan-ring":
		p.requireImport("/ui/scan_ring.jet")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-scan-ring> 是叶子控件，不支持内部子内容")
		}
		call := buildYieldCall("scanRing", props, []string{"progress", "state", "label", "className"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	case "x-widget":
		p.requireImport("/admin/partials/widget_shell.html")
		if !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			return "", 0, p.syntaxErr(tagStart, "<x-widget> 是叶子组件，不支持内部子内容")
		}
		if _, ok := props["perm"]; ok {
			return "", 0, p.syntaxErr(tagStart, `<x-widget> 不按权限码鉴权，请省略（默认校验 src 路径）或使用 authz="/api/..." 指定权限路径`)
		}
		if _, ok := props["src"]; !ok {
			return "", 0, p.syntaxErr(tagStart, "<x-widget> 必须提供 src 或 :src 属性")
		}
		if cls, ok := props["class"]; ok && props["className"] == "" {
			props["className"] = cls
		}
		// "include" 是 Jet 保留字，widgetSlot 参数使用 includeSel。
		if inc, ok := props["include"]; ok && props["includeSel"] == "" {
			props["includeSel"] = inc
		}
		if rawLines, ok := props["lines"]; ok {
			nlCount := countLeadingNewlines(rawLines)
			trimmed := strings.TrimLeft(rawLines, "\n")
			if unquoted, uerr := strconv.Unquote(trimmed); uerr == nil {
				if n, nerr := strconv.Atoi(strings.TrimSpace(unquoted)); nerr == nil {
					props["lines"] = strings.Repeat("\n", nlCount) + strconv.Itoa(n)
				}
			}
		}
		if _, ok := props["retryLabel"]; !ok {
			props["retryLabel"] = `t("wbEditorRetry", "重试")`
		}
		call := buildYieldCall("widgetSlot", props, []string{"src", "id", "trigger", "swap", "lines", "includeSel", "className", "retryLabel", "authz"})
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil

	default:
		return "", 0, p.syntaxErr(tagStart, "未知的内置组件标签 <%s>", tagName)
	}
}

// extractChildSlots 提取 `<x-...>` 直接子级的 `<x-slot:name>...</x-slot:name>`，其余内容按正文递归转换。
func (p *sugarParser) extractChildSlots(start, end int, selfClosing bool, parentTag string, allowedSlots []string) (map[string]string, string, error) {
	slots := make(map[string]string, len(allowedSlots))
	if selfClosing || start >= end {
		return slots, "", nil
	}
	allowSet := make(map[string]bool, len(allowedSlots))
	for _, s := range allowedSlots {
		allowSet[s] = true
	}

	var body strings.Builder
	i := start
	for i < end {
		if strings.HasPrefix(p.src[i:], "{*") {
			closeIdx := strings.Index(p.src[i+2:], "*}")
			if closeIdx < 0 {
				rest, err := p.transformRange(i, end, parentTag, nil)
				body.WriteString(rest)
				return slots, body.String(), err
			}
			next := i + 2 + closeIdx + 2
			body.WriteString(p.src[i:next])
			i = next
			continue
		}
		if strings.HasPrefix(p.src[i:], "{{") {
			next := skipJetAction(p.src, i)
			body.WriteString(p.src[i:next])
			i = next
			continue
		}
		if strings.HasPrefix(p.src[i:], "<!--") {
			closeIdx := strings.Index(p.src[i+4:], "-->")
			if closeIdx < 0 {
				body.WriteString(p.src[i:end])
				return slots, body.String(), nil
			}
			next := i + 4 + closeIdx + 3
			body.WriteString(p.src[i:next])
			i = next
			continue
		}

		if strings.HasPrefix(p.src[i:], "<x-slot:") {
			slotTag, slotAttrs, slotSelfClose, slotOpenEnd, ok, err := p.scanOpenTag(i, end)
			if err != nil {
				return nil, "", err
			}
			if ok {
				slotName := strings.TrimPrefix(slotTag, "x-slot:")
				if !allowSet[slotName] {
					return nil, "", p.syntaxErr(i, "<%s> 不支持具名插槽 %q（支持：%s）", parentTag, slotName, strings.Join(allowedSlots, ", "))
				}
				_, slotXIf, _, perr := p.extractComponentProps(i, slotAttrs)
				if perr != nil {
					return nil, "", perr
				}
				if slotSelfClose {
					i = slotOpenEnd
					continue
				}
				slotBodyEnd, slotCloseEnd, found := p.findMatchingElementEnd(slotOpenEnd, end, slotTag)
				if !found {
					return nil, "", p.syntaxErr(i, "<%s> 缺少闭合标签 </%s>", slotTag, slotTag)
				}
				slotInner, terr := p.transformRange(slotOpenEnd, slotBodyEnd, slotTag, nil)
				if terr != nil {
					return nil, "", terr
				}
				openNL := strings.Repeat("\n", strings.Count(p.src[i:slotOpenEnd], "\n"))
				closeNL := strings.Repeat("\n", strings.Count(p.src[slotBodyEnd:slotCloseEnd], "\n"))
				captured := fmt.Sprintf("{{slotOpen(%q)}}%s%s%s{{slotClose()}}", slotName, openNL, slotInner, closeNL)
				if slotXIf != "" {
					captured = fmt.Sprintf("{{if (%s)}}%s{{end}}", slotXIf, captured)
				}
				slots[slotName] += captured
				i = slotCloseEnd
				continue
			}
		}

		// 若遇到嵌套的其他元素，整块找到其闭合边界交由 transformRange 处理，避免把孙级 <x-slot:...> 误判为当前组件插槽
		if p.src[i] == '<' && (i+1 < end && p.src[i+1] != '/') {
			childTag, _, childSelf, childOpenEnd, ok, err := p.scanOpenTag(i, end)
			if err != nil {
				return nil, "", err
			}
			if ok {
				lowerChild := strings.ToLower(childTag)
				if childSelf || htmlVoidElements[lowerChild] {
					seg, terr := p.transformRange(i, childOpenEnd, parentTag, nil)
					if terr != nil {
						return nil, "", terr
					}
					body.WriteString(seg)
					i = childOpenEnd
					continue
				}
				_, childCloseEnd, found := p.findMatchingElementEnd(childOpenEnd, end, lowerChild)
				if strings.HasPrefix(childTag, "x-") {
					_, childCloseEnd, found = p.findMatchingElementEnd(childOpenEnd, end, childTag)
				}
				if found {
					seg, terr := p.transformRange(i, childCloseEnd, parentTag, nil)
					if terr != nil {
						return nil, "", terr
					}
					body.WriteString(seg)
					i = childCloseEnd
					continue
				}
			}
		}

		nextStop := i + 1
		for nextStop < end && p.src[nextStop] != '<' && p.src[nextStop] != '{' {
			nextStop++
		}
		seg, terr := p.transformRange(i, nextStop, parentTag, nil)
		if terr != nil {
			return nil, "", terr
		}
		body.WriteString(seg)
		i = nextStop
	}
	return slots, body.String(), nil
}

func unwrapSlotCapture(captured string) string {
	if captured == "" {
		return ""
	}
	start := strings.Index(captured, "}}")
	end := strings.LastIndex(captured, "{{slotClose()}}")
	if start >= 0 && end >= start+2 && strings.HasPrefix(captured, "{{slotOpen(") {
		return captured[start+2 : end]
	}
	return captured
}

func countNewlinesInMap(m map[string]string, keys ...string) int {
	n := 0
	for _, k := range keys {
		n += strings.Count(m[k], "\n")
	}
	return n
}

func buildYieldCall(blockName string, props map[string]string, allowedOrder []string) string {
	var args []string
	for _, key := range allowedOrder {
		if val, ok := props[key]; ok {
			// 把属性前附带的换行放到参数分隔后，既合法又保持原文件行号映射
			nlCount := countLeadingNewlines(val)
			cleanExpr := strings.TrimLeft(val, "\n")
			prefix := strings.Repeat("\n", nlCount)
			args = append(args, fmt.Sprintf("%s%s=%s", prefix, key, cleanExpr))
		}
	}
	return fmt.Sprintf("{{yield %s(%s)}}", blockName, strings.Join(args, ", "))
}

func countLeadingNewlines(s string) int {
	n := 0
	for i := 0; i < len(s) && s[i] == '\n'; i++ {
		n++
	}
	return n
}

func propOrDefault(props map[string]string, key, def string) string {
	if v, ok := props[key]; ok {
		return strings.TrimLeft(v, "\n")
	}
	return def
}

func splitTranslationSpec(spec string) (key, fallback string, err error) {
	idx := strings.IndexByte(spec, '|')
	if idx < 0 {
		return "", "", fmt.Errorf(`格式错误 %q：应为 "词条key|默认文案"`, spec)
	}
	key = strings.TrimSpace(spec[:idx])
	fallback = spec[idx+1:]
	if key == "" {
		return "", "", fmt.Errorf(`词条 key 不能为空（%q）`, spec)
	}
	if strings.TrimSpace(fallback) == "" {
		return "", "", fmt.Errorf(`默认兜底文案不能为空（%q）`, spec)
	}
	return key, fallback, nil
}

func kebabToCamel(s string) string {
	if !strings.Contains(s, "-") {
		return s
	}
	parts := strings.Split(s, "-")
	var b strings.Builder
	b.WriteString(parts[0])
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		b.WriteByte(strings.ToUpper(part[:1])[0])
		b.WriteString(part[1:])
	}
	return b.String()
}

// injectAutoImports 将自动收集到的 partial 路径（按字典序确定性排列）无换行注入到 `{{extends ...}}` 紧后方或模板首字节，
// 确保整份文件的物理行号零偏移。
func injectAutoImports(src string, needed map[string]struct{}) string {
	paths := make([]string, 0, len(needed))
	for p := range needed {
		base := p[strings.LastIndex(p, "/")+1:]
		// 若原模板已手工写了同一 partial 的 import，则不重复注入
		if strings.Contains(src, base+`"`) && strings.Contains(src, "import") {
			continue
		}
		paths = append(paths, p)
	}
	if len(paths) == 0 {
		return src
	}
	sort.Strings(paths)
	var imp strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&imp, "{{import %q}}", p)
	}
	insertAt := findAfterExtendsOffset(src)
	return src[:insertAt] + imp.String() + src[insertAt:]
}

func findAfterExtendsOffset(src string) int {
	i := 0
	for i < len(src) {
		if src[i] == ' ' || src[i] == '\t' || src[i] == '\r' || src[i] == '\n' {
			i++
			continue
		}
		if strings.HasPrefix(src[i:], "{*") {
			end := strings.Index(src[i+2:], "*}")
			if end < 0 {
				return 0
			}
			i += 2 + end + 2
			continue
		}
		if strings.HasPrefix(src[i:], "{{") {
			actEnd := skipJetAction(src, i)
			inner := strings.TrimSpace(src[i+2 : actEnd-2])
			if strings.HasPrefix(inner, "extends ") || strings.HasPrefix(inner, "extends\t") || strings.HasPrefix(inner, `extends"`) {
				return actEnd
			}
			return i
		}
		return i
	}
	return 0
}

// scanOpenTag 扫描从 pos 开始的 HTML / `<x-...>` 开标签，正确跳过引号内的 `>` 以及属性值中的 `{{ ... }}`。
func (p *sugarParser) scanOpenTag(pos, limit int) (tagName string, attrs []parsedAttr, selfClosing bool, endPos int, ok bool, err error) {
	if pos+1 >= limit || p.src[pos] != '<' {
		return "", nil, false, 0, false, nil
	}
	c1 := p.src[pos+1]
	if !isTagNameStart(c1) {
		return "", nil, false, 0, false, nil
	}
	i := pos + 1
	for i < limit && isTagNameChar(p.src[i]) {
		i++
	}
	tagName = p.src[pos+1 : i]

	for i < limit {
		wsStart := i
		for i < limit && isHTMLSpace(p.src[i]) {
			i++
		}
		if i >= limit {
			return "", nil, false, 0, false, nil
		}
		if p.src[i] == '>' {
			return tagName, attrs, false, i + 1, true, nil
		}
		if p.src[i] == '/' && i+1 < limit && p.src[i+1] == '>' {
			return tagName, attrs, true, i + 2, true, nil
		}
		// 若标签属性中穿插原生 Jet 动作 {{ ... }}，把该动作吸收为透传原始属性段
		if strings.HasPrefix(p.src[i:], "{{") {
			actEnd := skipJetAction(p.src, i)
			attrs = append(attrs, parsedAttr{
				rawName: "",
				rawText: p.src[wsStart:actEnd],
				line:    p.lineAt(i),
			})
			i = actEnd
			continue
		}
		if !isAttrNameChar(p.src[i]) {
			return "", nil, false, 0, false, nil
		}
		nameStart := i
		attrLine := p.lineAt(nameStart)
		for i < limit && isAttrNameChar(p.src[i]) {
			i++
		}
		attrName := p.src[nameStart:i]
		j := i
		for j < limit && (p.src[j] == ' ' || p.src[j] == '\t') {
			j++
		}
		if j < limit && p.src[j] == '=' {
			j++
			for j < limit && (p.src[j] == ' ' || p.src[j] == '\t') {
				j++
			}
			if j >= limit {
				return "", nil, false, 0, false, nil
			}
			if p.src[j] == '"' || p.src[j] == '\'' {
				q := p.src[j]
				valStart := j + 1
				k := valStart
				for k < limit {
					if strings.HasPrefix(p.src[k:], "{{") && !strings.HasPrefix(attrName, ":") {
						k = skipJetAction(p.src, k)
						continue
					}
					if p.src[k] == q {
						break
					}
					k++
				}
				if k >= limit {
					if strings.HasPrefix(tagName, "x-") || strings.HasPrefix(attrName, ":") || strings.HasPrefix(attrName, "t:") {
						return "", nil, false, 0, false, p.syntaxErr(nameStart, "属性 %s 的引号未闭合", attrName)
					}
					return "", nil, false, 0, false, nil
				}
				val := p.src[valStart:k]
				endAttr := k + 1
				attrs = append(attrs, parsedAttr{
					rawName:  attrName,
					rawValue: val,
					hasValue: true,
					quote:    q,
					line:     attrLine,
					rawText:  p.src[wsStart:endAttr],
				})
				i = endAttr
				continue
			}
			// 无引号属性值
			valStart := j
			for j < limit && !isHTMLSpace(p.src[j]) && p.src[j] != '>' && !(p.src[j] == '/' && j+1 < limit && p.src[j+1] == '>') {
				j++
			}
			attrs = append(attrs, parsedAttr{
				rawName:  attrName,
				rawValue: p.src[valStart:j],
				hasValue: true,
				line:     attrLine,
				rawText:  p.src[wsStart:j],
			})
			i = j
			continue
		}
		// 布尔裸属性
		attrs = append(attrs, parsedAttr{
			rawName:  attrName,
			hasValue: false,
			line:     attrLine,
			rawText:  p.src[wsStart:i],
		})
	}
	return "", nil, false, 0, false, nil
}

func scanCloseTag(src string, pos, limit int) (tagName string, endPos int, ok bool) {
	if pos+3 >= limit || src[pos] != '<' || src[pos+1] != '/' {
		return "", 0, false
	}
	i := pos + 2
	if !isTagNameStart(src[i]) {
		return "", 0, false
	}
	for i < limit && isTagNameChar(src[i]) {
		i++
	}
	tagName = src[pos+2 : i]
	for i < limit && isHTMLSpace(src[i]) {
		i++
	}
	if i < limit && src[i] == '>' {
		return tagName, i + 1, true
	}
	return "", 0, false
}

// findMatchingElementEnd 查找与 targetTag 配对的闭合标签位置（处理同名标签嵌套）。
func (p *sugarParser) findMatchingElementEnd(start, limit int, targetTag string) (bodyEnd, closeEnd int, found bool) {
	isX := strings.HasPrefix(targetTag, "x-")
	depth := 1
	i := start
	for i < limit {
		if strings.HasPrefix(p.src[i:], "{*") {
			c := strings.Index(p.src[i+2:], "*}")
			if c < 0 {
				return 0, 0, false
			}
			i += 2 + c + 2
			continue
		}
		if strings.HasPrefix(p.src[i:], "{{") {
			i = skipJetAction(p.src, i)
			continue
		}
		if strings.HasPrefix(p.src[i:], "<!--") {
			c := strings.Index(p.src[i+4:], "-->")
			if c < 0 {
				return 0, 0, false
			}
			i += 4 + c + 3
			continue
		}
		if p.src[i] != '<' {
			i++
			continue
		}
		if i+2 < limit && p.src[i+1] == '/' {
			cName, cEnd, ok := scanCloseTag(p.src, i, limit)
			if ok {
				matchName := cName
				if !isX {
					matchName = strings.ToLower(cName)
				}
				if matchName == targetTag {
					depth--
					if depth == 0 {
						return i, cEnd, true
					}
				}
				i = cEnd
				continue
			}
		}
		oName, _, oSelf, oEnd, ok, err := p.scanOpenTag(i, limit)
		if err == nil && ok {
			matchName := oName
			if !isX {
				matchName = strings.ToLower(oName)
			}
			if matchName == targetTag && !oSelf && !htmlVoidElements[strings.ToLower(oName)] {
				depth++
			}
			i = oEnd
			continue
		}
		i++
	}
	return 0, 0, false
}

func skipJetAction(src string, start int) int {
	i := start + 2
	var quote byte
	for i < len(src) {
		c := src[i]
		if quote != 0 {
			if c == '\\' && quote != '`' {
				i += 2
				continue
			}
			if c == quote {
				quote = 0
			}
			i++
			continue
		}
		if c == '"' || c == '\'' || c == '`' {
			quote = c
			i++
			continue
		}
		if strings.HasPrefix(src[i:], "}}") {
			return i + 2
		}
		i++
	}
	return len(src)
}

func alignJetActionNewlines(code string, targetNL int) string {
	cur := strings.Count(code, "\n")
	if cur >= targetNL {
		return code
	}
	diff := targetNL - cur
	// 把缺失的换行塞进最后一个 `}}` 内部末尾，既不向 HTML 输出额外换行字符，又严格对齐原文件行号
	last := strings.LastIndex(code, "}}")
	if last >= 0 {
		return code[:last] + strings.Repeat("\n", diff) + code[last:]
	}
	return code + strings.Repeat("\n", diff)
}

func alignNewlineCount(code string, targetNL int) string {
	cur := strings.Count(code, "\n")
	if cur >= targetNL {
		return code
	}
	diff := targetNL - cur
	lastGT := strings.LastIndexByte(code, '>')
	if lastGT >= 0 {
		return code[:lastGT] + strings.Repeat("\n", diff) + code[lastGT:]
	}
	return code + strings.Repeat("\n", diff)
}

func preserveNewlinesOnly(s string) string {
	n := strings.Count(s, "\n")
	if n == 0 {
		return ""
	}
	return strings.Repeat("\n", n)
}

func leadingSpaceOrNewlines(rawText, attrName string) string {
	idx := strings.Index(rawText, attrName)
	if idx <= 0 {
		return " "
	}
	prefix := rawText[:idx]
	if strings.Contains(prefix, "\n") {
		return prefix
	}
	return " "
}

func isTagNameStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isTagNameChar(b byte) bool {
	return isTagNameStart(b) || (b >= '0' && b <= '9') || b == '-' || b == ':' || b == '_'
}

func isAttrNameChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '-' || b == ':' || b == '_' || b == '.'
}

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
