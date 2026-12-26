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
			"NormalizePageParams", "NormalizePageOrDefault", "NormalizePaging", "NormalizeLimitOffset", "ClampPage", "PageOffset", "Slice", "ByPage", "ByOffset":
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
			if manualPageOffset(expr) {
				hits = append(hits, expr.Pos())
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

func manualPageOffset(expr *ast.BinaryExpr) bool {
	if expr.Op != token.MUL {
		return false
	}
	for _, arg := range []ast.Expr{expr.X, expr.Y} {
		sub, ok := ast.Unparen(arg).(*ast.BinaryExpr)
		if !ok || sub.Op != token.SUB {
			continue
		}
		num, _ := ast.Unparen(sub.Y).(*ast.BasicLit)
		if num == nil || num.Value != "1" {
			continue
		}
		var name string
		switch x := ast.Unparen(sub.X).(type) {
		case *ast.Ident:
			name = x.Name
		case *ast.SelectorExpr:
			name = x.Sel.Name
		}
		name = strings.ToLower(name)
		if strings.HasSuffix(name, "page") || strings.HasSuffix(name, "pageno") || strings.HasSuffix(name, "pagenum") {
			return true
		}
	}
	return false
}

// DTO 只保留输入和结果，模型只消费范围。服务也不能重复手算偏移。
func TestModulePaginationOwnership(t *testing.T) {
	root := filepath.Join(repoRoot(t), "internal/module")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 3 {
			return nil
		}
		layer := parts[1]
		if layer != "service" && layer != "model" && layer != "dto" && layer != "contract" && layer != "outbound" {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		if layer != "service" {
			for _, pos := range controllerPaginationMath(file) {
				t.Errorf("%s 分页应由 service 使用共享工具计算", fset.Position(pos))
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if layer == "dto" && x.Recv != nil {
					switch x.Name.Name {
					case "GetPage", "GetLimit", "ComputeHasFilter", "IsFiltered", "HasFilter":
						t.Errorf("%s DTO 不应重新计算筛选与分页结果", fset.Position(x.Pos()))
					}
				}
			case *ast.BinaryExpr:
				if layer == "service" && manualPageOffset(x) {
					t.Errorf("%s 请用共享分页范围或 PageOffset", fset.Position(x.Pos()))
				}
			case *ast.AssignStmt:
				if layer == "dto" {
					for _, lhs := range x.Lhs {
						field, ok := lhs.(*ast.SelectorExpr)
						if !ok {
							continue
						}
						switch field.Sel.Name {
						case "Page", "Limit", "PageSize", "HasFilter":
							t.Errorf("%s DTO 不应改写筛选与分页字段", fset.Position(field.Pos()))
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestManualOffsetDetection(t *testing.T) {
	for expr, want := range map[string]bool{"(page-1)*size": true, "(pageNo-1)*size": true, "size * ((req.Page)-1)": true, "(currentPage - 1)*req.Limit": true, "(quantity-1)*unit": false, "page*size": false} {
		parsed, err := parser.ParseExpr(expr)
		if err != nil {
			t.Fatal(err)
		}
		if manualPageOffset(parsed.(*ast.BinaryExpr)) != want {
			t.Errorf("分页偏移识别错误 %s", expr)
		}
	}
}
