package core

import (
	"fmt"
	"strings"

	"go_wp/pkg/cache"
	"go_wp/pkg/logger"
)

func cssApplyError(line int, format string, args ...any) error {
	return fmt.Errorf("组件样式第 %d 行: %s", line, fmt.Sprintf(format, args...))
}

func ApplyComponentCSS(b *CSSBuckets, scope, source string) error {
	return ApplyComponentCSSTmpl(b, scope, source, nil)
}

func ApplyComponentCSSTmpl(b *CSSBuckets, scope, source string, vars map[string]string) error {
	return ApplyComponentCSSTmplLists(b, scope, source, vars, nil)
}

func ApplyComponentCSSTmplLists(b *CSSBuckets, scope, source string, vars map[string]string, lists map[string][]map[string]string) (err error) {
	if b == nil {
		return fmt.Errorf("CSSBuckets 为空")
	}
	defer func() {
		if err != nil && b.compileErr == nil {
			b.compileErr = err
		}
	}()
	if strings.TrimSpace(source) == "" {
		return nil
	}
	program, err := componentCSSProgram(source)
	if err != nil {
		return err
	}
	parser := &cssSourceParser{
		scope: scope, buckets: b, vars: vars, lists: lists,
		used: make(map[string]bool, len(vars)), usedLists: make(map[string]bool, len(lists)),
	}
	if err := parser.run(program); err != nil {
		return err
	}

	for name := range vars {
		if !parser.used[name] {
			return fmt.Errorf("组件样式变量 %q 未被样式源使用（Go 侧与 .css 变量名不一致？）", name)
		}
	}
	for name := range lists {
		if !parser.usedLists[name] {
			return fmt.Errorf("组件样式列表 %q 未被样式源使用（Go 侧与 .css 列表名不一致？）", name)
		}
	}
	return nil
}

type cssSourceParser struct {
	scope string

	buckets *CSSBuckets

	mediaBP string

	vars map[string]string

	used map[string]bool

	lists     map[string][]map[string]string
	usedLists map[string]bool

	loopVars map[string]string

	lenientLoop bool
}

// cssStatement 只保存组件样式源码的结构。作用域、变量、循环项和桶始终属于当前实例。
type cssStatement struct {
	line     string
	index    int
	mediaBP  string
	decls    []string
	children []cssStatement
}

var cssPrograms = cache.NewLocalCache(cache.LocalOptions[string, []cssStatement]{Capacity: 256, Shards: 8})

func componentCSSProgram(source string) ([]cssStatement, error) {
	if len(source) > 32<<10 {
		return parseCSSProgram(source)
	}
	if program, ok := cssPrograms.Get(source); ok {
		return program, nil
	}
	source = strings.Clone(source)
	program, err := parseCSSProgram(source)
	if err == nil {
		cssPrograms.Set(source, program)
	}
	return program, err
}

func parseCSSProgram(source string) ([]cssStatement, error) {
	var program []cssStatement
	lines := strings.Split(source, "\n")
	i := 0
	for i < len(lines) {
		raw := lines[i]

		if trimmedRaw := strings.TrimSpace(raw); strings.HasPrefix(trimmedRaw, "/*") && !strings.Contains(trimmedRaw, "*/") {
			for i < len(lines) {
				if strings.Contains(lines[i], "*/") {
					break
				}
				i++
			}
			i++
			continue
		}
		line := strings.TrimSpace(stripCSSComment(raw))
		if line == "" {
			i++
			continue
		}

		step := cssStatement{line: line, index: i}
		cond := strings.HasPrefix(line, "@each ") || strings.HasPrefix(line, "@if ")
		var body string
		var next int
		var err error
		switch {
		case cond:
			body, next, err = collectCondBlock(lines, i)
		case line == "@endfor" || line == "@endif":
			next = i + 1
		case !strings.Contains(line, "{"):
			return nil, cssApplyError(i+1, "看不懂这一行（期望「选择器 {」或 @media/@keyframes）：%q", line)
		default:
			body, next, err = collectBlock(lines, i, line, blockBraceAt(line))
		}
		if err != nil {
			return nil, cssApplyError(i+1, "%v", err)
		}
		switch {
		case cond || strings.HasPrefix(line, "@media"):
			if !cond && !strings.Contains(line, "{{") {
				step.mediaBP, err = mediaBreakpointOf(line)
				if err != nil {
					return nil, cssApplyError(i+1, "%v", err)
				}
			}
			step.children, err = parseCSSProgram(body)
			if err != nil {
				return nil, err
			}
		case strings.HasPrefix(line, "@keyframes "), strings.HasPrefix(line, "@property "):
			step.decls = frameLines(body)
		default:
			step.decls = strings.FieldsFunc(stripCSSComments(body), func(r rune) bool { return r == ';' || r == '\n' })
		}
		program = append(program, step)
		i = next
	}
	return program, nil
}

