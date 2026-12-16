package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestNoBareHTTPClient 禁止在非测试业务与基础设施代码中直接使用未配置安全 Transport 的裸 http.Client，
// 以及 http.Get / http.Post / http.PostForm / http.Head / http.DefaultClient，防止 SSRF 与代理环境变量注入。
func TestNoBareHTTPClient(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	var offenders []string

	for _, baseDir := range []string{"internal", "pkg"} {
		absDir := filepath.Join(root, baseDir)
		err := filepath.WalkDir(absDir, func(path string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				rel = path
			}
			relSlash := filepath.ToSlash(rel)
			// pkg/httpclient 本身实现安全客户端封装，pkg/test 仅服务测试夹具。
			if strings.HasPrefix(relSlash, "pkg/httpclient/") || strings.HasPrefix(relSlash, "pkg/test/") {
				return nil
			}
			file, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				return perr
			}
			httpAlias := ""
			for _, imp := range file.Imports {
				val, uerr := strconv.Unquote(imp.Path.Value)
				if uerr == nil && val == "net/http" {
					if imp.Name != nil {
						httpAlias = imp.Name.Name
					} else {
						httpAlias = "http"
					}
					break
				}
			}
			if httpAlias == "" || httpAlias == "_" || httpAlias == "." {
				return nil
			}

			ast.Inspect(file, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CompositeLit:
					sel, ok := node.Type.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					id, ok := sel.X.(*ast.Ident)
					if !ok || id.Name != httpAlias || sel.Sel.Name != "Client" {
						return true
					}
					hasTransport := false
					for _, elt := range node.Elts {
						kv, ok := elt.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						if keyIdent, ok := kv.Key.(*ast.Ident); ok && keyIdent.Name == "Transport" {
							hasTransport = true
							break
						}
					}
					if !hasTransport {
						line := fset.Position(node.Pos()).Line
						offenders = append(offenders, fmt.Sprintf("%s:%d http.Client 未显式配置 Transport（须用 httpclient.NewSafeTransport）", relSlash, line))
					}
				case *ast.SelectorExpr:
					id, ok := node.X.(*ast.Ident)
					if !ok || id.Name != httpAlias {
						return true
					}
					switch node.Sel.Name {
					case "Get", "Post", "PostForm", "Head", "DefaultClient":
						line := fset.Position(node.Pos()).Line
						offenders = append(offenders, fmt.Sprintf("%s:%d 禁止使用 %s.%s（须构造带 NewSafeTransport 的 http.Client）", relSlash, line, httpAlias, node.Sel.Name))
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败: %v", baseDir, err)
		}
	}

	if len(offenders) > 0 {
		sort.Strings(offenders)
		t.Fatalf("发现未配置安全 Transport 的 HTTP 客户端调用（共 %d 处）:\n  %s", len(offenders), strings.Join(offenders, "\n  "))
	}
}
