package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// iframeSandboxAllowance 是 iframe sandbox 判据的例外白名单：默认空。
// 条目必须写 Reason + Owner；stale 校验要求文件与锚点真实命中一个当前站点，
// 清掉违规后必须同步删条目。
type iframeSandboxAllowance struct {
	File   string
	Anchor string
	Reason string
	Owner  string
}

var iframeSandboxAllowlist = []iframeSandboxAllowance{}

type iframeSite struct {
	File   string
	Anchor string
	Verdict string // "ok" | "missing" | "both"
}

var iframeTagRe = regexp.MustCompile(`(?is)<iframe\b[^>]*>`)
var iframeCreateRe = regexp.MustCompile(`createElement\(\s*['"]iframe['"]\s*\)`)
var iframeSandboxSetRe = regexp.MustCompile(`setAttribute\(\s*['"]sandbox['"]\s*,|\.sandbox\s*=`)
var quotedLiteralRe = regexp.MustCompile(`'([^']*)'|"([^"]*)"`)

// scanIframeTemplate 扫描模板文本里的 <iframe ...> 标签：必须有 sandbox，
// 且同一 sandbox 值不得同时含 allow-scripts 与 allow-same-origin。
func scanIframeTemplate(file, content string) []iframeSite {
	var sites []iframeSite
	for _, m := range iframeTagRe.FindAllStringIndex(content, -1) {
		tag := content[m[0]:m[1]]
		line := 1 + strings.Count(content[:m[0]], "\n")
		anchor := file + ":" + iframeLineNum(line)
		val, has := attrValue(tag, "sandbox")
		site := iframeSite{File: file, Anchor: anchor, Verdict: "ok"}
		if !has {
			site.Verdict = "missing"
		} else if strings.Contains(val, "allow-scripts") && strings.Contains(val, "allow-same-origin") {
			site.Verdict = "both"
		}
		sites = append(sites, site)
	}
	return sites
}

// scanIframeTS 扫描 TS/JS 里的 createElement('iframe')：之后必须设置 sandbox，
// 且同一字面量不得同时含 allow-scripts 与 allow-same-origin。
func scanIframeTS(file, content string) []iframeSite {
	var sites []iframeSite
	for _, m := range iframeCreateRe.FindAllStringIndex(content, -1) {
		line := 1 + strings.Count(content[:m[0]], "\n")
		anchor := file + ":" + iframeLineNum(line)
		end := m[1] + 600
		if end > len(content) {
			end = len(content)
		}
		window := content[m[1]:end]
		site := iframeSite{File: file, Anchor: anchor, Verdict: "ok"}
		if !iframeSandboxSetRe.MatchString(window) {
			site.Verdict = "missing"
			sites = append(sites, site)
			continue
		}
		// sandbox 赋值所在语句里的字符串字面量：单独一句里两个标志同时出现才算违规。
		sandboxAt := iframeSandboxSetRe.FindStringIndex(window)
		stmtEnd := len(window)
		if nl := strings.Index(window[sandboxAt[1]:], "\n"); nl >= 0 {
			stmtEnd = sandboxAt[1] + nl
		}
		stmt := window[sandboxAt[0]:stmtEnd]
		for _, lit := range quotedLiteralRe.FindAllStringSubmatch(stmt, -1) {
			v := lit[1]
			if v == "" {
				v = lit[2]
			}
			if strings.Contains(v, "allow-scripts") && strings.Contains(v, "allow-same-origin") {
				site.Verdict = "both"
			}
		}
		sites = append(sites, site)
	}
	return sites
}

