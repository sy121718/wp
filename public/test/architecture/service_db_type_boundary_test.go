package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// service 层数据访问边界（审计 CQ-025）——按**类型**识别的 AST 扫描。
//
// 它与 public/test/architecture/service_db_boundary_gate_test.go 是同一判据的两层：
//   - 本测试按类型识别：参数 / 局部变量 / `…DB(ctx)` 返回值链上是 *gorm.DB 就算句柄，
//     句柄上调用 gorm 链式全族（Where/Create/Model/…）即违规。名字白名单（脚本的
//     29 个句柄出口清单）不再需要维护 —— model 新增任何返回 *gorm.DB 的出口
//     （无论叫 getFromDB 还是 Session 包装）都会被“返回值链”分支认出。
//   - Go 边界门禁判据 ①b（service_db_boundary_gate_test.go）的动态句柄收集与本测试的 AST 赋值收集互补；
//     脚本判据 ②（service 跨模块 import model/service）与 module_boundary_test 重叠，
//     仍由边界门禁测试扫。
//
// 归一历史：admin/arch/service_db_boundary_test.go 是本判据的前身（只扫 admin 一个模块），
// 收口为全仓架构测试后原文件删除。脚本的 29 名 HANDLES 清单与判据 ① 的名字识别
// 一并退役 —— 保留 ①b 与 ②。
var gormChainOps = map[string]bool{
	"Where": true, "OrWhere": true, "Not": true,
	"Find": true, "First": true, "Take": true, "Last": true,
	"Scan": true, "Pluck": true, "Count": true,
	"Create": true, "CreateInBatches": true, "Save": true,
	"Delete": true, "Updates": true, "Update": true,
	"UpdateColumn": true, "UpdateColumns": true,
	"Model": true, "Preload": true, "Joins": true, "Association": true,
	"Raw": true, "Exec": true, "Row": true, "Rows": true,
	"Assign": true, "Attrs": true, "FirstOrCreate": true, "FirstOrInit": true,
}

func isGormDBType(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "DB"
}

// chainsToDBCall 判定表达式是否以 `…DB(` 调用收尾：覆盖 `s.model.XDB(ctx)` 与
// 返回 *gorm.DB 的任何具名出口。这是名字白名单的根治替代 —— 类型即判据。
func chainsToDBCall(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok && strings.HasSuffix(sel.Sel.Name, "DB") {
			return true
		}
		return chainsToDBCall(e.Fun)
	case *ast.SelectorExpr:
		return chainsToDBCall(e.X)
	case *ast.ParenExpr:
		return chainsToDBCall(e.X)
	}
	return false
}

func dbReceiver(expr ast.Expr, dbVars map[string]bool) bool {
	for {
		switch e := expr.(type) {
		case *ast.CallExpr:
			if sel, ok := e.Fun.(*ast.SelectorExpr); ok && strings.HasSuffix(sel.Sel.Name, "DB") {
				return true
			}
			expr = e.Fun
		case *ast.SelectorExpr:
			if id, ok := e.X.(*ast.Ident); ok {
				return dbVars[id.Name]
			}
			expr = e.X
		case *ast.Ident:
			return dbVars[e.Name]
		default:
			return false
		}
	}
}

