package engine

import (
	"fmt"
	"html"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ExpandSugar 在模板编译期将声明式标签与属性语法糖展开为标准 Jet 模板源码：
//
//  1. 原生元素上的组件指令、`<x-组件名 ...>` 与 `<template x-slot="插槽名">...</template>`：严格按 reg 中的组件契约校验属性、
//     别名冲突、必填项与插槽，展开为受控的 block/yield 与块级插槽捕获，并按加载器路径语义自动补齐 import；
//  2. `:attr="expr"` 动态属性绑定：URL 属性（`:href` / `:src` / `:action` / `:formaction`）自动包裹 `safeURL((expr))`，
//     布尔属性按条件输出属性名，其余属性输出 `attr="{{ expr }}"`；
//  3. `t="key"` 与 `t:attr="key|兜底"` 原生取词糖；
//  4. `x-for`、`x-if` 与注册的守卫指令按顺序包裹元素。
//
// reg 可为 nil：此时仍处理通用 HTML 属性语法糖，任何 `<x-*>` 组件标签都会报错。
// 展开严格保持与原模板 1:1 的换行数（`\n`），保证后续词法/语法报错与 `Diagnose` 源码定位行号完全精准。
func ExpandSugar(templateName, src string, reg *SugarRegistry) (string, error) {
	return expandSugarWith(templateName, src, reg, nil, nil)
}

func expandSugarWith(templateName, src string, reg *SugarRegistry, exts []string, exists func(string) bool) (string, error) {
	if !strings.Contains(src, "<") {
		return src, nil
	}
	p := &sugarParser{
		name:    templateName,
		src:     src,
		reg:     reg,
		exts:    exts,
		imports: make(map[string]struct{}),
	}
	body, err := p.transformRange(0, len(src), "", nil)
	if err != nil {
		return "", err
	}
	if len(p.imports) == 0 {
		return body, nil
	}
	return injectAutoImports(templateName, body, p.imports, exts, exists), nil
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
	"data-drawer-src": true, "data-read-src": true, "hx-get": true, "hx-post": true, "hx-put": true, "hx-patch": true, "hx-delete": true,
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
	kind      string // segmented、multiselect、select、links 或原生 native
	urlExpr   string
	roleExpr  string
	nameExpr  string
	valueExpr string
}

type sugarParser struct {
	scope   *SugarComponent
	name    string
	src     string
	reg     *SugarRegistry
	exts    []string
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

func (p *sugarParser) lineErr(line int, format string, args ...any) error {
	return newParseError(p.name, line, fmt.Errorf(format, args...))
}

func (p *sugarParser) requireImport(partialPath string) {
	p.imports[partialPath] = struct{}{}
}

func (p *sugarParser) transformRange(start, end int, stopCloseTag string, optCtx *parentOptionCtx) (string, error) {
	return p.transformElements(start, end, stopCloseTag, optCtx, -1)
}

// branchAttr 仅指向直接分支首标签上已被 x-switch 消费的属性。其余属性仍走原生元素和组件的完整检查。
func (p *sugarParser) transformElements(start, end int, stopCloseTag string, optCtx *parentOptionCtx, branchAttr int) (string, error) {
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

		branch := i == start && branchAttr >= 0
		if branch {
			attrs = slices.Delete(attrs, branchAttr, branchAttr+1)
		}
		lowerTag := strings.ToLower(tagName)
		if lowerTag == "template" && len(attrs) == 1 && attrs[0].rawName == "x-switch" {
			rendered, next, err := p.expandSwitch(i, openEnd, end, attrs[0], selfClosing, optCtx)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = next
			continue
		}
		if optCtx != nil && optCtx.kind == "links" {
			if lowerTag != "a" {
				return "", p.syntaxErr(i, "筛选链接组只接受直接子项 <a value=...>")
			}
			// 独立 href 链接保留原生属性。与 value 同时声明时仍由筛选项校验拒绝。
			var hasHref, hasValue bool
			for _, attr := range attrs {
				switch strings.TrimPrefix(attr.rawName, ":") {
				case "href":
					hasHref = true
				case "value":
					hasValue = true
				}
			}
			var rendered string
			var next int
			var err error
			if hasHref && !hasValue {
				rendered, next, err = p.expandHTMLSugarElement(i, openEnd, end, tagName, lowerTag, attrs, selfClosing, nil, true)
			} else {
				rendered, next, err = p.expandBoundOption(i, openEnd, end, attrs, selfClosing, optCtx)
			}
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = next
			continue
		}
		// 只接管显式标记的原生元素。未标记的表单和控件保留浏览器行为。
		var native, wrapper *compiledSugarComponent
		for _, a := range attrs {
			name := strings.TrimPrefix(strings.TrimPrefix(a.rawName, "t:"), ":")
			if len(name) < 2 || !strings.EqualFold(name[:2], "x-") {
				continue
			}
			switch name {
			case "x-switch":
				return "", p.lineErr(a.line, `%s 必须单独用于 <template x-switch="表达式">`, a.rawName)
			case "x-case", "x-default":
				return "", p.lineErr(a.line, "%s 只能用于 x-switch 的直接子级", a.rawName)
			case "x-slot":
				return "", p.lineErr(a.line, "具名插槽必须是组件直接子级的 <template x-slot=\"名称\">")
			}
			if name != a.rawName || lowerTag == "script" || lowerTag == "style" {
				return "", p.lineErr(a.line, "<%s> 不支持指令 %s", tagName, a.rawName)
			}
			if name == "x-if" || name == "x-for" || (p.reg != nil && p.reg.directives[name].Compile != nil) {
				continue
			}
			c, ok := p.reg.lookupCompiled(name)
			if !ok {
				return "", p.lineErr(a.line, "<%s> 未注册指令 %s", tagName, name)
			}
			if len(c.variants) > 0 {
				c, err = p.selectVariant(c, attrs)
				if err != nil {
					return "", err
				}
			}
			if len(c.spec.WrapElements) > 0 {
				if wrapper != nil || a.hasValue || !slices.Contains(c.spec.WrapElements, lowerTag) {
					return "", p.lineErr(a.line, "<%s> 不能使用 %s，需要唯一的原生容器指令", tagName, a.rawName)
				}
				wrapper = c
				continue
			}
			if c.spec.Element == "" {
				return "", p.lineErr(a.line, "<%s> 不能将组件 <%s> 用作属性", tagName, name)
			}
			if native != nil || a.hasValue || c.spec.Element != lowerTag {
				return "", p.lineErr(a.line, "<%s> 不能使用 %s，需要唯一的 <%s %s> 布尔指令", tagName, a.rawName, c.spec.Element, a.rawName)
			}
			native = c
		}
		// 脚本只展开开标签的 :src，正文即使包含 HTML 示例也不能按元素指令编译。
		if lowerTag == "script" || lowerTag == "style" {
			open := p.src[i:openEnd]
			if lowerTag == "script" && slices.ContainsFunc(attrs, func(a parsedAttr) bool { return a.rawName == ":src" }) {
				for _, a := range attrs {
					if a.rawName != ":src" && p.attrsHaveSugar([]parsedAttr{a}) {
						return "", p.lineErr(a.line, "<script> 仅支持 :src 绑定")
					}
				}
				open, _, err = p.expandHTMLSugarElement(i, openEnd, end, tagName, lowerTag, attrs, selfClosing, nil, false)
				if err != nil {
					return "", err
				}
			}
			out.WriteString(open)
			i = openEnd
			if !selfClosing {
				_, closeEnd, found := p.findMatchingElementEnd(openEnd, end, lowerTag)
				if !found {
					closeEnd = end
				}
				out.WriteString(p.src[openEnd:closeEnd])
				i = closeEnd
			}
			continue
		}

		if native != nil || wrapper != nil {
			component := native
			var inner *compiledSugarComponent
			if wrapper != nil {
				component, inner = wrapper, native
			}
			rendered, nextPos, err := p.expandComponentElement(i, openEnd, end, tagName, attrs, selfClosing, component, inner)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = nextPos
			continue
		}

		// 处理独立组件标签。
		if strings.HasPrefix(tagName, "x-") {
			rendered, nextPos, err := p.expandComponentElement(i, openEnd, end, tagName, attrs, selfClosing, nil, nil)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = nextPos
			continue
		}

		// 处理绑定选项容器内部的 <option> 子项自动展开
		if lowerTag == "option" && optCtx != nil && optCtx.kind == "native" {
			rendered, next, err := p.expandHTMLSugarElement(i, openEnd, end, tagName, lowerTag, attrs, selfClosing, optCtx, true)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = next
			continue
		}
		if lowerTag == "option" && optCtx != nil {
			rendered, nextPos, err := p.expandBoundOption(i, openEnd, end, attrs, selfClosing, optCtx)
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = nextPos
			continue
		}

		// 同名原生宿主截断最近组件作用域，内部指令不能借用外层绑定。
		if p.scope != nil && p.scope.Element == lowerTag {
			outer := p.scope
			p.scope = nil
			rendered, next, err := p.expandHTMLSugarElement(i, openEnd, end, tagName, lowerTag, attrs, selfClosing, optCtx, true)
			p.scope = outer
			if err != nil {
				return "", err
			}
			out.WriteString(rendered)
			i = next
			continue
		}
		// 普通 HTML 标签：检查是否携带 x-if / t / t:* / :attr 语法糖
		if !branch && !p.attrsHaveSugar(attrs) {
			// 静态 HTML 不经属性展开。只检查同一段，避免把 Jet 条件分支当成同时生效。
			start := 0
			for j, a := range attrs {
				if a.rawName == "" {
					start = j + 1
					continue
				}
				for _, prev := range attrs[start:j] {
					if strings.EqualFold(prev.rawName, a.rawName) {
						return "", p.lineErr(a.line, "<%s> 属性 %s 与 %s 重复", tagName, a.rawName, prev.rawName)
					}
				}
			}
			out.WriteString(p.src[i:openEnd])
			i = openEnd
			continue
		}
		rendered, nextPos, err := p.expandHTMLSugarElement(i, openEnd, end, tagName, lowerTag, attrs, selfClosing, optCtx, false)
		if err != nil {
			return "", err
		}
		out.WriteString(rendered)
		i = nextPos
	}
	return out.String(), nil
}

func (p *sugarParser) attrsHaveSugar(attrs []parsedAttr) bool {
	for _, a := range attrs {
		if a.rawName == "x-for" || (p.reg != nil && p.reg.directives[a.rawName].Compile != nil) || a.rawName == "x-if" || a.rawName == "t" || strings.HasPrefix(a.rawName, "t:") || strings.HasPrefix(a.rawName, ":") {
			return true
		}
	}
	return false
}

// bodyTranslation 只接受纯文本兜底。调用处负责报错位置和原文换行。
func bodyTranslation(key, raw string) (string, error) {
	fallback := strings.TrimSpace(raw)
	if fallback == "" {
		return "", fmt.Errorf("标签体内必须提供非空默认兜底文案")
	}
	if strings.Contains(fallback, "<") || strings.Contains(fallback, "{{") {
		return "", fmt.Errorf("标签体内只允许纯文本默认兜底文案，不可嵌套子标签或模板表达式")
	}
	return fmt.Sprintf("t(%q, %q)", key, fallback), nil
}

// expandHTMLSugarElement 展开带 `x-if`、`t="key"`、`t:attr="key|兜底"` 或 `:attr="expr"` 的普通 HTML 元素。
// 对普通 HTML 属性不做白名单限制，但严格拦截重复/冲突的同名属性（静态与动态、静态与 t:、重复 x-if/t）。
func (p *sugarParser) expandHTMLSugarElement(tagStart, openEnd, limit int, tagName, lowerTag string, attrs []parsedAttr, selfClosing bool, optCtx *parentOptionCtx, whole bool) (string, int, error) {
	sc, attrs, scopeErr := p.elementScope(tagName, attrs)
	if scopeErr != nil {
		return "", 0, scopeErr
	}
	var xIfExpr string
	var hasXIf bool
	var innerTKey string
	var innerTLine int
	var hasInnerT bool
	var attrBuf strings.Builder
	var selectExpr, optionExpr, prefix, suffix string
	nativeOption := optCtx != nil && optCtx.kind == "native" && lowerTag == "option"
	if lowerTag == "select" {
		optCtx = nil
	}

	seenAttr := make(map[string]string, len(attrs))
	claimAttr := func(canon, rawName string, line int) error {
		if prev, dup := seenAttr[canon]; dup {
			return p.lineErr(line, "<%s> 属性 %s 与 %s 重复或冲突", tagName, rawName, prev)
		}
		seenAttr[canon] = rawName
		return nil
	}

	for _, a := range attrs {
		if a.rawName == "" {
			attrBuf.WriteString(a.rawText)
			continue
		}
		if nativeOption {
			switch strings.ToLower(a.rawName) {
			case "selected", ":selected", "t:selected":
				return "", 0, p.lineErr(a.line, "<select :value> 的选项不能重复声明 selected")
			case "value":
				if !a.hasValue || strings.Contains(a.rawValue, "{{") {
					return "", 0, p.lineErr(a.line, "请显式声明 option value 或 :value")
				}
				optionExpr = strconv.Quote(html.UnescapeString(a.rawValue))
			}
		}
		leadingNL := preserveNewlinesOnly(a.rawText[:strings.Index(a.rawText, a.rawName)])
		switch {
		case a.rawName == "x-if":
			if hasXIf {
				return "", 0, p.lineErr(a.line, "<%s> 重复声明 x-if 属性", tagName)
			}
			if !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return "", 0, p.lineErr(a.line, "<%s> x-if 属性必须提供非空条件表达式", tagName)
			}
			hasXIf = true
			xIfExpr = a.rawValue
			attrBuf.WriteString(leadingNL)
		case a.rawName == "t":
			if hasInnerT {
				return "", 0, p.lineErr(a.line, "<%s> 重复声明 t 属性", tagName)
			}
			if !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return "", 0, p.lineErr(a.line, `<%s> t="key" 属性必须提供非空词条 key`, tagName)
			}
			hasInnerT = true
			innerTKey = strings.TrimSpace(a.rawValue)
			innerTLine = a.line
			attrBuf.WriteString(leadingNL)
		case strings.HasPrefix(a.rawName, "t:"):
			targetAttr := a.rawName[2:]
			if targetAttr == "" {
				return "", 0, p.lineErr(a.line, "<%s> 取词属性 %s 缺少目标属性名", tagName, a.rawName)
			}
			if htmlBoolAttrs[strings.ToLower(targetAttr)] {
				return "", 0, p.lineErr(a.line, "<%s> 布尔属性 %s 不支持取词", tagName, a.rawName)
			}
			if !a.hasValue {
				return "", 0, p.lineErr(a.line, "<%s> %s 必须提供 \"词条key|默认文案\"", tagName, a.rawName)
			}
			if err := claimAttr(strings.ToLower(targetAttr), a.rawName, a.line); err != nil {
				return "", 0, err
			}
			key, fallback, err := splitTranslationSpec(a.rawValue)
			if err != nil {
				return "", 0, p.lineErr(a.line, "<%s> %s %v", tagName, a.rawName, err)
			}
			space := leadingSpaceOrNewlines(a.rawText, a.rawName)
			fmt.Fprintf(&attrBuf, `%s%s="{{ t(%q, %q) }}"`, space, targetAttr, key, fallback)
		case strings.HasPrefix(a.rawName, ":"):
			targetAttr := a.rawName[1:]
			if targetAttr == "" || !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return "", 0, p.lineErr(a.line, "<%s> 动态属性 %s 必须提供非空表达式", tagName, a.rawName)
			}
			if err := claimAttr(strings.ToLower(targetAttr), a.rawName, a.line); err != nil {
				return "", 0, err
			}
			space := leadingSpaceOrNewlines(a.rawText, a.rawName)
			lowerAttr := strings.ToLower(targetAttr)
			switch {
			case lowerTag == "select" && lowerAttr == "value":
				selectExpr = a.rawValue
				whole = true
			case nativeOption && lowerAttr == "value":
				prefix, suffix = "{{if __optionValue := ("+a.rawValue+"); true}}", "{{end}}"
				optionExpr = "__optionValue"
				fmt.Fprintf(&attrBuf, `%svalue="{{ __optionValue }}"`, space)
			case htmlSafeURLAttrs[lowerAttr]:
				fmt.Fprintf(&attrBuf, `%s%s="{{ safeURL((%s)) }}"`, space, targetAttr, a.rawValue)
			case htmlBoolAttrs[lowerAttr]:
				fmt.Fprintf(&attrBuf, `%s{{if (%s)}} %s{{end}}`, preserveNewlinesOnly(space), a.rawValue, targetAttr)
			default:
				fmt.Fprintf(&attrBuf, `%s%s="{{ %s }}"`, space, targetAttr, a.rawValue)
			}
		default:
			if err := claimAttr(strings.ToLower(a.rawName), a.rawName, a.line); err != nil {
				return "", 0, err
			}
			attrBuf.WriteString(a.rawText)
		}
	}

	// 选中值先于子项循环求值。动态选项值每行只算一次，原生属性和正文照常展开。
	if selectExpr != "" {
		if selfClosing || hasInnerT {
			return "", 0, p.syntaxErr(tagStart, "<select :value> 需要选项正文")
		}
		prefix, suffix = "{{if __selectValue := ("+selectExpr+"); true}}", "{{end}}"
		optCtx = &parentOptionCtx{kind: "native", valueExpr: "__selectValue"}
	}
	if nativeOption {
		if optionExpr == "" || selfClosing {
			return "", 0, p.syntaxErr(tagStart, "<select :value> 需要完整的 <option value=...> 或 <option :value=...>")
		}
		fmt.Fprintf(&attrBuf, "{{if optMatch(%s, %s)}} selected{{end}}", optCtx.valueExpr, optionExpr)
		optCtx = nil
	}
	isVoid := selfClosing || htmlVoidElements[lowerTag]
	if isVoid && hasInnerT {
		return "", 0, p.lineErr(innerTLine, `<%s t=%q> 自闭合或空元素不能使用标签体取词，请改用 t:属性="key|兜底"`, tagName, innerTKey)
	}

	closeBracket := ">"
	if selfClosing {
		closeBracket = " />"
	}
	openTagOrig := p.src[tagStart:openEnd]
	builtOpen := "<" + tagName + attrBuf.String() + closeBracket
	builtOpen = alignNewlineCount(prefix+builtOpen, strings.Count(openTagOrig, "\n"))

	if isVoid && sc.guard.BodyBlock != "" {
		return "", 0, p.syntaxErr(tagStart, "<%s> 需要正文", tagName)
	}
	if isVoid || (!whole && !hasXIf && !hasInnerT && sc.loop == "" && sc.guard.Condition == "") {
		return sc.wrap(builtOpen, xIfExpr), openEnd, nil
	}
	bodyEnd, closeEnd, found := p.findMatchingElementEnd(openEnd, limit, lowerTag)
	if !found {
		return "", 0, p.syntaxErr(tagStart, "<%s> 缺少对应的闭合标签 </%s>", tagName, tagName)
	}
	rawBody := p.src[openEnd:bodyEnd]
	rawClose := p.src[bodyEnd:closeEnd]

	var innerRendered string
	if sc.guard.BodyBlock != "" {
		if hasInnerT || strings.TrimSpace(rawBody) != "" {
			return "", 0, p.syntaxErr(tagStart, "<%s> 指令已提供正文，不可重复指定", tagName)
		}
		innerRendered = "{{yield " + sc.guard.BodyBlock + "(" + sc.guard.BodyArg + ")}}" + preserveNewlinesOnly(rawBody)
	} else if hasInnerT {
		expr, err := bodyTranslation(innerTKey, rawBody)
		if err != nil {
			return "", 0, p.lineErr(innerTLine, `<%s t=%q> %v`, tagName, innerTKey, err)
		}
		innerRendered = "{{ " + expr + " }}" + preserveNewlinesOnly(rawBody)
	} else {
		var err error
		innerRendered, err = p.transformRange(openEnd, bodyEnd, "", optCtx)
		if err != nil {
			return "", 0, err
		}
	}

	return sc.wrap(builtOpen+innerRendered+rawClose+suffix, xIfExpr), closeEnd, nil
}

