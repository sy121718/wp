package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// W5-02 门禁：service 导出方法禁止返回 *PageResp。
func TestServiceExportedMethodsMustNotReturnPageResp(t *testing.T) {
	root := repoRoot(t)
	matches, _ := filepath.Glob(filepath.Join(root, "internal/module/*/service/*.go"))
	for _, path := range matches {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "PageResp") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, raw, 0)
		if err != nil {
			t.Fatalf("解析 %s: %v", path, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() {
				continue
			}
			rets := fn.Type.Results
			if rets == nil || rets.List == nil {
				continue
			}
			for _, field := range rets.List {
				star, ok := field.Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				ident, ok := star.X.(*ast.Ident)
				if ok && strings.HasSuffix(ident.Name, "PageResp") {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s:%d 导出方法 %s 返回 *%s，违反 service 禁返 *PageResp 门禁", rel, fset.Position(fn.Pos()).Line, fn.Name.Name, ident.Name)
				}
			}
		}
	}
}

// W5-02 门禁：dto 禁止已取词 Err/ErrMsg string 字段（只减不增基线）。
var allowedDTOErrFields = map[string]map[string]bool{
	"internal/module/masterdata/dto/masterdata_page_resp.go": {"Err": true},
	"internal/module/order/dto/order_page_resp.go":           {"Err": true},
	"internal/module/purchase/dto/purchase_page_resp.go":     {"Err": true},
}

func TestDTOMustNotCarryRenderedErrStrings(t *testing.T) {
	root := repoRoot(t)
	matches, _ := filepath.Glob(filepath.Join(root, "internal/module/*/dto/*.go"))
	seen := map[string]int{}
	for _, path := range matches {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "Err") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, raw, 0)
		if err != nil {
			t.Fatalf("解析 %s: %v", path, err)
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		ast.Inspect(file, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				ident, ok := field.Type.(*ast.Ident)
				if !ok || ident.Name != "string" {
					continue
				}
				for _, name := range field.Names {
					if name.Name != "Err" && name.Name != "ErrMsg" {
						continue
					}
					seen[rel]++
					if allowedDTOErrFields[rel] == nil || !allowedDTOErrFields[rel][name.Name] {
						t.Errorf("%s:%d dto 字段 %s string 属于已取词错误文案，禁止进入 dto（基线只减不增）", rel, fset.Position(field.Pos()).Line, name.Name)
					}
				}
			}
			return true
		})
	}
	for rel := range allowedDTOErrFields {
		if seen[rel] > 0 {
			t.Logf("存量已取词错误字段待清退：%s（%d）", rel, seen[rel])
		}
	}
}

// 架构锁死红线（OA-06）：全仓彻底禁止残留旧 MCP 栈，且 AI 模块严禁导入白名单以外的任何业务模块。
func TestNoMCPOrAIAssistantBusinessCoupling(t *testing.T) {
	root := repoRoot(t)

	for _, dir := range []string{"internal", "pkg"} {
		err := filepath.Walk(filepath.Join(root, dir), func(path string, info os.FileInfo, werr error) error {
			if werr != nil || info == nil {
				return werr
			}
			if info.IsDir() {
				relDir, _ := filepath.Rel(root, path)
				relDir = filepath.ToSlash(relDir)
				if strings.HasPrefix(relDir, "pkg/mcp") || strings.Contains(relDir, "/inbound/mcp") {
					t.Errorf("%s 禁止保留旧 MCP 目录", relDir)
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			fset := token.NewFileSet()
			file, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if perr != nil {
				return perr
			}
			for _, imp := range file.Imports {
				pkgPath := strings.Trim(imp.Path.Value, `"`)
				if pkgPath == "go_wp/pkg/mcp" || strings.HasPrefix(pkgPath, "go_wp/pkg/mcp/") || strings.Contains(pkgPath, "/inbound/mcp") {
					t.Errorf("%s 禁止导入已退役的 MCP 包 %q", rel, pkgPath)
				}
				if strings.HasPrefix(rel, "internal/module/ai/") && strings.HasPrefix(pkgPath, "go_wp/internal/module/") {
					if !aiAllowedModuleImport(pkgPath) {
						t.Errorf("%s 禁止 AI 模块耦合业务包 %q（必须走 /api/v1 HTTP 网关）", rel, pkgPath)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func aiAllowedModuleImport(pkgPath string) bool {
	if pkgPath == "go_wp/internal/module/ai" || strings.HasPrefix(pkgPath, "go_wp/internal/module/ai/") {
		return true
	}
	switch pkgPath {
	case "go_wp/internal/module/admin/contract",
		"go_wp/internal/module/admin/dto",
		"go_wp/internal/module/sysconfig/contract":
		return true
	}
	return false
}