// TestServiceHasNoDirectDBAccess：全部模块的 service 不得持有 gorm 句柄拼查询。
// 零容忍：不给偏差台账，一旦出现直查就是失败，靠把查询下沉 model 解决。
func TestServiceHasNoDirectDBAccess(t *testing.T) {
	root := repoRoot(t)
	moduleDir := filepath.Join(root, "internal", "module")

	fset := token.NewFileSet()
	var offenders []string
	err := filepath.WalkDir(moduleDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		// 只扫 <mod>/service/ 下的文件（含嵌套子目录，如 service/<域>/x.go）。
		rel, relErr := filepath.Rel(moduleDir, path)
		if relErr != nil || len(strings.Split(filepath.ToSlash(rel), "/")) < 2 {
			return nil
		}
		if strings.Split(filepath.ToSlash(rel), "/")[1] != "service" {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return perr
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			dbVars := map[string]bool{}
			ast.Inspect(fd, func(n ast.Node) bool {
				if ft, ok := n.(*ast.FuncType); ok {
					for _, field := range ft.Params.List {
						if isGormDBType(field.Type) {
							for _, name := range field.Names {
								dbVars[name.Name] = true
							}
						}
					}
				}
				if as, ok := n.(*ast.AssignStmt); ok && len(as.Rhs) > 0 && chainsToDBCall(as.Rhs[0]) {
					for _, name := range as.Lhs {
						if id, ok := name.(*ast.Ident); ok {
							dbVars[id.Name] = true
						}
					}
				}
				ce, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := ce.Fun.(*ast.SelectorExpr)
				if !ok || !gormChainOps[sel.Sel.Name] {
					return true
				}
				if dbReceiver(sel.X, dbVars) {
					line := fset.Position(ce.Pos()).Line
					offenders = append(offenders, fmt.Sprintf("%s:%d %s.%s",
						filepath.ToSlash(rel), line, fd.Name.Name, sel.Sel.Name))
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 internal/module 失败: %v", err)
	}
	sort.Strings(offenders)
	for _, o := range offenders {
		t.Errorf("service 层直接拿 DB 句柄查库（把这条查询下沉到所属 model）: %s", o)
	}
}

// TestServiceDBBoundaryCatchesKnownViolations 防空转：判据必须抓得住历史上真实出现过的
// 违规形状（publication 的 tx.WithContext(ctx).Model(...) 直查、局部句柄 q := …DB(ctx)
// 之后的 q.Where(...)）。门禁扫描器自身失效时（例如 AST 形状识别退化），这里先红。
func TestServiceDBBoundaryCatchesKnownViolations(t *testing.T) {
	src := `package probe

import (
	"context"
	"gorm.io/gorm"
)

func (s *Service) activateRouteIn(ctx context.Context, tx *gorm.DB) error {
	return tx.WithContext(ctx).Model(&RouteEntity{}).Where("page_id = ?", 1).Updates(map[string]any{"state": 1}).Error
}

func (s *Service) viaLocalHandle(ctx context.Context) error {
	q := s.model.ReceiptDB(ctx)
	q.Where("id = ?", 1)
	return nil
}

func (s *Service) honest(ctx context.Context) error {
	return s.model.ActivateRouteTx(ctx, 1)
}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "probe.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var hits []string
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		dbVars := map[string]bool{}
		ast.Inspect(fd, func(n ast.Node) bool {
			if ft, ok := n.(*ast.FuncType); ok {
				for _, field := range ft.Params.List {
					if isGormDBType(field.Type) {
						for _, name := range field.Names {
							dbVars[name.Name] = true
						}
					}
				}
			}
			if as, ok := n.(*ast.AssignStmt); ok && len(as.Rhs) > 0 && chainsToDBCall(as.Rhs[0]) {
				for _, name := range as.Lhs {
					if id, ok := name.(*ast.Ident); ok {
						dbVars[id.Name] = true
					}
				}
			}
			ce, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := ce.Fun.(*ast.SelectorExpr)
			if !ok || !gormChainOps[sel.Sel.Name] {
				return true
			}
			if dbReceiver(sel.X, dbVars) {
				hits = append(hits, fd.Name.Name+"."+sel.Sel.Name)
			}
			return true
		})
	}
	sort.Strings(hits)
	// 期望：activateRouteIn 的 tx.WithContext(ctx).Model(...) 与 .Where(...)、.Updates(...)
	// 计 3 处 + viaLocalHandle 的 q.Where(...) 1 处 = 至少 4 命中；honest 零命中。
	if len(hits) < 4 {
		t.Fatalf("判据抓不到已知违规形状（命中 %d < 4）：%v —— 扫描器失效，先修扫描器再谈边界", len(hits), hits)
	}
	for _, h := range hits {
		if strings.HasPrefix(h, "honest") {
			t.Fatalf("诚实调用被误报: %s", h)
		}
	}
}