// expandBoundOption 把筛选容器的直接子项展开为公共模板调用。
func (p *sugarParser) expandBoundOption(tagStart, openEnd, limit int, attrs []parsedAttr, selfClosing bool, optCtx *parentOptionCtx) (string, int, error) {
	tag := "option"
	if optCtx.kind == "links" {
		tag = "a"
	}
	if selfClosing {
		return "", 0, p.syntaxErr(tagStart, "<%s> 不能自闭合，请提供选项显示文本", tag)
	}
	bodyEnd, closeEnd, found := p.findMatchingElementEnd(openEnd, limit, tag)
	if !found {
		return "", 0, p.syntaxErr(tagStart, "<%s> 缺少闭合标签 </%s>", tag, tag)
	}
	sc, attrs, err := p.elementScope(tag, attrs)
	if err != nil {
		return "", 0, err
	}
	if sc.guard.Condition != "" {
		return "", 0, p.syntaxErr(tagStart, "<%s> 筛选选项不支持额外守卫", tag)
	}

	allowed := map[string]struct{}{
		"value": {}, "label": {}, "selected": {},
	}
	if optCtx.kind == "select" {
		allowed["disabled"] = struct{}{}
	}
	if tag == "a" {
		allowed = map[string]struct{}{"value": {}}
	}
	for i, a := range attrs {
		if a.rawName == "value" {
			if !a.hasValue || strings.Contains(a.rawValue, "{{") {
				return "", 0, p.lineErr(a.line, "<%s> 请显式提供 value 或 :value", tag)
			}
			attrs[i].rawValue = html.UnescapeString(a.rawValue)
		}
	}
	props, xIfExpr, innerTKey, innerTLine, err := p.extractStrictProps("<"+tag+">", attrs, allowed, nil, nil, true)
	if err != nil {
		return "", 0, err
	}
	valExpr, ok := props["value"]
	if !ok {
		if tag == "a" {
			return "", 0, p.syntaxErr(tagStart, "筛选链接 <a> 缺少 value 或 :value")
		}
		valExpr = `""`
	}

	rawBody := p.src[openEnd:bodyEnd]
	var labelExpr, content string
	if lbl, hasLbl := props["label"]; hasLbl {
		if innerTKey != "" {
			return "", 0, p.lineErr(innerTLine, "<option> 不能同时使用 label 与 t 属性")
		}
		labelExpr = lbl
	} else if innerTKey != "" {
		labelExpr, err = bodyTranslation(innerTKey, rawBody)
		if err != nil {
			return "", 0, p.lineErr(innerTLine, `<%s t=%q> %v`, tag, innerTKey, err)
		}
	} else if trimmed := strings.TrimSpace(rawBody); strings.HasPrefix(trimmed, "{{") && strings.HasSuffix(trimmed, "}}") && strings.Count(trimmed, "{{") == 1 {
		labelExpr = strings.TrimSpace(trimmed[2 : len(trimmed)-2])
	} else if strings.Contains(rawBody, "{{") || strings.Contains(rawBody, "<template") {
		content, err = p.transformRange(openEnd, bodyEnd, "", nil)
		if err != nil {
			return "", 0, err
		}
		labelExpr = `""`
	} else {
		labelExpr = strconv.Quote(html.UnescapeString(trimmed))
	}

	var binding string
	checkedExpr := "false"
	if selected, ok := props["selected"]; ok {
		checkedExpr = selected
	} else if optCtx.valueExpr != "" && tag != "a" {
		if strings.HasPrefix(strings.TrimSpace(valExpr), "(") {
			binding = "{{if __optionValue := " + valExpr + "; true}}"
			valExpr = "__optionValue"
		}
		checkedExpr = fmt.Sprintf("optMatch(%s, %s)", optCtx.valueExpr, valExpr)
	}

	var code string
	switch optCtx.kind {
	case "links":
		code = fmt.Sprintf("{{yield filterLink(url=%s, name=%s, current=%s, value=%s, label=%s, role=%s)}}", optCtx.urlExpr, optCtx.nameExpr, optCtx.valueExpr, valExpr, labelExpr, optCtx.roleExpr)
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
	if content != "" {
		code = strings.TrimSuffix(code, ")}}") + ", hasContent=true) content}}" + content + "{{end}}"
	}
	if binding != "" {
		code = binding + code + "{{end}}"
	}
	code = sc.wrap(code, xIfExpr)
	totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
	return alignJetActionNewlines(code, totalNL), closeEnd, nil
}

// extractStrictProps 严格解析并校验组件 / 插槽 / 绑定选项标签的属性。
// 检测：未知属性、禁用属性、原始重复、归一化冲突（如 aria-label 与 ariaLabel）、
// 静态与动态冲突（value 与 :value）、静态与 t: 冲突、别名冲突（如 class 与 className）、空动态表达式、重复 x-if / t。
func (p *sugarParser) extractStrictProps(
	tagLabel string,
	attrs []parsedAttr,
	allowed map[string]struct{},
	aliases map[string]string,
	forbidden map[string]string,
	allowInnerT bool,
	boolProps ...string,
) (props map[string]string, xIfExpr string, innerTKey string, innerTLine int, err error) {
	props = make(map[string]string, len(attrs))
	seen := make(map[string]string, len(attrs))
	hasXIf := false
	hasInnerT := false

	for _, a := range attrs {
		if a.rawName == "" {
			return nil, "", "", 0, p.lineErr(a.line, "%s 不支持在开标签内穿插裸 Jet 动作 %q，请改用 :属性 或 x-if", tagLabel, strings.TrimSpace(a.rawText))
		}
		nl := strings.Repeat("\n", strings.Count(a.rawText, "\n"))
		switch {
		case a.rawName == "x-if":
			if hasXIf {
				return nil, "", "", 0, p.lineErr(a.line, "%s 重复声明 x-if 属性", tagLabel)
			}
			if !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return nil, "", "", 0, p.lineErr(a.line, "%s x-if 属性必须提供非空条件表达式", tagLabel)
			}
			hasXIf = true
			xIfExpr = nl + a.rawValue
		case a.rawName == "t":
			if !allowInnerT {
				return nil, "", "", 0, p.lineErr(a.line, "%s 不支持标签体取词 t 属性", tagLabel)
			}
			if hasInnerT {
				return nil, "", "", 0, p.lineErr(a.line, "%s 重复声明 t 属性", tagLabel)
			}
			if !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
				return nil, "", "", 0, p.lineErr(a.line, `%s t="key" 属性必须提供非空词条 key`, tagLabel)
			}
			hasInnerT = true
			innerTKey = strings.TrimSpace(a.rawValue)
			innerTLine = a.line
		default:
			var rawKey string
			var expr string
			switch {
			case strings.HasPrefix(a.rawName, "t:"):
				rawKey = kebabToCamel(a.rawName[2:])
				if rawKey == "" {
					return nil, "", "", 0, p.lineErr(a.line, "%s 取词属性 %s 缺少目标属性名", tagLabel, a.rawName)
				}
				if !a.hasValue {
					return nil, "", "", 0, p.lineErr(a.line, "%s %s 必须提供 \"词条key|默认文案\"", tagLabel, a.rawName)
				}
				key, fallback, serr := splitTranslationSpec(a.rawValue)
				if serr != nil {
					return nil, "", "", 0, p.lineErr(a.line, "%s %s %v", tagLabel, a.rawName, serr)
				}
				expr = nl + fmt.Sprintf("t(%q, %q)", key, fallback)
			case strings.HasPrefix(a.rawName, ":"):
				rawKey = kebabToCamel(a.rawName[1:])
				if rawKey == "" || !a.hasValue || strings.TrimSpace(a.rawValue) == "" {
					return nil, "", "", 0, p.lineErr(a.line, "%s 动态属性 %s 必须提供非空表达式", tagLabel, a.rawName)
				}
				expr = nl + "(" + a.rawValue + ")"
			default:
				rawKey = kebabToCamel(a.rawName)
				if !a.hasValue {
					expr = nl + "true"
				} else {
					expr = nl + fmt.Sprintf("%q", a.rawValue)
				}
			}

			if msg, isForb := forbidden[a.rawName]; isForb {
				return nil, "", "", 0, p.lineErr(a.line, "%s 属性 %s 已禁用：%s", tagLabel, a.rawName, msg)
			}
			if msg, isForb := forbidden[rawKey]; isForb {
				return nil, "", "", 0, p.lineErr(a.line, "%s 属性 %s 已禁用：%s", tagLabel, a.rawName, msg)
			}

			canonKey := rawKey
			if target, isAlias := aliases[rawKey]; isAlias {
				canonKey = target
			}
			if _, ok := allowed[canonKey]; !ok {
				return nil, "", "", 0, p.lineErr(a.line, "%s 不支持未知属性 %s", tagLabel, a.rawName)
			}
			if strings.HasPrefix(a.rawName, "t:") && slices.Contains(boolProps, canonKey) {
				return nil, "", "", 0, p.lineErr(a.line, "%s 布尔属性 %s 不支持取词，请用 :%s 绑定布尔表达式", tagLabel, a.rawName, canonKey)
			}
			if prev, dup := seen[canonKey]; dup {
				return nil, "", "", 0, p.lineErr(a.line, "%s 属性 %s 与 %s 重复或归一化后冲突（规范名：%s）", tagLabel, a.rawName, prev, canonKey)
			}
			seen[canonKey] = a.rawName
			props[canonKey] = expr
		}
	}
	return props, xIfExpr, innerTKey, innerTLine, nil
}

