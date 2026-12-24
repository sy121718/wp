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

// TestControllerNoPaginationMath 覆盖控制器和同包辅助函数。允许传递分页结果，计算归业务层。
func TestControllerNoPaginationMath(t *testing.T) {
	dirs := controllerDirs(t)
	if len(dirs) == 0 {
		t.Fatal("未扫描到控制器目录")
	}
	fset := token.NewFileSet()
	for _, dir := range dirs {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", dir, err)
		}
		for _, pkg := range pkgs {
			for _, file := range pkg.Files {
				for _, pos := range controllerPaginationMath(file) {
					p := fset.Position(pos)
					path, _ := filepath.Rel(repoRoot(t), p.Filename)
					t.Errorf("%s:%d 控制器直接计算分页，请由 service 交付分页结果", path, p.Line)
				}
			}
		}
	}
}

func controllerPaginationMath(file *ast.File) []token.Pos {
	alias := importAlias(file, "go_wp/pkg/pagination")
	var hits []token.Pos
	check := func(id *ast.Ident) {
		switch id.Name {
		case "NewPage", "NewResult", "Window", "ParsePageParams", "ParsePageParamsWith",
			"NormalizePageParams", "NormalizePaging", "NormalizeLimitOffset", "ClampPage", "PageOffset", "Slice":
			hits = append(hits, id.Pos())
		}
	}
	// 点导入的函数在文件中没有本地声明；同名局部变量和结构体字段不参与判断。
	if alias == "." {
		for _, id := range file.Unresolved {
			check(id)
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch expr := n.(type) {
		case *ast.SelectorExpr:
			if pkg, ok := ast.Unparen(expr.X).(*ast.Ident); ok && pkg.Obj == nil && pkg.Name == alias {
				check(expr.Sel)
			}
		case *ast.BinaryExpr:
			// 原有手写偏移和总页数换算判据，跨行、加括号时也要生效。
			if expr.Op == token.MUL {
				if sub, ok := ast.Unparen(expr.X).(*ast.BinaryExpr); ok && sub.Op == token.SUB {
					name, _ := ast.Unparen(sub.X).(*ast.Ident)
					num, _ := ast.Unparen(sub.Y).(*ast.BasicLit)
					if name != nil && name.Name == "page" && num != nil && num.Value == "1" {
						hits = append(hits, sub.Pos())
					}
				}
			}
			if expr.Op == token.ADD {
				name, _ := ast.Unparen(expr.X).(*ast.Ident)
				call, _ := ast.Unparen(expr.Y).(*ast.CallExpr)
				if name != nil && name.Name == "total" && call != nil {
					if fn, ok := call.Fun.(*ast.Ident); ok && fn.Name == "int64" {
						hits = append(hits, expr.Pos())
					}
				}
			}
		}
		return true
	})
	return hits
}
