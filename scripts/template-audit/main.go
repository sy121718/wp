// 从仓库根运行，统计模板源码候选项，不依赖应用构建或数据库。
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	json "go_wp/pkg/jsonx"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// 修改统计规则必须升级版本，禁止把不同口径的快照直接相减。
const version = "template-audit-v2"

var roots = []string{"internal/templates", "pkg/view/ui/templates", "internal/builder", "pkg/builder"}
var metrics = []string{"pre10", "pre20", "title", "list", "probe", "mixed", "csrf", "init", "dense", "single"}
var (
	comment     = regexp.MustCompile(`(?s)\{\*.*?\*\}`)
	extends     = regexp.MustCompile(`\{\{\s*extends\s+`)
	body        = regexp.MustCompile(`\{\{\s*block\s+body\s*\(.*?\}\}`)
	stop        = regexp.MustCompile(`<[a-zA-Z!]|\{\{\s*(?:yield|include)\b`)
	decl        = regexp.MustCompile(`\{\{\s*(\w+)\s*:=`)
	word        = regexp.MustCompile(`\w+`)
	titles      = regexp.MustCompile(`(?s)\{\{\s*block\s+(pageTitle|topbarTitle)\(\)\s*\}\}(.*?)\{\{\s*end\s*\}\}`)
	listSection = regexp.MustCompile(`<section\b[^>]*\sx-list-(?:card|filter)(?:\s|>)`)
	listYield   = regexp.MustCompile(`yield\s+list`)
	initGuard   = regexp.MustCompile(`\{\{\s*\w+\s*:=\s*(?:""|false|\d+)\s*\}\}\s*\{\{\s*if isset`)
)

type fileInfo struct {
	Category, Module, SHA256 string
	Hits                     map[string][]int `json:",omitempty"`
	Names                    []string         `json:",omitempty"`
	Pre, Max                 int              `json:",omitempty"`
}

type snapshot struct {
	Version, Head, Digest string
	StatusSHA256          string
	StatusEntries         int
	Files                 map[string]fileInfo
}

// 固定历史文本口径：行号指向命中处，不把文本候选直接判成缺陷。
func analyze(path string, raw []byte) fileInfo {
	f := fileInfo{SHA256: fmt.Sprintf("%x", sha256.Sum256(raw))}
	switch {
	case strings.HasPrefix(path, "pkg/view/ui/templates/"):
		f.Category = "ui"
	case strings.HasPrefix(path, "internal/templates/admin/"):
		f.Category = "admin-other"
	case strings.HasPrefix(path, "internal/templates/"):
		f.Category = "app-other"
	default:
		f.Category = "builder"
	}
	parts := strings.Split(path, "/")
	f.Module = parts[2]
	if f.Category == "admin-other" {
		f.Module = "(root)"
		if len(parts) > 4 {
			f.Module = parts[3]
		}
	}
	if f.Category == "ui" || f.Category == "builder" {
		f.Module = f.Category
	}
	if f.Category != "admin-other" {
		return f
	}
	s := comment.ReplaceAllStringFunc(string(raw), func(c string) string { return strings.Repeat("\n", strings.Count(c, "\n")) })
	if !extends.MatchString(s) {
		return f
	}
	f.Category = "page"
	f.Hits = map[string][]int{}
	hit := func(k string, pos int) { f.Hits[k] = append(f.Hits[k], 1+strings.Count(s[:pos], "\n")) }
	if b := body.FindStringIndex(s); b != nil {
		h := s[b[1]:]
		if end := stop.FindStringIndex(h); end != nil {
			h = h[:end[0]]
		}
		counts := map[string]int{}
		for _, w := range word.FindAllString(s, -1) {
			counts[w]++
		}
		for _, m := range decl.FindAllStringSubmatchIndex(h, -1) {
			f.Pre++
			name := h[m[2]:m[3]]
			pos := b[1] + m[0]
			if f.Pre == 10 {
				hit("pre10", pos)
			}
			if f.Pre == 20 {
				hit("pre20", pos)
			}
			if counts[name] == 1 {
				hit("single", pos)
				f.Names = append(f.Names, name)
			}
		}
	}
	if m := titles.FindAllStringSubmatchIndex(s, -1); len(m) == 2 {
		a, b := m[0], m[1]
		x, y := s[a[4]:a[5]], s[b[4]:b[5]]
		if s[a[2]:a[3]] != s[b[2]:b[3]] && strings.TrimSpace(x) == strings.TrimSpace(y) && !strings.Contains(x, "{{if") {
			hit("title", b[0])
		}
	}
	if i := strings.Index(s, `import "../partials/list_shell.html"`); i >= 0 && listSection.MatchString(s) && !listYield.MatchString(s) {
		hit("list", i)
	}
	if i := strings.Index(s, "canAccess("); i >= 0 && strings.Contains(s, "isset(.Buttons[") {
		hit("mixed", i)
		hit("mixed", strings.Index(s, "isset(.Buttons["))
	}
	for _, m := range initGuard.FindAllStringIndex(s, -1) {
		hit("init", m[0])
	}
	for i, l := range strings.Split(s, "\n") {
		if strings.Contains(l, "isset(canAccess)") {
			f.Hits["probe"] = append(f.Hits["probe"], i+1)
		}
		if strings.Contains(l, "csrf :=") {
			f.Hits["csrf"] = append(f.Hits["csrf"], i+1)
		}
		n := strings.Count(l, "{{")
		f.Max = max(f.Max, n)
		if n >= 10 {
			f.Hits["dense"] = append(f.Hits["dense"], i+1)
		}
	}
	return f
}

