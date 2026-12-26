package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var forbiddenCrossModuleDTO = []struct {
	from  string
	deny  string
	audit string
}{
	{
		from:  "cart",
		deny:  "go_wp/internal/module/membership/dto",
		audit: "结算运费经 membershipcontract.Reader 查询会员权益",
	},
	{
		from:  "cart",
		deny:  "go_wp/internal/module/order/dto",
		audit: "CQ-003：结算建单 / 支付落账经 ordercontract 的形状重导出",
	},
	{
		from:  "order",
		deny:  "go_wp/internal/module/inventory/dto",
		audit: "CQ-004：库存入参用 ordercontract 自有类型（适配器在库存侧）",
	},
	{
		from:  "order",
		deny:  "go_wp/internal/module/user/dto",
		audit: "CQ-004：访客开号经 usercontract.GuestAccountInput",
	},
	{
		from:  "page",
		deny:  "go_wp/internal/module/media/dto",
		audit: "CQ-005：媒体引用同步经 mediacontract.SyncRefsInput",
	},
	{
		from:  "page",
		deny:  "go_wp/internal/module/publication/dto",
		audit: "CQ-005：发布回执形状经 pubcontract 重导出",
	},
	{
		from:  "user",
		deny:  "go_wp/internal/module/mail/dto",
		audit: "CQ-006：事务发信经 mailcontract.SendInput",
	},
}

func TestNoCrossModuleDTOImport(t *testing.T) {
	root := repoRoot(t)
	for _, rule := range forbiddenCrossModuleDTO {
		t.Run(rule.from+"->"+strings.TrimPrefix(rule.deny, "go_wp/internal/module/"), func(t *testing.T) {
			dir := filepath.Join(root, "internal", "module", filepath.FromSlash(rule.from))
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("模块目录不存在（模块改名后请同步本测试清单）：%s", dir)
			}
			hits, err := scanImports(dir, func(importPath string) bool {
				return importPath == rule.deny || strings.HasPrefix(importPath, rule.deny+"/")
			})
			if err != nil {
				t.Fatalf("扫描 %s 失败：%v", rule.from, err)
			}
			if len(hits) > 0 {
				t.Fatalf("%s 模块绕过了契约层（%s）：%s",
					rule.from, rule.audit, strings.Join(hits, " | "))
			}
		})
	}
}

func TestNoCrossModuleServiceModelImport(t *testing.T) {
	root := repoRoot(t)
	base := filepath.Join(root, "internal", "module")
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatalf("读取模块目录失败：%v", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		owner := e.Name()
		dir := filepath.Join(base, owner)
		hits, serr := scanImportsFiltered(dir, true, func(importPath string) bool {
			mod, pkg, ok := splitModuleImport(importPath)
			if !ok || mod == owner {
				return false
			}
			return pkg == "service" || pkg == "model"
		})
		if serr != nil {
			t.Fatalf("扫描 %s 失败：%v", owner, serr)
		}
		if len(hits) > 0 {
			t.Errorf("%s 模块直接依赖了其他模块的 service / model（跨模块只允许 contract）：%s",
				owner, strings.Join(hits, " | "))
		}
	}
}

func splitModuleImport(importPath string) (module string, lastSeg string, ok bool) {
	const prefix = "go_wp/internal/module/"
	if !strings.HasPrefix(importPath, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(importPath, prefix)
	segs := strings.Split(rest, "/")
	if len(segs) == 1 {
		return rest, "", rest != ""
	}
	return segs[0], segs[len(segs)-1], true
}

func scanImports(dir string, match func(importPath string) bool) (hits []string, err error) {
	return scanImportsFiltered(dir, false, match)
}

func scanImportsFiltered(dir string, skipExternalTests bool, match func(importPath string) bool) (hits []string, err error) {
	root := repoRootFrom(dir)
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		if skipExternalTests && strings.HasSuffix(path, "_test.go") {
			fset := token.NewFileSet()
			if f, perr := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly); perr == nil && strings.HasSuffix(f.Name.Name, "_test") {
				return nil
			}
		}
		imports, perr := parseImports(path)
		if perr != nil {
			return perr
		}
		for _, imp := range imports {
			if match(imp) {
				rel := path
				if root != "" {
					if r, rerr := filepath.Rel(root, path); rerr == nil {
						rel = r
					}
				}
				hits = append(hits, rel+" -> "+imp)
			}
		}
		return nil
	})
	return hits, err
}

func parseImports(path string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(f.Imports))
	for _, spec := range f.Imports {
		value, uerr := strconv.Unquote(spec.Path.Value)
		if uerr != nil {
			return nil, uerr
		}
		out = append(out, value)
	}
	return out, nil
}

func skipArchScanDir(name string) bool {
	switch name {
	case ".git", "node_modules", "vendor", ".worktrees":
		return true
	}
	// .claude/ 是本地 agent 工具目录（含已废弃 worktree 副本），不是仓库源码。
	if name == ".claude" {
		return true
	}
	return false
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败：%v", err)
	}
	root := repoRootFrom(dir)
	if root == "" {
		t.Fatalf("从 %s 向上没有找到 go.mod", dir)
	}
	return root
}

func repoRootFrom(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// 按模块合并所有生产包的导入边。即使 Go 包没有成环，两个模块也可能经不同的
// contract、DTO 或枚举反向依赖。跨域组合应放在同时依赖它们的上层模块。
func TestModuleDependenciesAcyclic(t *testing.T) {
	base := filepath.Join(repoRoot(t), "internal", "module")
	edges := make(map[string]map[string]string)
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		from, _, ok := strings.Cut(filepath.ToSlash(rel), "/")
		if !ok {
			return nil
		}
		imports, err := parseImports(path)
		if err != nil {
			return err
		}
		for _, imp := range imports {
			to, _, ok := splitModuleImport(imp)
			if !ok || to == from {
				continue
			}
			if edges[from] == nil {
				edges[from] = make(map[string]string)
			}
			edges[from][to] = rel + " -> " + imp
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) == 0 {
		t.Fatal("没有扫描到任何跨模块依赖")
	}
	complete := make(map[string]bool)
	var visit func(string, []string)
	visit = func(name string, stack []string) {
		if complete[name] {
			return
		}
		if start := slices.Index(stack, name); start >= 0 {
			cycle := append(stack[start:], name)
			var evidence []string
			for i, from := range cycle[:len(cycle)-1] {
				evidence = append(evidence, edges[from][cycle[i+1]])
			}
			t.Errorf("模块依赖成环 %s，请将跨域编排移至上层模块\n%s", strings.Join(cycle, " -> "), strings.Join(evidence, "\n"))
			return
		}
		stack = append(stack, name)
		for _, next := range slices.Sorted(maps.Keys(edges[name])) {
			visit(next, stack)
		}
		complete[name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(edges)) {
		visit(name, nil)
	}
}