func (p *cssSourceParser) run(program []cssStatement) error {
	for _, step := range program {
		line, i := step.line, step.index
		if strings.HasPrefix(line, "@each ") {
			varName, listName, ok := parseEachSpec(strings.TrimSpace(strings.TrimPrefix(line, "@each ")))
			if !ok {
				return cssApplyError(i+1, "@each 的写法是「@each <变量名> in <列表名>」，got %q", line)
			}
			items, ok := p.lists[listName]
			if !ok {
				return cssApplyError(i+1, "@each 引用了未提供的列表 %q", listName)
			}
			p.usedLists[listName] = true
			if len(items) == 0 {
				probe := *p
				probe.buckets, probe.lenientLoop = DiscardCSS(), true
				if err := probe.run(step.children); err != nil {
					return cssApplyError(i+1, "%v", err)
				}
			}
			for _, item := range items {
				loopVars := make(map[string]string, len(item)+len(p.loopVars))

				for k, v := range p.loopVars {
					loopVars[k] = v
				}
				for k, v := range item {
					loopVars[varName+"."+k] = v
				}
				inner := *p
				inner.loopVars, inner.lenientLoop = loopVars, false
				if err := inner.run(step.children); err != nil {
					return err
				}
			}
			continue
		}
		if line == "@endfor" {
			return cssApplyError(i+1, "@endfor 没有对应的 @each")
		}

		if strings.HasPrefix(line, "@if ") {
			name := strings.TrimSpace(strings.TrimPrefix(line, "@if "))
			v, ok := p.vars[name]
			if !ok {
				return cssApplyError(i+1, "@if 引用了未提供的变量 %q", name)
			}
			p.used[name] = true

			inner := *p
			inner.lenientLoop = false
			if !truthy(v) {
				// 关闭的分支仍逐项展开和校验，跳过无用的规则拼接与去重。
				inner.buckets = DiscardCSS()
			}
			if err := inner.run(step.children); err != nil {
				return err
			}
			continue
		}
		if line == "@endif" {
			return cssApplyError(i+1, "@endif 没有对应的 @if")
		}

		if strings.HasPrefix(line, "@keyframes ") {
			braceAt := blockBraceAt(line)

			name, _, err := p.expandVars(strings.TrimSpace(strings.TrimPrefix(line[:braceAt], "@keyframes ")))
			if err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			if name == "" {
				return cssApplyError(i+1, "@keyframes 缺少名称")
			}
			frames, err := p.expandBlockLines(step.decls)
			if err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			p.buckets.AddKeyframesDecls(name, frames)
			continue
		}

		if strings.HasPrefix(line, "@property ") {
			braceAt := blockBraceAt(line)
			name := strings.TrimSpace(strings.TrimPrefix(line[:braceAt], "@property "))
			if name == "" {
				return cssApplyError(i+1, "@property 缺少名称")
			}
			decls, err := p.expandBlockLines(step.decls)
			if err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			for _, decl := range decls {
				if err := validatePropertyDescriptor(decl); err != nil {
					return cssApplyError(i+1, "%v", err)
				}
			}
			p.buckets.AddPropertyDecls(name, decls)
			continue
		}

		if strings.HasPrefix(line, "@media") {
			inner := *p
			inner.mediaBP, inner.lenientLoop = step.mediaBP, false
			if inner.mediaBP == "" {
				expandedLine, _, err := p.expandVars(line)
				if err != nil {
					return cssApplyError(i+1, "%v", err)
				}
				inner.mediaBP, err = mediaBreakpointOf(expandedLine)
				if err != nil {
					return cssApplyError(i+1, "%v", err)
				}
			}
			if err := inner.run(step.children); err != nil {
				return err
			}
			continue
		}

		if name, ok := bucketDirective(line); ok {

			if p.mediaBP != "" {
				return cssApplyError(i+1, "%s 不能写在 @media 块内（容器查询与视口断点是两套档位，混用会互相打架）", name)
			}
			braceAt := blockBraceAt(line)
			if braceAt <= 0 {
				return cssApplyError(i+1, "%s 缺少规则块（写成「%s … { 声明 }」）", name, name)
			}
			head := strings.TrimSpace(line[:braceAt])
			decls, err := p.parseDecls(step.decls)
			if err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			if err := p.applyBucketQuery(name, strings.TrimSpace(strings.TrimPrefix(head, name)), decls); err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			continue
		}

		selector := strings.TrimSpace(line[:blockBraceAt(line)])
		decls, err := p.parseDecls(step.decls)
		if err != nil {
			return cssApplyError(i+1, "%v", err)
		}

		if strings.HasPrefix(selector, "@global") {
			global, _, err := p.expandVars(strings.TrimSpace(strings.TrimPrefix(selector, "@global")))
			if err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			if global == "" {
				return cssApplyError(i+1, "@global 缺少选择器")
			}
			if !isSafeCSSSelector(global) {
				return cssApplyError(i+1, "@global 选择器含非法字符：%q", global)
			}
			bp := p.mediaBP
			if bp == "" {
				bp = BreakpointDesktop
			}
			p.buckets.AddGlobal(bp, global, decls)
			continue
		}

		expanded, empty, err := p.expandVars(selector)
		if err != nil {
			return cssApplyError(i+1, "%v", err)
		}
		if empty {
			return cssApplyError(i+1, "选择器里的变量取到空值：%q", selector)
		}
		selector = expanded
		// @hover / @active 是样式桶专用指令；校验的是指令后的真实选择器，
		// 不是带前缀的整串。
		selForCheck := selector
		for _, directive := range []string{"@hover ", "@local-hover ", "@active ", "@starting-style "} {
			if strings.HasPrefix(selForCheck, directive) {
				selForCheck = strings.TrimSpace(strings.TrimPrefix(selForCheck, directive))
				break
			}
		}
		if !isSafeCSSSelector(selForCheck) {
			return cssApplyError(i+1, "选择器含非法字符：%q", selForCheck)
		}

		if !strings.Contains(selector, "&") {
			return cssApplyError(i+1, "选择器必须含 &（& 会被替换成该组件实例的作用域），或用 @global 显式声明全局规则，got %q", selector)
		}

		scoped := replaceAmp(selector, p.scope)
		switch {

		case strings.HasPrefix(selector, "@hover "), strings.HasPrefix(selector, "@local-hover "):
			directive, rawSel, _ := strings.Cut(selector, " ")
			rawSel = strings.TrimSpace(rawSel)
			if err := requireBucketPseudo(rawSel, directive, ":hover", ":focus"); err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			scoped = replaceAmp(rawSel, p.scope)
			if directive == "@local-hover" {
				p.buckets.AddLocalHover(scoped, decls)
			} else {
				p.buckets.AddHover(scoped, decls)
			}
		case strings.HasPrefix(selector, "@active "):
			rawSel := strings.TrimSpace(strings.TrimPrefix(selector, "@active"))
			if err := requireBucketPseudo(rawSel, "@active", ":active"); err != nil {
				return cssApplyError(i+1, "%v", err)
			}
			scoped = replaceAmp(rawSel, p.scope)
			p.buckets.AddActive(scoped, decls)
		case strings.HasPrefix(selector, "@starting-style "):
			scoped = replaceAmp(strings.TrimSpace(strings.TrimPrefix(selector, "@starting-style")), p.scope)
			p.buckets.AddStartingStyle(scoped, decls)
		default:
			bp := p.mediaBP
			if bp == "" {
				bp = BreakpointDesktop
			}
			p.buckets.Add(bp, scoped, decls)
		}
	}
	return nil
}

