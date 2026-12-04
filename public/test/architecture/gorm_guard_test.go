package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// gormHookNames 是 GORM 的隐式回调方法名。
//
// 这些方法在 Save / Create / Update / Delete / Find 时被 GORM 自动调用，写入时机、
// 是否发生在事务内、是否被批量路径覆盖都不受调用方控制。表结构唯一来源是
// public/schema，时间戳与审计字段由 service 显式写入 —— 隐式 Hook 会把这两条都绕开。
var gormHookNames = map[string]bool{
	"BeforeCreate": true, "BeforeSave": true, "BeforeUpdate": true, "BeforeDelete": true,
	"AfterCreate": true, "AfterSave": true, "AfterUpdate": true, "AfterDelete": true,
	"AfterFind": true,
}

// gormHookLedger 是存量隐式 Hook 的只减不增台账，键格式 `relPath:Receiver.Method`。
//
// 新增一律红灯；删掉存量后必须同步删除条目（测试会校验台账每条仍存在），
// 这样上限只会收紧。清理方向见 AGENTS.md「数据库」。
var gormHookLedger = map[string]bool{
	"internal/module/admin/model/admin_model.go:AdminEntity.BeforeCreate":                       true,
	"internal/module/admin/model/admin_model.go:AdminEntity.BeforeUpdate":                       true,
	"internal/module/admin/model/menu_model.go:MenuEntity.BeforeCreate":                         true,
	"internal/module/admin/model/menu_model.go:MenuEntity.BeforeUpdate":                         true,
	"internal/module/admin/model/permission_model.go:PermissionEntity.BeforeCreate":             true,
	"internal/module/admin/model/permission_model.go:PermissionEntity.BeforeUpdate":             true,
	"internal/module/admin/model/role_model.go:RoleEntity.BeforeCreate":                         true,
	"internal/module/admin/model/role_model.go:RoleEntity.BeforeUpdate":                         true,
	"internal/module/admin/model/rule_assignment_model.go:SysRuleAssignmentEntity.BeforeCreate": true,
	"internal/module/admin/model/rule_model.go:SysRuleEntity.BeforeCreate":                      true,
	"internal/module/admin/model/rule_model.go:SysRuleEntity.BeforeUpdate":                      true,
	"internal/module/order/model/order_item_model.go:OrderItemEntity.BeforeCreate":              true,
	"internal/module/product/model/product_model.go:ProductEntity.BeforeCreate":                 true,
	"internal/module/product/model/product_model.go:VariantEntity.BeforeCreate":                 true,
}

// TestNoAutoMigrateInInternal 禁止 internal/** 出现 AutoMigrate。
//
// 表结构只在 public/schema 里维护（一表一文件 + base.sql + defaults.sql），
// AutoMigrate 会按 struct 推断出第二份结构定义，且推断结果受驱动与版本影响。
// pkg/casbin/adapter.go 的历史 AutoMigrate 不在本门禁范围（只扫 internal/**）。
func TestNoAutoMigrateInInternal(t *testing.T) {
	root := repoRoot(t)
	base := filepath.Join(root, "internal")
	fset := token.NewFileSet()
	var offenders []string

	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return perr
		}
		rel := mustRel(t, root, path)
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name != "AutoMigrate" {
				return true
			}
			offenders = append(offenders, rel+":"+fset.Position(call.Pos()).String())
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 internal/** 失败：%v", err)
	}
	if len(offenders) > 0 {
		sort.Strings(offenders)
		t.Fatalf("internal/** 不得出现 AutoMigrate（表结构唯一来源是 public/schema）：\n%s",
			strings.Join(offenders, "\n"))
	}
}

// TestNoNewGORMModelHooks 锁死 internal/module/*/model/*.go 的隐式 GORM Hook。
//
// 存量 14 处登记在 gormHookLedger 里，只减不增：出现台账外的 Hook 立刻失败，
// 删掉存量 Hook 而不删台账条目也失败（否则台账会退化成永远通过的空壳）。
func TestNoNewGORMModelHooks(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	seen := map[string]bool{}
	var added []string

	modelDirs, gerr := filepath.Glob(filepath.Join(root, "internal", "module", "*", "model"))
	if gerr != nil {
		t.Fatalf("枚举 model 目录失败：%v", gerr)
	}
	if len(modelDirs) == 0 {
		t.Fatal("没有找到任何 internal/module/*/model 目录，门禁判据失效")
	}

	for _, dir := range modelDirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				return perr
			}
			rel := mustRel(t, root, path)
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
					continue
				}
				if !gormHookNames[fn.Name.Name] {
					continue
				}
				recv := receiverTypeName(fn.Recv.List[0].Type)
				if recv == "" {
					continue
				}
				key := rel + ":" + recv + "." + fn.Name.Name
				seen[key] = true
				if !gormHookLedger[key] {
					added = append(added, key)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败：%v", dir, err)
		}
	}

	if len(added) > 0 {
		sort.Strings(added)
		t.Fatalf("禁止新增 GORM 隐式 Hook（写入时机归 service）：\n%s\n"+
			"存量台账只减不增，清理见 AGENTS.md「数据库」。", strings.Join(added, "\n"))
	}

	var stale []string
	for key := range gormHookLedger {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		t.Fatalf("台账条目已不存在的 Hook 必须同步删除（只减不增）：\n%s", strings.Join(stale, "\n"))
	}
}

// receiverTypeName 取接收者类型名，*T / T 都归一到 T。
func receiverTypeName(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.StarExpr:
		return receiverTypeName(v.X)
	case *ast.Ident:
		return v.Name
	case *ast.IndexExpr: // 泛型接收者 T[P]
		return receiverTypeName(v.X)
	case *ast.IndexListExpr:
		return receiverTypeName(v.X)
	}
	return ""
}
