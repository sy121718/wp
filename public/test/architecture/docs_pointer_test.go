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

const docsPointerBudget = 0

// 只校验完整的仓库 docs 路径。压缩包清单和外部 URL 中的子目录不属于仓库根。
var docsPointerPattern = regexp.MustCompile(`(?:(?:^|[^\pL\pN._/-])(?:/|(?:\.\.?/)+)|^|[^a-zA-Z0-9._/-])(docs/[A-Za-z0-9._/-]+)`)

// Markdown 行内链接目标：只把链接目标里的无前缀 .md 当相对指针，正文里提到文件名不算。
var markdownLinkPattern = regexp.MustCompile(`\]\(([^()\s]+)\)`)

func TestNoDanglingDocsPointers(t *testing.T) {
	dangling := scanDanglingDocsPointers(t, repoRoot(t))
	for i, item := range dangling {
		if i >= 20 {
			break
		}
		t.Logf("死指针 %s", item)
	}
	if len(dangling) > docsPointerBudget {
		t.Fatalf("指向已删除文档的引用变多了：现在 %d 处，预算 %d；请在本文件里同步下调 docsPointerBudget", len(dangling), docsPointerBudget)
	}
	if len(dangling) < docsPointerBudget {
		t.Fatalf("存量已清到 %d 处，但预算还是 %d；请把 docsPointerBudget 改成 %d", len(dangling), docsPointerBudget, len(dangling))
	}
}

// TestDocsPointerGateCatchesRelativeMarkdown 用临时仓库证明新判据对无 docs/ 前缀的 .md 死指针确实失败，
// 且正文里仅被提及的文件名不误判。
func TestDocsPointerGateCatchesRelativeMarkdown(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 夹具目标拆开拼，避免本测试源码自己成为门禁扫描到的死指针。
	link := func(label, target string) string { return "[" + label + "](" + target + ")" }
	aliveDoc := "docs/" + "alive.md"
	goneDoc := "docs/" + "gone.md"
	write("AGENTS.md", "见 "+link("存活", aliveDoc)+" 与 "+link("旧待办", "TODO.md")+"。\n正文提及 MISSING.md 与 "+goneDoc+" 与 AGENTS.md 不完全是链接。\n")
	write("archive.md", "插件清单 "+strings.Join([]string{
		"cartflows/" + goneDoc, "插件/" + goneDoc, "my" + goneDoc, "https://example.test/" + goneDoc,
		goneDoc + ".bak", goneDoc + "/index.js",
	}, " ")+"\n"+link("实际相对链接", "cartflows/"+goneDoc+"#anchor"))
	write("roots.md", "/docs/"+"a.md ./docs/"+"b.sql ../docs/"+"c.html ../../docs/"+"d.txt 见docs/"+"e.md。")
	write(aliveDoc, "见 "+link("根规则", "../AGENTS.md")+" 与 "+link("本目录", "alive.md")+"。\n")

	dangling := scanDanglingDocsPointers(t, root)
	want := []string{
		"AGENTS.md: TODO.md", "AGENTS.md: " + goneDoc, "archive.md: cartflows/" + goneDoc,
		"roots.md: docs/" + "a.md", "roots.md: docs/" + "b.sql", "roots.md: docs/" + "c.html", "roots.md: docs/" + "d.txt", "roots.md: docs/" + "e.md",
	}
	if strings.Join(dangling, "\n") != strings.Join(want, "\n") {
		t.Fatalf("死指针检出不符：got %q, want %q", dangling, want)
	}
}

// scanDanglingDocsPointers 扫描仓库内文本文件，返回指向不存在文档的引用（相对路径: 引用）。
func scanDanglingDocsPointers(t *testing.T, root string) []string {
	t.Helper()
	exts := map[string]bool{".go": true, ".md": true, ".sh": true, ".html": true, ".js": true, ".css": true}
	skipDirs := map[string]bool{"tmp": true, ".scratch": true, ".backup": true, "runtime": true, "logs": true, "storage": true, "site": true}

	var dangling []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			// 本地驱动是独立模块，docs/ 指向各自的上游仓库，不属于本站文档。
			if path == filepath.Join(root, "third_party") || path != root && (skipDirs[d.Name()] || skipArchScanDir(d.Name())) {
				return filepath.SkipDir
			}
			return nil
		}
		if !exts[filepath.Ext(path)] {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		text := string(body)
		if strings.Contains(text, "docs/") {
			for _, match := range docsPointerPattern.FindAllStringSubmatch(text, -1) {
				ref := strings.TrimSuffix(match[1], ".")
				switch filepath.Ext(ref) {
				case ".md", ".html", ".txt", ".sql":
					if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(ref))); statErr != nil {
						dangling = append(dangling, rel+": "+ref)
					}
				}
			}
		}
		for _, target := range relativeMarkdownTargets(text) {
			if !relativeMarkdownTargetExists(root, rel, target) {
				dangling = append(dangling, rel+": "+target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}

	sort.Strings(dangling)
	return dangling
}

// relativeMarkdownTargets 提取 Markdown 行内链接里的相对 .md 目标（去掉锚点与查询串）。
func relativeMarkdownTargets(body string) []string {
	var out []string
	for _, m := range markdownLinkPattern.FindAllStringSubmatch(body, -1) {
		ref := m[1]
		if ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "file:") || strings.Contains(ref, "://") {
			continue
		}
		ref = strings.SplitN(ref, "#", 2)[0]
		ref = strings.SplitN(ref, "?", 2)[0]
		if !strings.HasSuffix(ref, ".md") {
			continue
		}
		out = append(out, ref)
	}
	return out
}

// relativeMarkdownTargetExists 先按当前文件所在目录解析（Markdown 语义），再按仓库根解析（原门禁的仓库根相对约定），
// 命中其一即视为存在；解析结果不得越出仓库根。
func relativeMarkdownTargetExists(root, relFile, target string) bool {
	bases := []string{filepath.Join(root, filepath.Dir(relFile)), root}
	for _, base := range bases {
		candidate := filepath.Clean(filepath.Join(base, filepath.FromSlash(target)))
		rel, err := filepath.Rel(root, candidate)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return true
		}
	}
	return false
}