func blockBraceAt(line string) int {
	if strings.HasSuffix(line, "{") {
		return len(line) - 1
	}
	return strings.Index(line, "{")
}

// requireBucketPseudo 确保 @hover / @active 桶的每个顶层逗号分支都显式携带对应的伪类，
// 防止漏写 :hover / :active 导致悬停或按压样式变成常驻样式。
func requireBucketPseudo(sel, bucket string, pseudos ...string) error {
	for _, part := range splitTopLevelCommas(sel) {
		matched := false
		for _, pseudo := range pseudos {
			if strings.Contains(part, pseudo) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("%s 选择器缺少 %s 伪类（%s 只决定输出桶，不会自动补伪类）：%q",
				bucket, strings.Join(pseudos, "/"), bucket, part)
		}
	}
	return nil
}

func splitTopLevelCommas(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				if part := strings.TrimSpace(s[start:i]); part != "" {
					out = append(out, part)
				}
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		out = append(out, tail)
	}
	return out
}

func mediaBreakpointOf(header string) (string, error) {
	idx := strings.Index(header, "max-width")
	if idx < 0 {
		return "", fmt.Errorf("只支持 max-width 断点（桌面优先），got %q", header)
	}
	nums := strings.TrimRight(strings.TrimSpace(header[idx+len("max-width"):]), " {)")
	nums = strings.TrimPrefix(strings.TrimSpace(nums), ":")
	nums = strings.TrimSuffix(strings.TrimSpace(nums), "px")
	var px int
	if _, err := fmt.Sscanf(strings.TrimSpace(nums), "%d", &px); err != nil {
		return "", fmt.Errorf("看不懂断点宽度: %q", header)
	}

	switch px {
	case 1024:
		return BreakpointTablet, nil
	case 767:
		return BreakpointMobile, nil
	}
	return "", fmt.Errorf("断点 %dpx 不在既有档位（1024 / 767），请复用现有断点", px)
}