func attrValue(tag, name string) (string, bool) {
	re := regexp.MustCompile(`(?is)\b` + regexp.QuoteMeta(name) + `\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	m := re.FindStringSubmatch(tag)
	if m == nil {
		return "", false
	}
	for _, v := range m[1:] {
		if v != "" {
			return v, true
		}
	}
	return "", true
}

func iframeLineNum(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func scanIframeSandboxSites(t *testing.T, root string) []iframeSite {
	t.Helper()
	var sites []iframeSite
	templateDirs := []string{
		"internal/templates",
		"pkg/view/ui/templates",
		"pkg/builder/editor/templates",
	}
	for _, dir := range templateDirs {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".html" && ext != ".jet" {
				return nil
			}
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			sites = append(sites, scanIframeTemplate(rel, string(raw))...)
			return nil
		})
		if err != nil {
			t.Fatalf("扫描模板 %s 失败: %v", dir, err)
		}
	}
	srcDirs := []string{
		"internal/templates/src",
		"pkg/view/ui/src",
		"pkg/builder/editor/src",
		"internal/module/workbench",
	}
	for _, dir := range srcDirs {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.Contains(filepath.ToSlash(path), "/assets/") {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".ts" && ext != ".js" {
				return nil
			}
			if strings.HasSuffix(path, ".d.ts") || strings.HasSuffix(path, ".test.cjs") {
				return nil
			}
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			sites = append(sites, scanIframeTS(filepath.ToSlash(rel), string(raw))...)
			return nil
		})
		if err != nil {
			t.Fatalf("扫描源码 %s 失败: %v", dir, err)
		}
	}
	return sites
}

func TestIframeSandboxGate(t *testing.T) {
	root := repoRoot(t)
	sites := scanIframeSandboxSites(t, root)
	if len(sites) == 0 {
		t.Fatal("未扫描到任何 iframe/创建点：扫描口径可能已失效（空转门禁）")
	}
	allowed := map[string]iframeSandboxAllowance{}
	for _, a := range iframeSandboxAllowlist {
		if a.Reason == "" || a.Owner == "" {
			t.Fatalf("iframe 白名单条目缺 Reason/Owner：%+v", a)
		}
		allowed[a.File+"@"+a.Anchor] = a
	}
	matched := map[string]bool{}
	var bad []iframeSite
	for _, s := range sites {
		if s.Verdict == "ok" {
			continue
		}
		key := s.File + "@" + s.Anchor
		if _, ok := allowed[key]; ok {
			matched[key] = true
			continue
		}
		bad = append(bad, s)
	}
	for _, s := range bad {
		switch s.Verdict {
		case "missing":
			t.Errorf("%s 的 iframe 缺少 sandbox 属性：预览/不可信内容必须在沙箱里", s.Anchor)
		case "both":
			t.Errorf("%s 的 iframe 同时含 allow-scripts 与 allow-same-origin：不透明源隔离失效", s.Anchor)
		}
	}
	for key := range allowed {
		if !matched[key] {
			t.Errorf("iframe 白名单条目 %s 已不再命中违规站点：请删除过期条目（stale 校验）", key)
		}
	}
}

func TestIframeSandboxGateNegativeCases(t *testing.T) {
	missing := scanIframeTemplate("a.html", `<iframe src="/p"></iframe>`)
	if len(missing) != 1 || missing[0].Verdict != "missing" {
		t.Fatalf("缺 sandbox 必须报 missing：%+v", missing)
	}
	both := scanIframeTemplate("b.html", `<iframe sandbox="allow-scripts allow-same-origin" src="/p"></iframe>`)
	if len(both) != 1 || both[0].Verdict != "both" {
		t.Fatalf("同时含两项必须报 both：%+v", both)
	}
	ok := scanIframeTemplate("c.html", `<iframe sandbox="allow-scripts" src="/p"></iframe>`)
	if len(ok) != 1 || ok[0].Verdict != "ok" {
		t.Fatalf("allow-scripts 单独使用应通过：%+v", ok)
	}
	tsMissing := scanIframeTS("x.ts", `var f = document.createElement('iframe'); doc.body.append(f);`)
	if len(tsMissing) != 1 || tsMissing[0].Verdict != "missing" {
		t.Fatalf("TS 创建 iframe 未设 sandbox 必须报 missing：%+v", tsMissing)
	}
	tsBoth := scanIframeTS("y.ts", `var f = document.createElement('iframe'); f.setAttribute('sandbox', 'allow-scripts allow-same-origin');`)
	if len(tsBoth) != 1 || tsBoth[0].Verdict != "both" {
		t.Fatalf("TS sandbox 同时含两项必须报 both：%+v", tsBoth)
	}
	tsOk := scanIframeTS("z.ts", `var f = document.createElement('iframe'); f.setAttribute('sandbox', srcdoc ? 'allow-scripts' : 'allow-same-origin');`)
	if len(tsOk) != 1 || tsOk[0].Verdict != "ok" {
		t.Fatalf("三元分支分别只给一个标志应通过：%+v", tsOk)
	}
}

// 白名单条目不允许长期存在：默认空；若因审计需要写入，必须有 Reason + Owner。
func TestIframeSandboxAllowlistShape(t *testing.T) {
	var files []string
	for _, a := range iframeSandboxAllowlist {
		files = append(files, a.File)
	}
	sort.Strings(files)
	if len(iframeSandboxAllowlist) > 0 {
		t.Logf("iframe sandbox 白名单（%d 条）：%v", len(iframeSandboxAllowlist), files)
	}
}
