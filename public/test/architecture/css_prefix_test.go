package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// CSS 前缀成对门禁。
//
// 为什么需要：前缀缺失是**静默失效**——Safari 不认识未加前缀的属性时整条声明被丢弃，
// 页面不报错、日志干净，只是控件看起来"没生效"。这类问题只能靠静态判据兜住。
//
// 判据：同一个规则块内，需要前缀的属性必须同时出现标准写法与 `-webkit-` 写法。
// 按**规则块**而不是按文件比对：一个文件里某处写全了，不能替另一处漏写的兜底。
//
// 判据表只登记**本项目浏览器基线内仍然必需**的属性：
//
//	后台基线 Chrome/Edge 110、Safari 16.4、Firefox 110
//	前台基线 Chrome 90、Safari 15.0、Firefox 90
//
// `clip-path` 在 Safari 15 起无前缀可用，因此**不**登记；`mask` / `user-select` /
// `appearance` / `backdrop-filter` 在基线内仍需要 `-webkit-`。

// cssPrefixRequirements 是「属性 → 需要 -webkit- 的原因」。
// 新增属性前先确认基线：不需要前缀的属性登记进来只会制造噪声。
var cssPrefixRequirements = map[string]string{
	"user-select":      "Safari 基线内只认 -webkit-user-select",
	"appearance":       "Safari 15 仍只认 -webkit-appearance",
	"mask":             "Safari 基线内只认 -webkit-mask",
	"mask-image":       "Safari 基线内只认 -webkit-mask-image",
	"mask-position":    "Safari 基线内只认 -webkit-mask-position",
	"mask-repeat":      "Safari 基线内只认 -webkit-mask-repeat",
	"mask-size":        "Safari 基线内只认 -webkit-mask-size",
	"backdrop-filter":  "Safari 基线内只认 -webkit-backdrop-filter",
	"text-size-adjust": "移动端 Safari 只认 -webkit-text-size-adjust",
	"box-orient":       "旧版 WebKit 的 -webkit-box 布局配套属性",
}

// cssPrefixScanRoots 是要扫的 CSS 源树；vendor 是上游原样文件，生成物不参与。
var cssPrefixScanRoots = []string{
	filepath.Join("pkg", "builder", "components"),
	filepath.Join("internal", "builder", "extensions"),
	filepath.Join("pkg", "view", "ui", "assets"),
	filepath.Join("internal", "templates", "static"),
}

// 前缀可选；属性名从第二组取。一行多条声明时按 `;` 切开后逐条匹配。
var cssDeclPrefixRe = regexp.MustCompile(`(-[a-z]+-)?([a-z][a-z-]*)\s*:`)

func TestComponentCSSHasWebkitPrefixPairs(t *testing.T) {
	root := repoRoot(t)
	scanned := 0
	var violations []string

	for _, relRoot := range cssPrefixScanRoots {
		base := filepath.Join(root, relRoot)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if info.Name() == "vendor" || info.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			name := info.Name()
			if !strings.HasSuffix(name, ".css") || strings.HasSuffix(name, ".min.css") {
				return nil
			}
			scanned++

			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				return rerr
			}
			body, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			violations = append(violations, scanCSSPrefixBlocks(filepath.ToSlash(rel), string(body))...)
			return nil
		})
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", relRoot, err)
		}
	}

	if scanned < 40 {
		t.Fatalf("只扫描到 %d 个 CSS 文件（预期 ≥40）：目录结构变了或扫描器空转", scanned)
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		t.Errorf("CSS 前缀未成对（%d 处）：\n  %s\n修法：在同一规则块内补 `-webkit-<属性>` 声明，标准写法保留在后。",
			len(violations), strings.Join(violations, "\n  "))
	}
}

