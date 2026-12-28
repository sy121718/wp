package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 业务模块测试不能把应用数据库配置交给全局连接池，也不能从本地配置取地址自行直连。
// 只读配置解析、临时库夹具与 SQL 构造检查不属于这两种情况。
func moduleTestUsesAppDB(file *ast.File) bool {
	db := importAlias(file, "go_wp/pkg/database")
	gorm := importAlias(file, "gorm.io/gorm")
	sql := importAlias(file, "database/sql")
	var appConfig, open, initFromConfig bool
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.BasicLit:
			if v.Kind == token.STRING {
				s, _ := strconv.Unquote(v.Value)
				appConfig = appConfig || filepath.Base(s) == "config.yaml"
			}
		case *ast.CallExpr:
			fn, ok := v.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := fn.X.(*ast.Ident)
			if !ok {
				return true
			}
			if fn.Sel.Name == "Open" && (pkg.Name == gorm || pkg.Name == sql) {
				open = true
			}
			if pkg.Name == db && fn.Sel.Name == "Init" && len(v.Args) == 1 {
				open = true
				if arg, ok := v.Args[0].(*ast.SelectorExpr); ok && arg.Sel.Name == "Database" {
					initFromConfig = true
				}
			}
		}
		return true
	})
	return initFromConfig || appConfig && open
}

func TestModuleTestDatabaseIsolation(t *testing.T) {
	err := filepath.WalkDir(filepath.Join(repoRoot(t), "internal/module"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if moduleTestUsesAppDB(file) {
			t.Errorf("%s：请用隔离测试库，禁止读取应用数据库配置直连", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestModuleTestDatabaseIsolationSamples(t *testing.T) {
	for body, want := range map[string]bool{
		`db.Init(cfg.Database)`: true,
		`os.ReadFile("../../config.yaml"); orm.Open(postgres.Open(dsn))`: true,
		`os.ReadFile("config.yaml"); config.LoadBytes(raw)`:              false,
		`db.Init(db.Config{DBName: cloneName})`:                          false,
		`support.NewI18nTestDB(t)`:                                       false,
	} {
		src := "package example\nimport db \"go_wp/pkg/database\"\nimport orm \"gorm.io/gorm\"\nfunc check(){" + body + "}"
		file, err := parser.ParseFile(token.NewFileSet(), "example_test.go", src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if moduleTestUsesAppDB(file) != want {
			t.Errorf("%s：预期命中 %t", body, want)
		}
	}
}
