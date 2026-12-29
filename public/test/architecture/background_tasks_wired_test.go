package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"go_wp/internal/tools/moduleroutes"
)

// TestAllModuleBackgroundTasksAreWired 核对任务模块均来自主路由且方法签名能被组合根识别。
// 真实挂载、处理器调用和任务实例复用由 routers.TestAdminModuleRegistration 验证。
func TestAllModuleBackgroundTasksAreWired(t *testing.T) {
	root := repoRoot(t)
	modDir := filepath.Join(root, "internal", "module")
	entries, err := os.ReadDir(modDir)
	if err != nil {
		t.Fatalf("读取模块目录失败：%v", err)
	}

	required := map[string]bool{}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		mod := entry.Name()
		httpDir := filepath.Join(modDir, mod, "http")
		httpFiles, err := filepath.Glob(filepath.Join(httpDir, "*.go"))
		if err != nil {
			t.Fatalf("扫描 %s 失败：%v", httpDir, err)
		}
		for _, f := range httpFiles {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			af, err := parser.ParseFile(fset, f, nil, 0)
			if err != nil {
				t.Fatalf("解析 %s 失败：%v", f, err)
			}
			for _, decl := range af.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || (fn.Name.Name != "Tasks" && fn.Name.Name != "RegisterTaskHandlers") {
					continue
				}
				required[mod] = true
				if !validTaskMethod(fn, af) {
					t.Errorf("%s 的 %s 不符合组合根任务协议", f, fn.Name.Name)
				}
			}
		}
	}

	wired, err := moduleroutes.Registered(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(required) == 0 {
		t.Fatal("未找到任务模块，检查目录与任务方法")
	}
	var missing []string
	for mod := range required {
		if !wired[mod] {
			missing = append(missing, mod)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("以下模块定义了 Tasks() 但未在 internal/routers 注册到 a.tasks：%s", strings.Join(missing, ", "))
	}
}

func validTaskMethod(fn *ast.FuncDecl, file *ast.File) bool {
	if fn.Type.Params.NumFields() != 0 {
		return false
	}
	if fn.Name.Name == "RegisterTaskHandlers" {
		return fn.Type.Results.NumFields() == 0
	}
	if fn.Type.Results.NumFields() != 1 {
		return false
	}
	slice, ok := fn.Type.Results.List[0].Type.(*ast.ArrayType)
	if !ok || slice.Len != nil {
		return false
	}
	task, ok := slice.Elt.(*ast.SelectorExpr)
	if !ok || task.Sel.Name != "BackgroundTask" {
		return false
	}
	pkg, ok := task.X.(*ast.Ident)
	if !ok {
		return false
	}
	for _, imp := range file.Imports {
		if imp.Path.Value == `"go_wp/pkg/lifecycle"` {
			if imp.Name != nil {
				return pkg.Name == imp.Name.Name
			}
			return pkg.Name == "lifecycle"
		}
	}
	return false
}