func (p *cssSourceParser) parseDecls(parts []string) ([]string, error) {
	var decls []string

	var cond []bool
	active := func() bool {
		for _, ok := range cond {
			if !ok {
				return false
			}
		}
		return true
	}

	for _, one := range parts {
		d := strings.TrimSpace(one)
		if d == "" {
			continue
		}
		if strings.HasPrefix(d, "@if ") {
			name := strings.TrimSpace(strings.TrimPrefix(d, "@if "))
			v, ok := p.vars[name]
			if !ok {
				return nil, fmt.Errorf("@if 引用了未提供的变量 %q", name)
			}
			p.used[name] = true
			cond = append(cond, truthy(v))
			continue
		}
		if d == "@endif" {
			if len(cond) == 0 {
				return nil, fmt.Errorf("@endif 没有对应的 @if")
			}
			cond = cond[:len(cond)-1]
			continue
		}

		if !active() {
			if _, _, err := p.expandVars(d); err != nil {
				return nil, err
			}
			continue
		}

		if strings.HasPrefix(d, "@need-keyframes ") {

			raw := strings.TrimSpace(strings.TrimPrefix(d, "@need-keyframes "))
			name, _, err := p.expandVars(raw)
			if err != nil {
				return nil, err
			}
			if name == "" {
				return nil, fmt.Errorf("@need-keyframes 缺少名称")
			}
			p.buckets.NeedKeyframes(name)
			continue
		}

		switch d {
		case "@focus-outline":
			decls = append(decls, "outline: 2px solid var(--sky-c-primary, #2563eb)", "outline-offset: 2px")
			continue
		case "@focus-ring":
			decls = append(decls, FocusRingDecls()...)
			continue
		case "@focus-transition":
			decls = append(decls, FocusTransitionDecl())
			continue
		case "@sr-only":
			decls = append(decls, SROnlyDecls()...)
			continue
		}
		expanded, empty, err := p.expandVars(d)
		if err != nil {
			return nil, err
		}

		if empty {
			continue
		}

		for piece := range strings.SplitSeq(expanded, ";") {
			piece = strings.TrimSpace(piece)
			if piece == "" {
				continue
			}
			if !strings.Contains(piece, ":") {
				return nil, fmt.Errorf("看不懂这条声明：%q", piece)
			}
			decls = append(decls, piece)
		}
	}
	if len(cond) != 0 {
		return nil, fmt.Errorf("@if 没有对应的 @endif")
	}
	for _, d := range decls {
		if err := validateCSSDecl(d); err != nil {
			return nil, err
		}
	}
	return decls, nil
}