func (cc *compiledSugarComponent) bindPairProps(props map[string]string) (openProps, closeProps []string, bindings, ends string) {
	spec := cc.spec
	openProps = spec.Props
	if len(spec.SharedProps) > 0 {
		openProps = append([]string(nil), spec.Props...)
		for _, p := range spec.SharedProps {
			if !slices.Contains(openProps, p) {
				openProps = append(openProps, p)
			}
		}
	}
	closeProps = spec.CloseProps
	if len(spec.SharedProps) > 0 {
		closeProps = append([]string(nil), spec.CloseProps...)
		for _, p := range spec.SharedProps {
			if !slices.Contains(closeProps, p) {
				closeProps = append(closeProps, p)
			}
		}
	}
	// 开闭块共享的动态参数只求值一次。嵌套标签通过 if 的局部作用域隔离。
	for _, name := range cc.bindProps {
		expr, ok := props[name]
		if !ok || expr == "true" || expr == "false" {
			continue
		}
		if _, err := strconv.Unquote(strings.TrimSpace(expr)); err == nil {
			continue
		}
		local := "__shared_" + name
		bindings += "{{if " + local + " := " + expr + "; true}}"
		props[name] = local
		ends += "{{end}}"
	}
	return
}

func (p *sugarParser) selectVariant(base *compiledSugarComponent, attrs []parsedAttr) (*compiledSugarComponent, error) {
	selected := base
	for _, a := range attrs {
		name := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(a.rawName, ":"), "t:"))
		v := base.variants[name]
		if v == nil {
			continue
		}
		if !strings.EqualFold(a.rawName, name) || strings.Contains(a.rawValue, "{{") {
			return nil, p.lineErr(a.line, "%s 的 %s 需要静态声明", base.spec.Tag, name)
		}
		if v.spec.FixedAttr != "" {
			if !strings.EqualFold(a.rawValue, v.spec.FixedValue) {
				continue
			}
		} else if a.hasValue || a.rawName != name {
			return nil, p.lineErr(a.line, "%s 的 %s 必须使用无值标记", base.spec.Tag, name)
		}
		if selected != base {
			return nil, p.lineErr(a.line, "%s 的 %s 与 %s 不能重复或同时使用", base.spec.Tag, name, selected.spec.VariantAttr)
		}
		selected = v
	}
	return selected, nil
}

