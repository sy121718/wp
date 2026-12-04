package architecture

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const moduleImportPrefix = "go_wp/internal/module/"

var (
	foundationLayerMods = map[string]bool{
		"project":   true,
		"i18n":      true,
		"l10n":      true, // 内容本地化基础设施：词条槽位、快照与写入，不 import 任何业务模块
		"media":     true,
		"sysconfig": true,
		"admin":     true,
	}
	engineLowLayerMods = map[string]bool{
		"block":           true,
		"contenttemplate": true,
	}
	engineHighLayerMods = map[string]bool{
		"page":         true,
		"presentation": true,
		"navigation":   true,
		"publication":  true,
		"artifact":     true,
		"blueprint":    true,
		"build":        true,
	}
	commonLayerMods = map[string]bool{
		"comment":    true,
		"masterdata": true,
	}
)

var allowedServiceMutualDependencyPairs = map[string]string{
	"inventory<->product": "领域强协作（SKU/变体与库存实时同步），T25 评审表决策暂时保留",
}

type serviceModuleImport struct {
	owner      string
	target     string
	relPath    string
	line       int
	importPath string
}

func isLowerOrCommonLayerMod(mod string) bool {
	return foundationLayerMods[mod] || engineLowLayerMods[mod] || engineHighLayerMods[mod] || commonLayerMods[mod]
}

func collectServiceModuleImports(t *testing.T, root string) []serviceModuleImport {
	t.Helper()
	modRoot := filepath.Join(root, "internal", "module")
	fset := token.NewFileSet()
	var out []serviceModuleImport

	err := filepath.WalkDir(modRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != modRoot && skipArchScanDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		parts := strings.Split(relSlash, "/")
		if len(parts) < 5 || parts[0] != "internal" || parts[1] != "module" || parts[3] != "service" {
			return nil
		}
		owner := parts[2]

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("解析 %s 失败: %w", relSlash, err)
		}
		for _, imp := range f.Imports {
			importPath, uerr := strconv.Unquote(imp.Path.Value)
			if uerr != nil || !strings.HasPrefix(importPath, moduleImportPrefix) {
				continue
			}
			rest := strings.TrimPrefix(importPath, moduleImportPrefix)
			target := rest
			if idx := strings.IndexByte(rest, '/'); idx >= 0 {
				target = rest[:idx]
			}
			if target == "" || target == owner {
				continue
			}
			out = append(out, serviceModuleImport{
				owner:      owner,
				target:     target,
				relPath:    relSlash,
				line:       fset.Position(imp.Pos()).Line,
				importPath: importPath,
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 internal/module/*/service 失败: %v", err)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].relPath != out[j].relPath {
			return out[i].relPath < out[j].relPath
		}
		if out[i].line != out[j].line {
			return out[i].line < out[j].line
		}
		return out[i].importPath < out[j].importPath
	})
	return out
}

// TestEngineDoesNotImportBusiness 守住 AGENTS.md 不变量 9：
// 基础层、站点引擎与通用能力模块的 service 包不得依赖具体业务模块，也不得反向穿透上层引擎。
func TestEngineDoesNotImportBusiness(t *testing.T) {
	root := repoRoot(t)
	imports := collectServiceModuleImports(t, root)
	var violations []string

	for _, item := range imports {
		if !isLowerOrCommonLayerMod(item.owner) {
			continue
		}
		var reason string
		switch {
		case !isLowerOrCommonLayerMod(item.target):
			reason = fmt.Sprintf("下层/引擎/通用模块 %q 不得依赖业务模块 %q", item.owner, item.target)
		case foundationLayerMods[item.owner] && !foundationLayerMods[item.target]:
			reason = fmt.Sprintf("基础层 %q 不得反向依赖引擎/通用层 %q", item.owner, item.target)
		case item.owner == "block" && (engineHighLayerMods[item.target] || commonLayerMods[item.target] || item.target == "contenttemplate"):
			reason = fmt.Sprintf("区块底层 %q 不得反向依赖上层 %q", item.owner, item.target)
		case item.owner == "contenttemplate" && (engineHighLayerMods[item.target] || commonLayerMods[item.target]):
			reason = fmt.Sprintf("内容模板引擎 %q 不得反向依赖上层 %q", item.owner, item.target)
		}
		if reason == "" {
			continue
		}
		violations = append(violations, fmt.Sprintf("%s:%d: %s (import %q)\n  修复：按 AGENTS.md 不变量 9 由下层在 contract 定义只读端口/登记口，上层或业务模块在 internal/routers 组合根主动登记",
			item.relPath, item.line, reason, item.importPath))
	}

	if len(violations) > 0 {
		t.Fatalf("违反「引擎不认识业务」单向依赖规则（共 %d 处）：\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

// TestServiceMutualDependencyCeiling 锁死全仓 service 层模块互依赖对数，只减不增。
func TestServiceMutualDependencyCeiling(t *testing.T) {
	root := repoRoot(t)
	imports := collectServiceModuleImports(t, root)

	edges := map[string]map[string][]string{}
	for _, item := range imports {
		if edges[item.owner] == nil {
			edges[item.owner] = map[string][]string{}
		}
		edges[item.owner][item.target] = append(edges[item.owner][item.target],
			fmt.Sprintf("%s:%d (%s)", item.relPath, item.line, item.importPath))
	}

	pairs := map[string][2][]string{}
	for a, targets := range edges {
		for b, fwdSites := range targets {
			revSites := edges[b][a]
			if len(revSites) == 0 || a > b {
				continue
			}
			pairs[a+"<->"+b] = [2][]string{fwdSites, revSites}
		}
	}

	var extra []string
	for pair, sites := range pairs {
		if _, ok := allowedServiceMutualDependencyPairs[pair]; ok {
			continue
		}
		parts := strings.Split(pair, "<->")
		extra = append(extra, fmt.Sprintf("新增或未登记的 service 互依赖 %s：\n  %s -> %s: %s\n  %s -> %s: %s",
			pair,
			parts[0], parts[1], strings.Join(sites[0], "; "),
			parts[1], parts[0], strings.Join(sites[1], "; ")))
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("service 层出现未允许的模块互相依赖（请解耦后在组合根登记，勿加白名单）：\n%s",
			strings.Join(extra, "\n"))
	}

	var stale []string
	for pair, note := range allowedServiceMutualDependencyPairs {
		if _, ok := pairs[pair]; !ok {
			stale = append(stale, fmt.Sprintf("%s（原理由：%s）", pair, note))
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("以下互依赖对已清零，请同步从 allowedServiceMutualDependencyPairs 移除以收紧上限：\n%s",
			strings.Join(stale, "\n"))
	}
}