// validateCSSDecl 是声明进入样式桶前的唯一校验：属性必须在白名单，
// @property 的 descriptor 必须写成「name: value;」。缺分号时浏览器整条规则作废、
// 自定义属性不注册（计数 / 角度插值静默失效），而样式源本身解析通过 —— 必须在
// 编译期拦住，不能等产物到浏览器里才发现问题。
func validatePropertyDescriptor(decl string) error {
	trimmed := strings.TrimSpace(decl)
	if trimmed == "" {
		return fmt.Errorf("空的 @property descriptor")
	}
	if !strings.HasSuffix(trimmed, ";") {
		return fmt.Errorf("@property descriptor 必须以分号结尾（写成「syntax: \"<integer>\";」），got %q", trimmed)
	}
	body := strings.TrimSpace(strings.TrimSuffix(trimmed, ";"))
	idx := strings.Index(body, ":")
	if idx <= 0 {
		return fmt.Errorf("@property descriptor 要写成「name: value;」，got %q", trimmed)
	}
	name := strings.TrimSpace(body[:idx])
	if strings.TrimSpace(body[idx+1:]) == "" {
		return fmt.Errorf("@property descriptor 要写成「name: value;」且值不能为空，got %q", trimmed)
	}
	switch name {
	case "syntax", "initial-value", "inherits":
		return nil
	}
	return fmt.Errorf("%q 不是合法的 @property descriptor（只允许 syntax / initial-value / inherits）", name)
}

// 值不得含能提前结束声明或规则块的字符。属性名与值分开报告，便于定位。
func validateCSSDecl(decl string) error {
	idx := strings.Index(decl, ":")
	if idx <= 0 {
		return fmt.Errorf("声明缺少属性名：%q", decl)
	}
	prop := strings.TrimSpace(decl[:idx])
	value := strings.TrimSpace(decl[idx+1:])
	if !isSafeDeclProp(prop) {
		return fmt.Errorf("CSS 属性 %q 不在白名单", prop)
	}
	if !isSafeCSSDeclValue(value) {
		return fmt.Errorf("属性 %q 的值含非法字符：%q", prop, value)
	}
	if prop == "contain" && value != "layout" {
		return fmt.Errorf("属性 contain 只接受 layout：%q", value)
	}
	return nil
}

func (p *cssSourceParser) expandVars(s string) (out string, empty bool, err error) {
	if !strings.Contains(s, "{{") {
		return s, false, nil
	}
	var sb strings.Builder
	rest := s
	consumed := 0
	for {
		i := strings.Index(rest, "{{")
		if i < 0 {
			sb.WriteString(rest)
			break
		}
		j := strings.Index(rest[i:], "}}")
		if j < 0 {
			return "", false, fmt.Errorf("变量占位没有闭合：%q", s)
		}
		sb.WriteString(rest[:i])
		name := strings.TrimSpace(rest[i+2 : i+j])
		val, ok := p.vars[name]
		if !ok && p.loopVars != nil {

			val, ok = p.loopVars[name]
		}
		if !ok && p.lenientLoop && strings.Contains(name, ".") {

			val, ok = "x", true
		}
		if !ok {
			return "", false, fmt.Errorf("样式源引用了未提供的变量 %q（声明：%q）", name, s)
		}
		// 单值变量（出现在声明值、选择器等语句片段中）禁含分号；
		// 独占一条语句的多声明变量（如 {{decls}}）由后续声明白名单逐条校验。
		abs := consumed + i
		segStart := 0
		if k := strings.LastIndexAny(s[:abs], ";{}"); k >= 0 {
			segStart = k + 1
		}
		if strings.Contains(val, ";") && strings.TrimSpace(s[segStart:abs]) != "" {
			return "", false, fmt.Errorf("样式变量 %q 含非法分号（单值变量不得注入多条声明）", name)
		}
		p.used[name] = true
		if strings.TrimSpace(val) == "" {
			empty = true
		}
		advance := i + j + 2
		if consumed == 0 && i == 0 && advance == len(s) {
			return val, empty, nil
		}
		sb.WriteString(val)
		rest = rest[advance:]
		consumed += advance
	}
	return sb.String(), empty, nil
}

