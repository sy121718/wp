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

// W5-02 门禁：DTO 不能将错误提示保存为字符串。
func renderedErrorFields(file *ast.File) []*ast.Ident {
	var fields []*ast.Ident
	ast.Inspect(file, func(n ast.Node) bool {
		st, ok := n.(*ast.StructType)
		if !ok {
			return true
		}
		for _, field := range st.Fields.List {
			typ := ast.Unparen(field.Type)
			if ptr, ok := typ.(*ast.StarExpr); ok {
				typ = ast.Unparen(ptr.X)
			}
			if name, ok := typ.(*ast.Ident); !ok || name.Name != "string" {
				continue
			}
			for _, name := range field.Names {
				switch name.Name {
				case "Err", "ErrMsg", "LoadError", "LoadErr":
					fields = append(fields, name)
				}
			}
		}
		return true
	})
	return fields
}

func TestDTOMustNotCarryRenderedErrStrings(t *testing.T) {
	root := repoRoot(t)
	count := 0
	err := filepath.WalkDir(filepath.Join(root, "internal/module"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !strings.Contains(rel, "/dto/") {
			return nil
		}
		count++
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, field := range renderedErrorFields(file) {
			t.Errorf("%s:%d DTO 字段 %s 不应携带错误文案，请将错误交给共享出口", rel, fset.Position(field.Pos()).Line, field.Name)
		}
		return nil
	})
	if err != nil || count == 0 {
		t.Fatalf("DTO 扫描未完成，已检查 %d 个文件，错误 %v", count, err)
	}
}

func TestRenderedErrorFields(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "example.go", `package dto
type Legacy struct { Err, ErrMsg string; LoadErr *string; More struct{LoadError string} }
type Safe struct { Err error; ErrMsg facing.Msg; LoadErr facing.Fact; ErrorKey string; LastError string }
`, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	fields := renderedErrorFields(file)
	if len(fields) != 4 {
		t.Fatalf("错误字段识别数量为 %d", len(fields))
	}
	for i, name := range []string{"Err", "ErrMsg", "LoadErr", "LoadError"} {
		if fields[i].Name != name {
			t.Fatalf("第 %d 个字段应为 %s，实际 %s", i, name, fields[i].Name)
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