func scan() (snapshot, error) {
	r := snapshot{Version: version, Files: map[string]fileInfo{}}
	for _, root := range roots {
		start := len(r.Files)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				switch strings.ToLower(d.Name()) {
				case "testdata", "static", "vendor", "golden", "fixtures":
					return filepath.SkipDir
				}
				return nil
			}
			if ext := filepath.Ext(path); ext != ".html" && ext != ".jet" {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("非普通模板文件：%s", path)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !utf8.Valid(raw) {
				return fmt.Errorf("非 UTF-8：%s", path)
			}
			path = filepath.ToSlash(path)
			r.Files[path] = analyze(path, raw)
			return nil
		})
		if err != nil {
			return r, err
		}
		if start == len(r.Files) {
			return r, fmt.Errorf("未发现模板：%s", root)
		}
	}
	r.Digest = digest(r.Files)
	return r, nil
}

// JSON 对字符串键排序，摘要涵盖路径、原始内容指纹和命中明细，不受 HEAD 变化影响。
func digest(files map[string]fileInfo) string {
	data, _ := json.Marshal(files)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type totals map[string]int

func (t totals) add(f fileInfo) {
	t["pages"]++
	for _, k := range metrics {
		if len(f.Hits[k]) > 0 {
			t[k]++
		}
	}
	t["names"] += len(f.Names)
	t["max"] = max(t["max"], f.Max)
}

func summary(r snapshot) totals {
	groups := map[string]int{}
	modules := map[string]totals{}
	all := totals{}
	for _, f := range r.Files {
		groups[f.Category]++
		if f.Category != "page" {
			continue
		}
		if modules[f.Module] == nil {
			modules[f.Module] = totals{}
		}
		modules[f.Module].add(f)
		all.add(f)
	}
	fmt.Printf("%s HEAD=%s digest=%s files=%d %v\n", r.Version, r.Head, r.Digest, len(r.Files), groups)
	fmt.Printf("| module | pages | %s | names | max |\n", strings.Join(metrics, " | "))
	fmt.Println("|" + strings.Repeat("---|", len(metrics)+4))
	printRow := func(name string, t totals) {
		fmt.Printf("| %s | %d |", name, t["pages"])
		for _, k := range metrics {
			fmt.Printf(" %d |", t[k])
		}
		fmt.Printf(" %d | %d |\n", t["names"], t["max"])
	}
	for _, m := range keys(modules) {
		printRow(m, modules[m])
	}
	printRow("total", all)
	return all
}

func keys[T any](m map[string]T) []string {
	var a []string
	for k := range m {
		a = append(a, k)
	}
	slices.Sort(a)
	return a
}

func changes(old, now snapshot) []string {
	var lines []string
	for _, p := range keys(old.Files) {
		a := old.Files[p]
		b, ok := now.Files[p]
		if !ok {
			lines = append(lines, "- "+p)
		} else if a.SHA256 != b.SHA256 {
			lines = append(lines, fmt.Sprintf("~ %s %v -> %v", p, a.Hits, b.Hits))
		}
	}
	for _, p := range keys(now.Files) {
		if _, ok := old.Files[p]; !ok {
			lines = append(lines, "+ "+p)
		}
	}
	return lines
}

func readBaseline(path string) (snapshot, error) {
	var b snapshot
	data, err := os.ReadFile(path)
	if err != nil {
		return b, err
	}
	if err = json.Unmarshal(data, &b); err != nil {
		return b, err
	}
	if b.Version != version {
		return b, fmt.Errorf("基线 %s 使用 %s，当前使用 %s。请用 -out 另存同版本快照后再比较", path, b.Version, version)
	}
	if len(b.Files) == 0 || b.Digest != digest(b.Files) {
		return b, fmt.Errorf("基线文件数量或摘要不符：%s", path)
	}
	return b, nil
}

func run() error {
	out := flag.String("out", "", "新建 JSON 快照（不覆盖）")
	before := flag.String("before", "", "与指定 JSON 基线比较")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("请在仓库根目录运行，不接受位置参数")
	}
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return err
	}
	r, err := scan()
	if err != nil {
		return err
	}
	r.Head = strings.TrimSpace(string(head))
	// 仅记录状态摘要，避免把无关工作区路径写入交付物。
	status, err := exec.Command("git", "status", "--porcelain=v1", "--untracked-files=all").Output()
	if err != nil {
		return err
	}
	r.StatusSHA256 = fmt.Sprintf("%x", sha256.Sum256(status))
	r.StatusEntries = strings.Count(string(status), "\n")
	now := summary(r)
	if *before != "" {
		b, err := readBaseline(*before)
		if err != nil {
			return err
		}
		old := totals{}
		for _, f := range b.Files {
			if f.Category == "page" {
				old.add(f)
			}
		}
		fmt.Printf("对比 %s，文件数变化 %+d\n", b.Digest, len(r.Files)-len(b.Files))
		for _, k := range append([]string{"pages", "names", "max"}, metrics...) {
			fmt.Printf("%s %d -> %d (%+d)\n", k, old[k], now[k], now[k]-old[k])
		}
		for _, l := range changes(b, r) {
			fmt.Println(l)
		}
	}
	if *out != "" {
		f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		data, err := json.MarshalIndent(r, "", "  ")
		if err == nil {
			_, err = f.Write(append(data, '\n'))
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