func parseEachSpec(spec string) (varName, listName string, ok bool) {
	idx := strings.Index(spec, " in ")
	if idx < 0 {
		return "", "", false
	}
	varName = strings.TrimSpace(spec[:idx])
	listName = strings.TrimSpace(spec[idx+len(" in "):])
	if varName == "" || listName == "" || strings.ContainsAny(varName, ". ") {
		return "", "", false
	}
	return varName, listName, true
}

func collectCondBlock(lines []string, start int) (body string, next int, err error) {
	depth := 1
	var buf []string
	for i := start + 1; i < len(lines); i++ {
		t := strings.TrimSpace(stripCSSComment(lines[i]))
		switch {
		case strings.HasPrefix(t, "@if "), strings.HasPrefix(t, "@each "):
			depth++
		case t == "@endif", t == "@endfor":
			depth--
			if depth == 0 {
				return strings.Join(buf, "\n"), i + 1, nil
			}
		}
		buf = append(buf, lines[i])
	}
	return "", start, fmt.Errorf("条件块没有对应的结束标记（@endif / @endfor）")
}

func BoolVar(v bool) string {
	if v {
		return "1"
	}
	return ""
}

func (p *cssSourceParser) expandBlockLines(lines []string) ([]string, error) {
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		expanded, empty, err := p.expandVars(ln)
		if err != nil {
			return nil, err
		}
		if empty {
			if p.lenientLoop {

				continue
			}
			return nil, fmt.Errorf("块内变量取到空值：%q", ln)
		}
		out = append(out, expanded)
	}
	return out, nil
}

func frameLines(body string) []string {
	var frames []string
	for _, ln := range strings.Split(body, "\n") {
		if s := strings.TrimSpace(ln); s != "" {
			frames = append(frames, s)
		}
	}
	return frames
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "0", "false", "no", "off":
		return false
	}
	return true
}

func collectBlock(lines []string, start int, firstLine string, braceAt int) (string, int, error) {
	if braceAt < 0 || braceAt >= len(firstLine) {
		return "", start, fmt.Errorf("规则块缺少起始花括号")
	}
	block := firstLine[braceAt:]
	depth := strings.Count(block, "{") - strings.Count(block, "}")
	var buf []string

	rest := strings.TrimSpace(firstLine[braceAt+1:])
	if rest != "" && rest != "}" {
		buf = append(buf, strings.TrimSuffix(rest, "}"))
	}
	if depth == 0 {
		return strings.Join(buf, "\n"), start + 1, nil
	}
	for i := start + 1; i < len(lines); i++ {
		raw := lines[i]
		if depth == 1 && strings.TrimSpace(raw) == "}" {
			return strings.Join(buf, "\n"), i + 1, nil
		}
		buf = append(buf, raw)
		depth += strings.Count(raw, "{") - strings.Count(raw, "}")
		if depth == 0 {
			return strings.Join(buf, "\n"), i + 1, nil
		}
	}
	return "", start, fmt.Errorf("花括号没有闭合")
}

func replaceAmp(selector, scope string) string {
	return strings.ReplaceAll(selector, "&", scope)
}

func stripCSSComments(s string) string {
	if !strings.Contains(s, "/*") {
		return s
	}
	var sb strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			sb.WriteString(s)
			return sb.String()
		}
		sb.WriteString(s[:i])
		rest := s[i:]
		j := strings.Index(rest, "*/")
		if j < 0 {
			sb.WriteString(rest)
			return sb.String()
		}
		s = rest[j+2:]
	}
}