// scanCSSPrefixBlocks 按最内层规则块判定前缀是否成对。
//
// 只看大括号层级：DSL 的 `@if/@each` 不带大括号，会被并进同一块 —— 这正是想要的：
// 一个分支补了前缀、另一个分支漏了，不能算通过。
func scanCSSPrefixBlocks(rel, source string) []string {
	text := stripCSSCommentsKeepingLines(source)
	var out []string

	for _, block := range cssRuleBlocks(text) {
		present := map[string]bool{}
		type declAt struct {
			line int
			decl string
		}
		var decls []declAt

		// 块正文按 `;` 切声明，同时跟踪行号（块首行可能自带声明）。
		line := block.line
		start := 0
		push := func(chunk string, at int) {
			if strings.TrimSpace(chunk) == "" {
				return
			}
			decls = append(decls, declAt{line: at, decl: chunk})
		}
		chunkLine := line
		for i := 0; i < len(block.body); i++ {
			switch block.body[i] {
			case '\n':
				line++
			case ';':
				push(block.body[start:i], chunkLine)
				start = i + 1
				chunkLine = line
			}
		}
		push(block.body[start:], chunkLine)

		for _, d := range decls {
			for _, m := range cssDeclPrefixRe.FindAllStringSubmatch(d.decl, -1) {
				present[(m[1] + m[2])] = true
			}
		}
		for _, d := range decls {
			for _, m := range cssDeclPrefixRe.FindAllStringSubmatch(d.decl, -1) {
				prefix, prop := m[1], m[2]
				if prefix != "" {
					continue
				}
				reason, need := cssPrefixRequirements[prop]
				if !need || present["-webkit-"+prop] {
					continue
				}
				out = append(out, rel+":"+itoa(d.line)+" `"+compactDecl(d.decl)+"` 缺少 `-webkit-"+prop+"`（"+reason+"）")
			}
		}
	}
	return out
}

// cssBlock 是一条最内层规则块：起始行号 + 块内正文。
type cssBlock struct {
	line int
	body string
}

// cssRuleBlocks 按大括号层级切出最内层块。
func cssRuleBlocks(text string) []cssBlock {
	var blocks []cssBlock
	depth, startLine, startIdx, line := 0, 1, 0, 1
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			line++
		case '{':
			if depth == 0 {
				startLine, startIdx = line, i+1
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 {
					blocks = append(blocks, cssBlock{line: startLine, body: text[startIdx:i]})
				}
			}
		}
	}
	return blocks
}

// stripCSSCommentsKeepingLines 去注释但保留换行，避免行号偏移。
func stripCSSCommentsKeepingLines(src string) string {
	var sb strings.Builder
	for {
		i := strings.Index(src, "/*")
		if i < 0 {
			sb.WriteString(src)
			return sb.String()
		}
		sb.WriteString(src[:i])
		rest := src[i:]
		j := strings.Index(rest, "*/")
		if j < 0 {
			sb.WriteString(rest)
			return sb.String()
		}
		sb.WriteString(strings.Repeat("\n", strings.Count(rest[:j+2], "\n")))
		src = rest[j+2:]
	}
}

func compactDecl(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// TestCSSPrefixScannerDetectsCases 是判据自测：扫描器误判是双向损失
// （多判 = 合法写法永久挂红，少判 = 真问题混过去）。
func TestCSSPrefixScannerDetectsCases(t *testing.T) {
	missing := []string{
		".a {\n  user-select: none;\n}",
		".a {\n  appearance: none;\n}\n.b {\n  -webkit-appearance: none;\n  appearance: none;\n}",
		".a { user-select: none; }",
	}
	for _, src := range missing {
		if got := scanCSSPrefixBlocks("t.css", src); len(got) == 0 {
			t.Errorf("应检出缺前缀，实际通过：%q", src)
		}
	}

	ok := []string{
		".a {\n  -webkit-user-select: none;\n  user-select: none;\n}",
		// 不同规则块各自成对：整文件视角会误判为"已配"，块视角才对。
		".a {\n  -webkit-user-select: none;\n  user-select: none;\n}\n.b {\n  -webkit-user-select: none;\n  user-select: none;\n}",
		// 不需要前缀的属性不应报错。
		".a {\n  clip-path: inset(50%);\n}",
	}
	for _, src := range ok {
		if got := scanCSSPrefixBlocks("t.css", src); len(got) != 0 {
			t.Errorf("合法写法被误判为缺前缀：%q → %v", src, got)
		}
	}

	// 关键边界：一处写全、另一处漏写，必须只报漏的那一处。
	mixed := ".a {\n  -webkit-user-select: none;\n  user-select: none;\n}\n.b {\n  user-select: none;\n}"
	if got := scanCSSPrefixBlocks("t.css", mixed); len(got) != 1 {
		t.Fatalf("块级判定失效：期望恰好 1 处违规，实际 %d 处 → %v", len(got), got)
	}
}