// splitWrapperAttrs 只抽取外层块声明的参数，其余属性（含裸 Jet 动作）交还给元素。
func (p *sugarParser) splitWrapperAttrs(cc *compiledSugarComponent, attrs []parsedAttr) (outer, inner []parsedAttr, err error) {
	for _, a := range attrs {
		if a.rawName == cc.spec.Tag || (cc.spec.VariantAttr != "" && a.rawName == cc.spec.VariantAttr) {
			continue
		}
		key := strings.TrimPrefix(strings.TrimPrefix(a.rawName, ":"), "t:")
		canon := kebabToCamel(key)
		if _, ok := cc.allowed[canon]; !ok && a.rawName != "x-if" {
			inner = append(inner, a)
			continue
		}
		if slices.Contains(cc.spec.BindProps, key) {
			if strings.HasPrefix(a.rawName, "t:") {
				return nil, nil, p.lineErr(a.line, "%s 的共用属性 %s 不支持取词", cc.spec.Tag, key)
			}
			inner = append(inner, a)
			// 原生布尔属性按是否存在判定，不因 required="" 而变成非必填。
			if htmlBoolAttrs[key] && key == a.rawName {
				a.hasValue = false
			}
		}
		if !a.hasValue && !htmlBoolAttrs[key] && !slices.Contains(cc.spec.BoolProps, canon) {
			return nil, nil, p.lineErr(a.line, "%s 的 %s 缺少值", cc.spec.Tag, key)
		}
		if key == a.rawName && strings.Contains(a.rawValue, "{{") {
			return nil, nil, p.lineErr(a.line, "%s 的动态属性 %s 请使用 :%s", cc.spec.Tag, key, key)
		}
		if key == a.rawName {
			a.rawValue = html.UnescapeString(a.rawValue)
		}
		a.rawText = "" // 元素展开时统一对齐开标签换行。
		outer = append(outer, a)
	}
	return outer, inner, nil
}