func stripCSSComment(line string) string {
	for {
		start := strings.Index(line, "/*")
		if start < 0 {
			return line
		}
		end := strings.Index(line[start:], "*/")
		if end < 0 {
			return line[:start]
		}
		line = line[:start] + line[start+end+2:]
	}
}

func bucketDirective(line string) (string, bool) {
	for _, d := range []string{"@hovernone", "@container", "@theme", "@style"} {
		if strings.HasPrefix(line, d+" ") || strings.HasPrefix(line, d+"(") {
			return d, true
		}
	}
	return "", false
}

func (p *cssSourceParser) applyBucketQuery(name, args string, decls []string) error {
	switch name {
	case "@hovernone":
		sel, err := p.bucketSelector(args)
		if err != nil {
			return err
		}
		p.buckets.AddHoverNone(sel, decls)
	case "@container":
		condition, tail, err := cutParen(args)
		if err != nil {
			return err
		}
		if !isSafeContainerCondition(condition) {
			return fmt.Errorf("容器查询条件非法：%q（形如 \"(width >= 480px)\"）", condition)
		}
		sel, err := p.bucketSelector(tail)
		if err != nil {
			return err
		}
		p.buckets.AddContainer(condition, sel, decls)
	case "@theme", "@style":
		tokens, tail, err := cutTokens(args, 3)
		if err != nil {
			return err
		}
		if !isSafeContainerName(tokens[0]) {
			return fmt.Errorf("容器名非法：%q", tokens[0])
		}
		if !isSafeQueryProp(tokens[1]) {
			return fmt.Errorf("查询属性非法：%q（须为 -- 开头的自定义属性）", tokens[1])
		}
		if !isSafeQueryValue(tokens[2]) {
			return fmt.Errorf("查询值非法：%q", tokens[2])
		}
		sel, err := p.bucketSelector(tail)
		if err != nil {
			return err
		}
		if name == "@theme" {
			p.buckets.AddThemeQuery(tokens[0], tokens[1], tokens[2], sel, decls)
		} else {
			p.buckets.AddStyleQuery(tokens[0], tokens[1], tokens[2], sel, decls)
		}
	}
	return nil
}

func (p *cssSourceParser) bucketSelector(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("缺少选择器")
	}
	sel, empty, err := p.expandVars(raw)
	if err != nil {
		return "", err
	}
	if empty {
		return "", fmt.Errorf("选择器里的变量取到空值：%q", raw)
	}
	if !isSafeCSSSelector(sel) {
		return "", fmt.Errorf("选择器含非法字符：%q", sel)
	}
	if !strings.Contains(sel, "&") {
		return "", fmt.Errorf("选择器必须以 & 开头（& 会被替换成该组件实例的作用域），got %q", sel)
	}
	return replaceAmp(sel, p.scope), nil
}

func cutParen(s string) (condition, rest string, err error) {
	if !strings.HasPrefix(s, "(") {
		return "", "", fmt.Errorf("@container 的条件要以 ( 开头（如 (width >= 480px)），got %q", s)
	}
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[:i+1], strings.TrimSpace(s[i+1:]), nil
			}
		}
	}
	return "", "", fmt.Errorf("@container 的条件括号没有闭合：%q", s)
}

func cutTokens(s string, n int) (tokens []string, rest string, err error) {
	rest = strings.TrimSpace(s)
	for len(tokens) < n {
		if rest == "" {
			return nil, "", fmt.Errorf("参数不足，需要 %d 个（容器名 属性 值），got %q", n, s)
		}
		i := strings.IndexAny(rest, " \t")
		if i < 0 {
			tokens = append(tokens, rest)
			rest = ""
			break
		}
		tokens = append(tokens, rest[:i])
		rest = strings.TrimSpace(rest[i+1:])
	}
	return tokens, rest, nil
}

// ReportCSSCompileFailure 记录组件样式模板解析失败并降级跳过该组件样式（不 panic）：
// 非法输入在 ValidateSpec 已拦截，渲染期遇到遗留脏数据时不能让整页崩溃。
func ReportCSSCompileFailure(component string, err error) {
	logger.Scene("build").With("component", component).Error(err, "组件样式模板解析失败，已跳过该组件样式")
}
