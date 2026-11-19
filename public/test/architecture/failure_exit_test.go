package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// TestHandlersUseUnifiedFailureExit 守住失败响应出口：
// handler 与 routers 不得绕过 pkg/view 直接写 response.Error*；
// facing.New 只接业务 key，已成句的受控文案必须走 facing.NewText。
// response.ErrorStatus 只读状态码，不在禁止集合内。
func TestHandlersUseUnifiedFailureExit(t *testing.T) {
	root := repoRoot(t)
	forbidden := map[string]bool{
		"ErrorAuto":        true,
		"ErrorStatusAuto":  true,
		"ErrorWithMessage": true,
		"ErrorWithData":    true,
		"ErrorInternal":    true,
		"ErrorMsg":         true,
		"ParamError":       true,
		"NotFound":         true,
	}

	dirs := []string{filepath.Join(root, "internal", "routers")}
	moduleDirs, err := filepath.Glob(filepath.Join(root, "internal", "module", "*", "inbound", "http"))
	if err != nil {
		t.Fatalf("枚举模块控制器目录失败: %v", err)
	}
	dirs = append(dirs, moduleDirs...)

	scanned := 0
	for _, dir := range dirs {
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			t.Fatalf("读取目录 %s 失败: %v", dir, readErr)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			fset := token.NewFileSet()
			file, parseErr := parser.ParseFile(fset, path, nil, 0)
			if parseErr != nil {
				t.Fatalf("解析 %s 失败: %v", path, parseErr)
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			scanned++
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				switch pkg.Name {
				case "response":
					if forbidden[sel.Sel.Name] {
						t.Errorf("%s:%d 直接调用 response.%s；失败响应必须交 pkg/view 统一出口",
							rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					}
				case "facing":
					if sel.Sel.Name != "New" || len(call.Args) != 1 {
						return true
					}
					lit, ok := call.Args[0].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						return true
					}
					text, unquoteErr := strconv.Unquote(lit.Value)
					if unquoteErr != nil {
						return true
					}
					if hasHan(text) {
						t.Errorf("%s:%d facing.New 收到成品中文句 %q；成品文案用 facing.NewText，业务 key 才用 facing.New",
							rel, fset.Position(lit.Pos()).Line, text)
					}
				}
				return true
			})
		}
	}
	if scanned == 0 {
		t.Fatal("没有扫到任何 handler/router 文件，路径写错了（测试会变成空转）")
	}
	t.Logf("失败出口扫描完成：%d 个 handler/router 文件", scanned)
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