// expandComponentElement 严格按 SugarRegistry 中的声明式组件定义展开 `<x-...>`。
func (p *sugarParser) expandComponentElement(tagStart, openEnd, limit int, tagName string, attrs []parsedAttr, selfClosing bool, cc, innerComponent *compiledSugarComponent) (string, int, error) {
	if cc == nil {
		var ok bool
		cc, ok = p.reg.lookupCompiled(tagName)
		if !ok || cc.spec.Element != "" || len(cc.spec.WrapElements) != 0 {
			return "", 0, p.syntaxErr(tagStart, "未知或未注册的组件标签 <%s>", tagName)
		}
	}
	spec := cc.spec
	void := htmlVoidElements[strings.ToLower(tagName)]
	explicitClose := selfClosing
	selfClosing = selfClosing || void
	// 补齐实际输出的固定属性，再交给守卫。显式冲突仍由下方的统一校验拒绝。
	if spec.ImplicitFixed && !slices.ContainsFunc(attrs, func(a parsedAttr) bool { return strings.EqualFold(a.rawName, spec.FixedAttr) }) {
		attrs = append(attrs, parsedAttr{rawName: spec.FixedAttr, rawValue: spec.FixedValue, hasValue: true})
	}
	sc, attrs, scopeErr := p.elementScope(tagName, attrs)
	if scopeErr != nil {
		return "", 0, scopeErr
	}
	var elementAttrs []parsedAttr
	if len(spec.WrapElements) != 0 {
		if sc.guard.BodyBlock != "" || (explicitClose && !void) {
			return "", 0, p.syntaxErr(tagStart, "<%s %s> 需要保留原生正文", tagName, spec.Tag)
		}
		var err error
		attrs, elementAttrs, err = p.splitWrapperAttrs(cc, attrs)
		if err != nil {
			return "", 0, err
		}
	}
	if spec.Element != "" {
		if explicitClose && !void {
			return "", 0, p.syntaxErr(tagStart, "<%s %s> 不能自闭合，请使用 </%s>", tagName, spec.Tag, tagName)
		}
		if sc.guard.BodyBlock != "" {
			return "", 0, p.syntaxErr(tagStart, "%s 已负责生成正文，不能重复声明", spec.Tag)
		}
		keep := attrs[:0]
		fixed := false
		for _, a := range attrs {
			if a.rawName == spec.Tag {
				continue
			}
			if spec.OptionKind == "links" && (!a.hasValue || strings.Contains(a.rawValue, "{{")) {
				return "", 0, p.lineErr(a.line, "%s 属性 %s 需要静态值或 : 表达式", spec.Tag, a.rawName)
			}
			if spec.FixedAttr != "" && strings.EqualFold(strings.TrimPrefix(a.rawName, ":"), spec.FixedAttr) {
				// 固定布尔属性允许省略值、空值或属性名本身，且必须静态声明。
				emptyBool := htmlBoolAttrs[spec.FixedAttr] && a.rawValue == ""
				if fixed || !strings.EqualFold(a.rawName, spec.FixedAttr) || (!emptyBool && !strings.EqualFold(a.rawValue, spec.FixedValue)) {
					return "", 0, p.lineErr(a.line, "%s 要求 %s=%q", spec.Tag, spec.FixedAttr, spec.FixedValue)
				}
				fixed = true
				continue
			}
			// 原生属性传入公共块时还会由 Jet 转义，先还原实体以匹配守卫读取的值。
			if slices.Contains(cc.bindProps, a.rawName) {
				a.rawValue = html.UnescapeString(a.rawValue)
			}
			keep = append(keep, a)
		}
		if spec.FixedAttr != "" && !fixed {
			return "", 0, p.syntaxErr(tagStart, "%s 需要 %s=%q", spec.Tag, spec.FixedAttr, spec.FixedValue)
		}
		attrs = keep
	}
	var attrBindings []string
	attrs, forwarded, ferr := p.forwardAttrs(attrs, cc, &attrBindings)
	if ferr != nil {
		return "", 0, ferr
	}
	callOpen := func(block string, props map[string]string, names []string) string {
		call := buildYieldCall(block, props, names)
		if spec.ForwardAttrs {
			call = strings.TrimSuffix(call, "}}") + " content}}" + forwarded + "{{end}}"
			for i := len(attrBindings) - 1; i >= 0; i-- {
				call = attrBindings[i] + call + "{{end}}"
			}
		}
		return call
	}
	tagLabel := "<" + tagName + ">"
	if spec.Element != "" || len(spec.WrapElements) > 0 {
		tagLabel = "<" + tagName + " " + spec.Tag + ">"
	}

	props, xIfExpr, innerTKey, innerTLine, err := p.extractStrictProps(
		tagLabel,
		attrs,
		cc.allowed,
		cc.aliasMap,
		spec.Forbidden,
		spec.AllowBodyT || spec.DualMode,
		spec.BoolProps...,
	)
	if err != nil {
		return "", 0, err
	}

	for _, key := range spec.BoolProps {
		if raw, ok := props[key]; ok {
			if value, e := strconv.Unquote(strings.TrimSpace(raw)); e == nil {
				if value != "true" && value != "false" {
					return "", 0, p.syntaxErr(tagStart, "%s 属性 %s 需要布尔值", tagLabel, key)
				}
				props[key] = preserveNewlinesOnly(raw) + value
			}
		}
	}
	// 检查静态整数属性归一化
	for pName := range cc.intPropSet {
		if rawVal, exists := props[pName]; exists {
			nlCount := countLeadingNewlines(rawVal)
			trimmed := strings.TrimLeft(rawVal, "\n")
			if unquoted, uerr := strconv.Unquote(trimmed); uerr == nil {
				if n, nerr := strconv.Atoi(strings.TrimSpace(unquoted)); nerr == nil {
					props[pName] = strings.Repeat("\n", nlCount) + strconv.Itoa(n)
				} else {
					return "", 0, p.syntaxErr(tagStart, "%s 属性 %s 需要整数", tagLabel, pName)
				}
			}
		}
	}

	openNL := strings.Count(p.src[tagStart:openEnd], "\n")
	// 容器的正文与闭合标签由被包裹的元素解析一次。
	var bodyRawStart, bodyRawEnd, closeNL int
	closeEnd := openEnd
	if !selfClosing && len(spec.WrapElements) == 0 {
		var found bool
		bodyRawEnd, closeEnd, found = p.findMatchingElementEnd(openEnd, limit, tagName)
		if !found {
			return "", 0, p.syntaxErr(tagStart, "%s 缺少对应的闭合标签 </%s>", tagLabel, tagName)
		}
		bodyRawStart = openEnd
		closeNL = strings.Count(p.src[bodyRawEnd:closeEnd], "\n")
	}

	var scopeGuard string
	if spec.InScope != nil {
		parent := ""
		if p.scope != nil {
			parent = p.scope.Tag
		}
		scopeGuard, err = spec.InScope(parent, props)
		if err != nil {
			return "", 0, p.syntaxErr(tagStart, "%s %v", tagLabel, err)
		}
	}
	wrapXIf := func(s string) string {
		if scopeGuard != "" {
			s = "{{if " + scopeGuard + "}}" + s + "{{end}}"
		}
		return sc.wrap(s, xIfExpr)
	}
	p.requireImport(spec.Import)
	// 先将正文取词写入 label，再校验必填属性。双态组件也只处理一次。
	if innerTKey != "" && ((spec.Kind == SugarLeaf && spec.AllowBodyT) || spec.DualMode) {
		if _, hasLbl := props["label"]; hasLbl {
			return "", 0, p.lineErr(innerTLine, "%s 不能同时使用 label/t:label 与 t=%q 标签体取词", tagLabel, innerTKey)
		}
		if selfClosing {
			return "", 0, p.lineErr(innerTLine, `%s 自闭合标签不能使用 t=%q 标签体取词，请改用 t:label="key|兜底"`, tagLabel, innerTKey)
		}
		props["label"], err = bodyTranslation(innerTKey, p.src[bodyRawStart:bodyRawEnd])
		if err != nil {
			return "", 0, p.lineErr(innerTLine, `%s t=%q %v`, tagLabel, innerTKey, err)
		}
	}

	for _, req := range cc.required {
		rawVal, exists := props[req]
		if !exists {
			return "", 0, p.syntaxErr(tagStart, "%s 缺少必填属性 %s（或 :%s）", tagLabel, req, req)
		}
		if isStaticEmptyString(rawVal) {
			return "", 0, p.syntaxErr(tagStart, "%s 必填属性 %s 不能为空", tagLabel, req)
		}
	}
	if spec.RequireLabel {
		rawVal, exists := props["label"]
		if !exists {
			return "", 0, p.syntaxErr(tagStart, `%s 必须提供 label、:label、t:label 或 t="key"`, tagLabel)
		}
		if isStaticEmptyString(rawVal) {
			return "", 0, p.syntaxErr(tagStart, "%s 必填属性 label 不能为空", tagLabel)
		}
	}
	for k, defExpr := range spec.Defaults {
		if _, exists := props[k]; !exists {
			props[k] = defExpr
		}
	}
	if spec.DefaultEmptyLabel {
		if _, exists := props["label"]; !exists {
			props["label"] = `""`
		}
	}
	if spec.AutoIDPrefix != "" {
		if _, hasID := props["id"]; !hasID {
			nameExpr := propOrDefault(props, "name", `""`)
			props["id"] = strconv.Quote(spec.AutoIDPrefix) + " + " + nameExpr
		}
	}

	if len(spec.WrapElements) != 0 {
		openProps, closeProps, bindings, ends := cc.bindPairProps(props)
		for i, a := range elementAttrs {
			if key, ok := strings.CutPrefix(a.rawName, ":"); ok && slices.Contains(cc.bindProps, key) {
				elementAttrs[i].rawValue = props[key]
			}
		}
		for _, rule := range spec.WrappedAttrs {
			expr := rule.Value(props, propOrDefault(props, kebabToCamel(rule.Name), `""`))
			if expr == "" {
				continue
			}
			// 内层组件按自己的属性声明处理；普通元素仅输出有值的属性。
			if innerComponent != nil {
				elementAttrs = append(elementAttrs, parsedAttr{rawName: ":" + rule.Name, rawValue: expr, hasValue: true})
			} else {
				text := fmt.Sprintf(`{{if __wrapped := (%s); __wrapped != ""}} %s="{{ __wrapped }}"{{end}}`, expr, rule.Name)
				elementAttrs = append(elementAttrs, parsedAttr{rawText: text})
			}
		}
		var element string
		var next int
		if innerComponent != nil {
			element, next, err = p.expandComponentElement(tagStart, openEnd, limit, tagName, elementAttrs, explicitClose, innerComponent, nil)
		} else {
			element, next, err = p.expandHTMLSugarElement(tagStart, openEnd, limit, tagName, strings.ToLower(tagName), elementAttrs, explicitClose, nil, true)
		}
		if err != nil {
			return "", 0, err
		}
		prefix := bindings + buildYieldCall(spec.Block, props, openProps)
		suffix := buildYieldCall(spec.CloseBlock, props, closeProps) + ends
		return wrapXIf(prefix + element + suffix), next, nil
	}

	// 双态组件：纯 t= 或空白正文走叶子 Block，否则走 OpenBlock/CloseBlock
	if spec.DualMode {
		if innerTKey != "" || selfClosing || strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) == "" {
			if spec.RequireLabelIfLeaf {
				rawVal, hasLbl := props["label"]
				if !hasLbl || isStaticEmptyString(rawVal) {
					return "", 0, p.syntaxErr(tagStart, `%s 叶子态必须提供非空 label、:label、t:label 或 t="key"`, tagLabel)
				}
			} else if _, ok := props["label"]; !ok {
				props["label"] = `""`
			}
			call := callOpen(spec.Block, props, spec.Props)
			totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
			return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil
		}
		for _, key := range spec.LeafOnlyProps {
			if _, exists := props[key]; exists {
				return "", 0, p.syntaxErr(tagStart, "%s 不能同时声明 %s 与正文", tagLabel, key)
			}
		}
		if _, hasLabel := props["label"]; hasLabel && spec.RequireLabelIfLeaf {
			return "", 0, p.syntaxErr(tagStart, "%s 不能同时声明 label 与正文", tagLabel)
		}
		if len(spec.ForbiddenBodyAttrs) > 0 {
			if berr := p.validateBodyForbiddenAttrs(bodyRawStart, bodyRawEnd, tagLabel, spec); berr != nil {
				return "", 0, berr
			}
		}
		inner, terr := p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
		if terr != nil {
			return "", 0, terr
		}
		openProps, closeProps, bindings, ends := cc.bindPairProps(props)
		openCall := alignJetActionNewlines(bindings+callOpen(spec.OpenBlock, props, openProps), openNL)
		closeCall := alignJetActionNewlines(buildYieldCall(spec.CloseBlock, props, closeProps)+ends, closeNL)
		return wrapXIf(openCall + inner + closeCall), closeEnd, nil
	}

	if spec.Content {
		if selfClosing {
			return "", 0, p.syntaxErr(tagStart, "%s 需要闭合标签", tagLabel)
		}
		inner, err := p.transformRange(bodyRawStart, bodyRawEnd, tagName, nil)
		if err != nil {
			return "", 0, err
		}
		open := strings.TrimSuffix(buildYieldCall(spec.Block, props, spec.Props), "}}") + " content}}"
		return wrapXIf(alignJetActionNewlines(open, openNL) + inner + alignJetActionNewlines("{{end}}", closeNL)), closeEnd, nil
	}
	// 叶子组件
	if spec.Kind == SugarLeaf {
		if innerTKey == "" && !selfClosing && strings.TrimSpace(p.src[bodyRawStart:bodyRawEnd]) != "" {
			if spec.AllowBodyT {
				return "", 0, p.syntaxErr(tagStart, "%s 不支持非 t= 的内部子内容", tagLabel)
			}
			return "", 0, p.syntaxErr(tagStart, "%s 是叶子组件，不支持内部子内容", tagLabel)
		}
		call := callOpen(spec.Block, props, spec.Props)
		totalNL := strings.Count(p.src[tagStart:closeEnd], "\n")
		return alignJetActionNewlines(wrapXIf(call), totalNL), closeEnd, nil
	}

	// 容器组件（SugarPair）
	var scopeStart, scopeEnd string
	if spec.BindScope != nil {
		outer := p.scope
		p.scope = &cc.spec
		defer func() { p.scope = outer }()
		name, expr := spec.BindScope(props)
		scopeStart = "{{if " + name + " := " + expr + "; true}}"
		scopeEnd = "{{end}}"
	}
	openProps, closeProps, bindings, ends := cc.bindPairProps(props)
	var beforeOpen, afterOpen, beforeClose strings.Builder
	var beforeOpenNL, afterOpenNL, beforeCloseNL int
	var bodyStr string

	if innerTKey != "" {
		raw := p.src[bodyRawStart:bodyRawEnd]
		expr, err := bodyTranslation(innerTKey, raw)
		if err != nil {
			return "", 0, p.lineErr(innerTLine, "%s t=%q %v", tagLabel, innerTKey, err)
		}
		bodyStr = "{{ " + expr + " }}" + preserveNewlinesOnly(raw)
	} else if spec.OptionKind != "" {
		nameExpr := propOrDefault(props, "name", `""`)
		valExpr := props["value"]
		optHelper := func() string {
			if optsExpr, hasOpts := props["options"]; hasOpts {
				selArg := valExpr
				if selArg == "" {
					if spec.OptionNilEmpty {
						selArg = "nil"
					} else {
						selArg = `""`
					}
				}
				switch spec.OptionKind {
				case "segmented":
					return fmt.Sprintf("{{range _, __opt := filterOpts(%s, %s)}}{{yield segmentedOpt(name=%s, value=__opt.Value, label=__opt.Label, checked=__opt.Checked)}}{{end}}", optsExpr, selArg, nameExpr)
				case "multiselect":
					return fmt.Sprintf("{{range _, __opt := filterOpts(%s, %s)}}{{yield multiFilterOpt(name=%s, value=__opt.Value, label=__opt.Label, checked=__opt.Checked)}}{{end}}", optsExpr, selArg, nameExpr)
				case "select":
					return fmt.Sprintf("{{range _, __opt := filterOpts(%s, %s)}}{{yield selectFilterOpt(value=__opt.Value, label=__opt.Label, selected=__opt.Checked)}}{{end}}", optsExpr, selArg)
				}
			}
			return ""
		}()
		var children string
		if !selfClosing {
			var cerr error
			children, cerr = p.transformRange(bodyRawStart, bodyRawEnd, tagName, &parentOptionCtx{
				kind: spec.OptionKind, nameExpr: nameExpr, valueExpr: valExpr, urlExpr: props["url"], roleExpr: props["role"],
			})
			if cerr != nil {
				return "", 0, cerr
			}
		}
		if spec.OptionChildAfter {
			bodyStr = children + optHelper
		} else {
			bodyStr = optHelper + children
		}
	} else {
		slots, body, serr := p.extractChildSlots(bodyRawStart, bodyRawEnd, selfClosing, tagName, cc)
		if serr != nil {
			return "", 0, serr
		}
		bodyStr = body
		for _, slName := range cc.slotOrder {
			slSpec := cc.slotMap[slName]
			content, exists := slots[slName]
			if slSpec.Required && !exists {
				return "", 0, p.syntaxErr(tagStart, "%s 缺少必填插槽 %s", tagLabel, slName)
			}
			nl := strings.Count(content, "\n")
			switch slSpec.Placement {
			case SlotBeforeOpen:
				beforeOpen.WriteString(content)
				beforeOpenNL += nl
			case SlotAfterOpen:
				afterOpen.WriteString(content)
				afterOpenNL += nl
			case SlotBeforeClose:
				beforeClose.WriteString(content)
				beforeCloseNL += nl
			}
		}
	}

	openSeq := bindings + beforeOpen.String() + scopeStart + callOpen(spec.Block, props, openProps) + afterOpen.String() + spec.OpenSuffix
	openCall := alignJetActionNewlines(openSeq, openNL+beforeOpenNL+afterOpenNL)
	if spec.CloseDefaults != nil {
		spec.CloseDefaults(props, sc.guard.GuardedAttr)
	}
	closeSeq := beforeClose.String() + buildYieldCall(spec.CloseBlock, props, closeProps) + scopeEnd + ends
	closeCall := alignJetActionNewlines(closeSeq, closeNL+beforeCloseNL)
	return wrapXIf(openCall + bodyStr + closeCall), closeEnd, nil
}

// templateSlot 仅接管显式标记的 template。普通模板仍走通用 HTML 展开。
func (p *sugarParser) templateSlot(tag string, attrs []parsedAttr) (string, string, error) {
	if tag != "template" {
		return "", "", nil
	}
	for i, a := range attrs {
		if a.rawName != "x-slot" {
			continue
		}
		if !a.hasValue || strings.TrimSpace(a.rawValue) == "" || strings.Contains(a.rawValue, "{{") {
			return "", "", p.lineErr(a.line, "x-slot 必须指定静态插槽名")
		}
		rest := append(attrs[:i:i], attrs[i+1:]...)
		_, cond, _, _, err := p.extractStrictProps("<template x-slot>", rest, nil, nil, nil, false)
		// 开标签的换行由捕获正文统一补齐。
		return a.rawValue, strings.TrimLeft(cond, "\n"), err
	}
	return "", "", nil
}

// extractChildSlots 提取组件直接子级的 `<template x-slot="name">...</template>`，其余内容按正文递归转换。
// 严格禁止未知插槽、重复插槽以及插槽上的非法属性。
func (p *sugarParser) extractChildSlots(start, end int, selfClosing bool, parentTag string, cc *compiledSugarComponent) (map[string]string, string, error) {
	slots := make(map[string]string, len(cc.slotOrder))
	if selfClosing || start >= end {
		return slots, "", nil
	}
	seenSlot := make(map[string]int, len(cc.slotOrder))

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

		// 一次读取直接子标签；其他元素整段递归，内层插槽归各自宿主。
		if p.src[i] == '<' && i+1 < end && p.src[i+1] != '/' {
			childTag, childAttrs, childSelf, childOpenEnd, ok, err := p.scanOpenTag(i, end)
			if err != nil {
				return nil, "", err
			}
			if ok {
				lowerChild := strings.ToLower(childTag)
				slotName, slotXIf, err := p.templateSlot(lowerChild, childAttrs)
				if err != nil {
					return nil, "", err
				}
				if slotName != "" {
					if childSelf {
						return nil, "", p.syntaxErr(i, "具名插槽 %q 必须以 </template> 闭合", slotName)
					}
					if _, supported := cc.slotMap[slotName]; !supported {
						supportedDesc := "无"
						if len(cc.slotOrder) > 0 {
							supportedDesc = strings.Join(cc.slotOrder, ", ")
						}
						return nil, "", p.syntaxErr(i, "<%s> 不支持具名插槽 %q（支持：%s）", parentTag, slotName, supportedDesc)
					}
					if firstLine, dup := seenSlot[slotName]; dup {
						return nil, "", p.syntaxErr(i, "<%s> 重复定义具名插槽 %q（首次出现于第 %d 行）", parentTag, slotName, firstLine)
					}
					seenSlot[slotName] = p.lineAt(i)
					slotBodyEnd, slotCloseEnd, found := p.findMatchingElementEnd(childOpenEnd, end, lowerChild)
					if !found {
						return nil, "", p.syntaxErr(i, "<%s> 缺少闭合标签 </%s>", childTag, childTag)
					}
					// 前置插槽先于当前组件的局部绑定求值，不能引用尚未建立的作用域。
					outer := p.scope
					if cc.spec.BindScope != nil && cc.slotMap[slotName].Placement == SlotBeforeOpen {
						p.scope = nil
					}
					slotInner, terr := p.transformRange(childOpenEnd, slotBodyEnd, childTag, nil)
					p.scope = outer
					if terr != nil {
						return nil, "", terr
					}
					openNL := strings.Repeat("\n", strings.Count(p.src[i:childOpenEnd], "\n")-strings.Count(slotXIf, "\n"))
					closeNL := strings.Repeat("\n", strings.Count(p.src[slotBodyEnd:slotCloseEnd], "\n"))
					alignedInner := openNL + slotInner + closeNL
					captured := fmt.Sprintf("{{slotOpen(%q)}}%s{{slotClose()}}", slotName, alignedInner)
					if slotXIf != "" {
						captured = fmt.Sprintf("{{if (%s)}}%s{{end}}", slotXIf, captured)
					}
					slots[slotName] = captured
					i = slotCloseEnd
					continue
				}
				if childSelf || htmlVoidElements[lowerChild] {
					seg, terr := p.transformRange(i, childOpenEnd, parentTag, nil)
					if terr != nil {
						return nil, "", terr
					}
					body.WriteString(seg)
					i = childOpenEnd
					continue
				}
				matchTag := lowerChild
				if strings.HasPrefix(childTag, "x-") {
					matchTag = childTag
				}
				_, childCloseEnd, found := p.findMatchingElementEnd(childOpenEnd, end, matchTag)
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

func isStaticEmptyString(expr string) bool {
	trimmed := strings.TrimLeft(expr, "\n")
	if unquoted, err := strconv.Unquote(trimmed); err == nil {
		return strings.TrimSpace(unquoted) == ""
	}
	return false
}

func buildYieldCall(blockName string, props map[string]string, allowedOrder []string) string {
	var args []string
	for _, key := range allowedOrder {
		if val, ok := props[key]; ok {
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

// resolveImportCanonical 按与 Set.getSiblingTemplate 一致的路径语义将 import 目标规范化为绝对路径。
func resolveImportCanonical(templateName, target string) string {
	target = filepath.ToSlash(strings.TrimSpace(target))
	if path.IsAbs(target) {
		return path.Clean(target)
	}
	base := path.Join("/", filepath.ToSlash(strings.TrimSpace(templateName)))
	return path.Join(path.Dir(base), target)
}

// parseTopLevelImports 只扫描模板顶部的真实 {{extends}} / {{import}} 声明（跳过空白与 {* ... *} 注释），
// 与 parse.go 的 parseTemplate 规则保持一致：遇到首个非注释/非 extends/非 import 节点即停止。
// 返回已有 import 的规范路径集合及推荐注入字节偏移（保持原有继承与手工导入顺序）。
func parseTopLevelImports(templateName, src string) (existing map[string]struct{}, insertAt int) {
	existing = make(map[string]struct{})
	i := 0
	insertAt = 0
	sawDirective := false
	for i < len(src) {
		if src[i] == ' ' || src[i] == '\t' || src[i] == '\r' || src[i] == '\n' {
			i++
			continue
		}
		if strings.HasPrefix(src[i:], "{*") {
			end := strings.Index(src[i+2:], "*}")
			if end < 0 {
				break
			}
			i += 2 + end + 2
			continue
		}
		if !strings.HasPrefix(src[i:], "{{") {
			if !sawDirective {
				insertAt = i
			}
			break
		}
		actEnd := skipJetAction(src, i)
		if actEnd <= i+4 {
			if !sawDirective {
				insertAt = i
			}
			break
		}
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(src[i+2:actEnd-2], "-"), "-"))
		if kw, rest, ok := cutDirective(inner); ok {
			switch kw {
			case "extends":
				if _, err := parseDirectiveString(rest); err == nil {
					sawDirective = true
					insertAt = actEnd
					i = actEnd
					continue
				}
			case "import":
				if target, err := parseDirectiveString(rest); err == nil {
					sawDirective = true
					existing[resolveImportCanonical(templateName, target)] = struct{}{}
					insertAt = actEnd
					i = actEnd
					continue
				}
			}
		}
		if !sawDirective {
			insertAt = i
		}
		break
	}
	return existing, insertAt
}

func cutDirective(s string) (kw, rest string, ok bool) {
	for _, k := range []string{"extends", "import"} {
		if !strings.HasPrefix(s, k) {
			continue
		}
		if len(s) == len(k) {
			return "", "", false
		}
		next := s[len(k)]
		if next == ' ' || next == '\t' || next == '\r' || next == '\n' || next == '"' || next == '\'' || next == '`' {
			return k, strings.TrimSpace(s[len(k):]), true
		}
	}
	return "", "", false
}

func parseDirectiveString(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return "", fmt.Errorf("missing string literal")
	}
	q := s[0]
	if q != '"' && q != '\'' && q != '`' {
		return "", fmt.Errorf("not a string literal")
	}
	// 只接受单个字符串字面量
	var end int
	if q == '`' {
		end = strings.IndexByte(s[1:], '`')
		if end < 0 || strings.TrimSpace(s[end+2:]) != "" {
			return "", fmt.Errorf("invalid raw string")
		}
		return s[1 : end+1], nil
	}
	for j := 1; j < len(s); j++ {
		if s[j] == '\\' && j+1 < len(s) {
			j++
			continue
		}
		if s[j] == q {
			end = j
			break
		}
	}
	if end == 0 || strings.TrimSpace(s[end+1:]) != "" {
		return "", fmt.Errorf("invalid quoted string")
	}
	if q == '"' {
		return strconv.Unquote(s[:end+1])
	}
	return unquote(s[:end+1])
}

// resolveLoaderPath 用真实 loader.Exists 与扩展名优先级解析目标模板路径；无 loader 时返回规范路径。
func resolveLoaderPath(canonical string, exts []string, exists func(string) bool) string {
	if exists == nil {
		return canonical
	}
	for _, ext := range exts {
		cand := canonical + ext
		if exists(cand) {
			return cand
		}
	}
	return canonical
}

// importMatches 按真实加载器语义判断目标是否已被现有顶部 import 声明覆盖，
// 避免仅凭文件名或盲目去扩展名误判同目录不同扩展名文件为等价。
func importMatches(existing map[string]struct{}, canonical string, exts []string, exists func(string) bool) bool {
	if _, ok := existing[canonical]; ok {
		return true
	}
	if exists == nil {
		return false
	}
	targetResolved := resolveLoaderPath(canonical, exts, exists)
	for ex := range existing {
		if resolveLoaderPath(ex, exts, exists) == targetResolved {
			return true
		}
	}
	return false
}

// injectAutoImports 将自动收集到的 partial 路径（按字典序确定性排列）无换行注入到
// 现有顶部 {{extends}}/{{import}} 紧后方，确保整份文件的物理行号零偏移、继承与手工导入顺序不变。
func injectAutoImports(templateName, src string, needed map[string]struct{}, exts []string, exists func(string) bool) string {
	existing, insertAt := parseTopLevelImports(templateName, src)
	paths := make([]string, 0, len(needed))
	for p := range needed {
		canonical := resolveImportCanonical(templateName, p)
		if importMatches(existing, canonical, exts, exists) {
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
	return src[:insertAt] + imp.String() + src[insertAt:]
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
					if strings.HasPrefix(tagName, "x-") || strings.HasPrefix(attrName, "x-") || strings.HasPrefix(attrName, ":") || strings.HasPrefix(attrName, "t:") {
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
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

// validateBodyForbiddenAttrs 检查配对组件正文直属作用范围内的禁止属性（含动态 Jet 分支），
// 遇到原始文本元素、同名宿主元素或 BodyBoundaryAttr 独立容器时按真实匹配层级跳过整棵子树，
// 确保每轮扫描严格前进并保留合法嵌套宿主与边界之后的冲突诊断。
func (p *sugarParser) validateBodyForbiddenAttrs(start, end int, tagLabel string, spec SugarComponent) error {
	i := start
	for i < end {
		if strings.HasPrefix(p.src[i:], "{*") {
			if closeIdx := strings.Index(p.src[i+2:], "*}"); closeIdx >= 0 {
				i += 2 + closeIdx + 2
				continue
			}
			return nil
		}
		if strings.HasPrefix(p.src[i:], "{{") {
			next := skipJetAction(p.src, i)
			if next <= i {
				return nil
			}
			i = next
			continue
		}
		if strings.HasPrefix(p.src[i:], "<!--") {
			if closeIdx := strings.Index(p.src[i+4:], "-->"); closeIdx >= 0 {
				i += 4 + closeIdx + 3
				continue
			}
			return nil
		}
		if p.src[i] != '<' {
			// 已排除 {* 与 {{，普通字符（含裸左花括号）必须前进，避免 IndexAny 返回 0 死循环。
			i++
			if i < end {
				if next := strings.IndexAny(p.src[i:end], "<{"); next >= 0 {
					i += next
				} else {
					break
				}
			}
			continue
		}
		if i+2 < end && p.src[i+1] == '/' {
			if _, closeEnd, ok := scanCloseTag(p.src, i, end); ok && closeEnd > i {
				i = closeEnd
				continue
			}
		}
		tagName, attrs, selfClosing, openEnd, ok, err := p.scanOpenTag(i, end)
		if err != nil {
			return err
		}
		if !ok || openEnd <= i {
			i++
			continue
		}
		lowerTag := strings.ToLower(tagName)
		isRawText := lowerTag == "script" || lowerTag == "style" || lowerTag == "textarea" ||
			lowerTag == "title" || lowerTag == "xmp" || lowerTag == "iframe" ||
			lowerTag == "noembed" || lowerTag == "noframes"
		isBoundary := spec.Element != "" && lowerTag == strings.ToLower(spec.Element)
		if !isBoundary && len(spec.BodyBoundaryAttrs) > 0 {
			for _, a := range attrs {
				canon := strings.TrimPrefix(a.rawName, ":")
				for _, b := range spec.BodyBoundaryAttrs {
					if strings.EqualFold(canon, b) {
						isBoundary = true
						break
					}
				}
				if isBoundary {
					break
				}
			}
		}
		if !isBoundary {
			for _, a := range attrs {
				canon := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(a.rawName, ":"), "t:"))
				if reason, bad := spec.ForbiddenBodyAttrs[canon]; bad {
					return p.lineErr(a.line, "%s 正文节点 <%s> 不能声明 %s：%s", tagLabel, tagName, a.rawName, reason)
				}
			}
		}
		if (isRawText || isBoundary) && !selfClosing && !htmlVoidElements[lowerTag] {
			if _, closeEnd, found := p.findMatchingElementEnd(openEnd, end, lowerTag); found && closeEnd > i {
				i = closeEnd
				continue
			}
			return nil
		}
		i = openEnd
	}
	return nil
}
