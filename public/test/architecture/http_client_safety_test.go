package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestNoBareHTTPClient 禁止在非测试业务与基础设施代码中直接使用未配置安全 Transport 的裸 http.Client，
// 以及 http.Get / http.Post / http.PostForm / http.Head / http.DefaultClient，防止 SSRF 与代理环境变量注入。
//
// 同时约束自定义 Transport：
//   - http.Client 的 Transport 只允许 httpclient.NewSafeTransport(...) 或白名单构造函数；
//   - 除 pkg/httpclient 自身与 pkg/test 外，任何 &http.Transport{...} 都必须落在白名单构造函数内；
//   - 白名单条目的构造函数（或其 DialContext 引用的同包函数）必须调用 ssrf.IsForbiddenIP / ssrf.Check，
//     且登记的 SSRF 回归测试函数真实存在。
func TestNoBareHTTPClient(t *testing.T) {
	root := repoRoot(t)
	offenders, allowanceErrors := scanHTTPClientSafety(root, customTransportAllowance)
	for _, msg := range allowanceErrors {
		t.Errorf("自定义 Transport 白名单校验失败：%s", msg)
	}
	if len(offenders) > 0 {
		sort.Strings(offenders)
		t.Fatalf("发现未配置安全 Transport 的 HTTP 客户端调用（共 %d 处）:\n  %s\n修法：用 httpclient.NewSafeTransport 构造 Transport；"+
			"确需自定义时在 http_client_safety_allowlist_test.go 登记并补 SSRF 回归测试。",
			len(offenders), strings.Join(offenders, "\n  "))
	}
}

// TestHTTPClientSafetyDetectsMissingSSRFCheck 负例：白名单里的构造函数漏掉 IP 校验必须被门禁拦下。
func TestHTTPClientSafetyDetectsMissingSSRFCheck(t *testing.T) {
	root := t.TempDir()
	// 已导入 ssrf 却不调用：门禁必须认出「未做 IP 校验」而不是只检查 import 是否在。
	writeTempGo(t, root, "internal/foo/foo.go", `package foo

import (
	"context"
	"net"
	"net/http"

	"go_wp/pkg/httpclient/ssrf"
)

func NewUnsafe() *http.Client {
	_ = ssrf.ErrForbidden
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) { return nil, nil },
	}}
}
`)
	allow := []transportAllowance{{
		File:           "internal/foo/foo.go",
		Constructor:    "NewUnsafe",
		Reason:         "负例：未做 IP 校验的自定义 Transport",
		RegressionFile: "internal/foo/foo_test.go",
		RegressionTest: "TestNothing",
	}}
	writeTempGo(t, root, "internal/foo/foo_test.go", `package foo
import "testing"
func TestNothing(t *testing.T) {}
`)
	_, allowanceErrors := scanHTTPClientSafety(root, allow)
	if len(allowanceErrors) == 0 {
		t.Fatal("漏掉 ssrf.IsForbiddenIP / ssrf.Check 的白名单构造函数应报错，实际通过")
	}
	if !containsSubstring(allowanceErrors, "ssrf.IsForbiddenIP") {
		t.Fatalf("错误信息应指出缺少 ssrf 校验，实际：%v", allowanceErrors)
	}
	if !containsSubstring(allowanceErrors, "没有调用 ssrf.IsForbiddenIP") {
		t.Fatalf("已导入 ssrf 但不调用也必须报「没有调用」，实际：%v", allowanceErrors)
	}
}

// TestHTTPClientSafetyRejectsUnlistedCustomTransport 负例：不在白名单里的自定义 Transport 必须被报错。
func TestHTTPClientSafetyRejectsUnlistedCustomTransport(t *testing.T) {
	root := t.TempDir()
	writeTempGo(t, root, "internal/foo/foo.go", `package foo

import (
	"net/http"

	"go_wp/pkg/httpclient"
)

func NewSafe() *http.Client {
	return &http.Client{Transport: httpclient.NewSafeTransport(false, 0)}
}

func NewSneaky() *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
}
`)
	offenders, allowanceErrors := scanHTTPClientSafety(root, nil)
	if len(allowanceErrors) != 0 {
		t.Fatalf("无白名单时不应产生白名单校验错误：%v", allowanceErrors)
	}
	if !containsSubstring(offenders, "NewSneaky") && !containsSubstring(offenders, "未登记白名单") {
		t.Fatalf("未登记的自定义 http.Transport 应被门禁拦截，实际：%v", offenders)
	}
	// 必须只报 NewSneaky：NewSafeTransport 写法与裸 Transport 的区分要准确。
	if len(offenders) != 1 {
		t.Fatalf("应恰好报 1 处（NewSneaky），实际 %d 处：%v", len(offenders), offenders)
	}
}

// TestHTTPClientSafetyDetectsMissingRegressionTest 负例：白名单登记了不存在的回归测试必须被门禁拦下。
func TestHTTPClientSafetyDetectsMissingRegressionTest(t *testing.T) {
	root := t.TempDir()
	writeTempGo(t, root, "internal/foo/foo.go", `package foo

import (
	"context"
	"net"
	"net/http"

	"go_wp/pkg/httpclient/ssrf"
)

func NewChecked() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if ssrf.IsForbiddenIP(nil) {
				return nil, ssrf.ErrForbidden
			}
			return nil, nil
		},
	}}
}
`)
	allow := []transportAllowance{{
		File:           "internal/foo/foo.go",
		Constructor:    "NewChecked",
		Reason:         "负例：登记了不存在的回归测试",
		RegressionFile: "internal/foo/foo_test.go",
		RegressionTest: "TestMissing",
	}}
	_, allowanceErrors := scanHTTPClientSafety(root, allow)
	if len(allowanceErrors) == 0 {
		t.Fatal("登记了不存在的回归测试函数应报错，实际通过")
	}
	if !containsSubstring(allowanceErrors, "回归测试") {
		t.Fatalf("错误信息应指出回归测试缺失，实际：%v", allowanceErrors)
	}
}

func containsSubstring(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func writeTempGo(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// scanHTTPClientSafety 扫描根目录下的 internal/ 与 pkg/ 非测试 Go 源码。
// 返回硬性违规（裸 Client、未放行的自定义 Transport）与白名单自身校验失败两类信息。
func scanHTTPClientSafety(root string, allowlist []transportAllowance) (offenders []string, allowanceErrors []string) {
	fset := token.NewFileSet()

	allowByKey := make(map[string]transportAllowance, len(allowlist))
	for _, entry := range allowlist {
		allowByKey[entry.File+"|"+entry.Constructor] = entry
	}

	// 目录 → 函数名 → 声明列表，供白名单校验沿同包函数引用检查 ssrf 调用。
	// 同时记录每个目录里任一同包文件引入的 ssrf 别名（白名单构造函数与 DialContext 可跨文件）。
	pkgFuncs := map[string]map[string][]*ast.FuncDecl{}
	pkgSSRFAlias := map[string]string{}

	for _, baseDir := range []string{"internal", "pkg"} {
		absDir := filepath.Join(root, baseDir)
		werr := filepath.WalkDir(absDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				return perr
			}
			dir := filepath.Dir(path)
			if pkgFuncs[dir] == nil {
				pkgFuncs[dir] = map[string][]*ast.FuncDecl{}
			}
			if alias := importAlias(file, "go_wp/pkg/httpclient/ssrf"); alias != "" && alias != "_" && alias != "." {
				pkgSSRFAlias[dir] = alias
			}
			for _, decl := range file.Decls {
				if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name != nil {
					pkgFuncs[dir][fd.Name.Name] = append(pkgFuncs[dir][fd.Name.Name], fd)
				}
			}
			return nil
		})
		if werr != nil && !os.IsNotExist(werr) {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("扫描 %s 目录失败: %v", baseDir, werr))
		}
	}

	// 校验白名单：文件/构造函数/SSRF 校验调用/回归测试均真实存在。
	for _, entry := range allowlist {
		abs := filepath.Join(root, filepath.FromSlash(entry.File))
		file, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 白名单文件无法解析: %v", entry.File, perr))
			continue
		}
		alias := pkgSSRFAlias[filepath.Dir(abs)]
		if alias == "" {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 所在包未导入 go_wp/pkg/httpclient/ssrf（自定义 Transport 必须调用 ssrf.IsForbiddenIP / ssrf.Check）", entry.File))
		}
		var ctor *ast.FuncDecl
		for _, decl := range file.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Name != nil && fd.Name.Name == entry.Constructor {
				ctor = fd
				break
			}
		}
		if ctor == nil {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 找不到构造函数 %s", entry.File, entry.Constructor))
		} else if !funcCallsSSRF(ctor, alias, pkgFuncs[filepath.Dir(abs)], map[string]bool{}, 0) {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf(
				"%s 的 %s（或其 DialContext 引用的函数）没有调用 ssrf.IsForbiddenIP / ssrf.Check —— 自定义 Transport 必须自行校验目标 IP",
				entry.File, entry.Constructor))
		}

		if entry.RegressionFile == "" || entry.RegressionTest == "" {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 的 %s 缺少回归测试登记（RegressionFile / RegressionTest）", entry.File, entry.Constructor))
		} else if !testFuncExists(filepath.Join(root, filepath.FromSlash(entry.RegressionFile)), entry.RegressionTest) {
			allowanceErrors = append(allowanceErrors, fmt.Sprintf("%s 的 %s 登记的回归测试 %s 不存在于 %s",
				entry.File, entry.Constructor, entry.RegressionTest, entry.RegressionFile))
		}
	}

	// 扫描所有非测试源码。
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
			// pkg/httpclient 本身实现安全客户端封装（NewSafeTransport 在这里构造唯一被允许的 http.Transport），
			// pkg/test 仅服务测试夹具。两处显式豁免，原因不同，不放宽其它包。
			if strings.HasPrefix(relSlash, "pkg/httpclient/") || strings.HasPrefix(relSlash, "pkg/test/") {
				return nil
			}
			file, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				return perr
			}
			httpAlias := importAlias(file, "net/http")
			clientAlias := importAlias(file, "go_wp/pkg/httpclient")
			if httpAlias == "" || httpAlias == "_" || httpAlias == "." {
				return nil
			}
			funcRanges := collectFuncRanges(file)
			enclosing := func(pos token.Pos) *ast.FuncDecl {
				for _, fd := range funcRanges {
					if fd.Pos() <= pos && pos < fd.End() {
						return fd
					}
				}
				return nil
			}
			allowForKey := func(fd *ast.FuncDecl) bool {
				if fd == nil || fd.Name == nil {
					return false
				}
				_, ok := allowByKey[relSlash+"|"+fd.Name.Name]
				return ok
			}

			ast.Inspect(file, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CompositeLit:
					sel, ok := node.Type.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					id, ok := sel.X.(*ast.Ident)
					if !ok || id.Name != httpAlias {
						return true
					}
					switch sel.Sel.Name {
					case "Transport":
						fd := enclosing(node.Pos())
						if allowForKey(fd) {
							return true
						}
						line := fset.Position(node.Pos()).Line
						offenders = append(offenders, fmt.Sprintf("%s:%d 自定义 http.Transport 未登记白名单（须用 httpclient.NewSafeTransport）", relSlash, line))
					case "Client":
						hasTransport := false
						transportExpr := ast.Expr(nil)
						for _, elt := range node.Elts {
							kv, ok := elt.(*ast.KeyValueExpr)
							if !ok {
								continue
							}
							if keyIdent, ok := kv.Key.(*ast.Ident); ok && keyIdent.Name == "Transport" {
								hasTransport = true
								transportExpr = kv.Value
								break
							}
						}
						fd := enclosing(node.Pos())
						if !hasTransport {
							if allowForKey(fd) {
								return true
							}
							line := fset.Position(node.Pos()).Line
							offenders = append(offenders, fmt.Sprintf("%s:%d http.Client 未显式配置 Transport（须用 httpclient.NewSafeTransport）", relSlash, line))
							return true
						}
						if isSafeTransportExpr(transportExpr, clientAlias) || allowForKey(fd) {
							return true
						}
						// 直接内联 &http.Transport{...} 时由 Transport 分支给出更精确的错误，这里不重复报。
						if isInlineTransportLit(transportExpr, httpAlias) {
							return true
						}
						line := fset.Position(node.Pos()).Line
						offenders = append(offenders, fmt.Sprintf("%s:%d http.Client 的 Transport 不是 httpclient.NewSafeTransport(...)，也不在白名单构造函数内（自定义 Transport 须登记白名单并自行做 SSRF 校验）", relSlash, line))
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
		if err != nil && !os.IsNotExist(err) {
			offenders = append(offenders, fmt.Sprintf("扫描 %s 失败: %v", baseDir, err))
		}
	}
	return offenders, allowanceErrors
}

func importAlias(file *ast.File, path string) string {
	for _, imp := range file.Imports {
		val, err := strconv.Unquote(imp.Path.Value)
		if err != nil || val != path {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		if i := strings.LastIndex(path, "/"); i >= 0 {
			return path[i+1:]
		}
		return path
	}
	return ""
}

// isInlineTransportLit 判断表达式是否为 &http.Transport{...} 或 http.Transport{...}。
func isInlineTransportLit(expr ast.Expr, httpAlias string) bool {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		expr = unary.X
	}
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return false
	}
	sel, ok := lit.Type.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == httpAlias && sel.Sel.Name == "Transport"
}

// isSafeTransportExpr 判断 Transport 字段表达式是否为 httpclient.NewSafeTransport(...)。
func isSafeTransportExpr(expr ast.Expr, clientAlias string) bool {
	if expr == nil || clientAlias == "" {
		return false
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != clientAlias {
		return false
	}
	return sel.Sel.Name == "NewSafeTransport"
}

func collectFuncRanges(file *ast.File) []*ast.FuncDecl {
	var out []*ast.FuncDecl
	for _, decl := range file.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok {
			out = append(out, fd)
		}
	}
	return out
}

// funcCallsSSRF 检查函数体（含嵌套字面量）或其直接引用的同包函数是否调用 ssrf.IsForbiddenIP / ssrf.Check。
func funcCallsSSRF(fd *ast.FuncDecl, alias string, funcs map[string][]*ast.FuncDecl, visited map[string]bool, depth int) bool {
	if fd == nil || fd.Body == nil || depth > 4 {
		return false
	}
	found := false
	refs := map[string]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch node := n.(type) {
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == alias && (sel.Sel.Name == "IsForbiddenIP" || sel.Sel.Name == "Check") {
					found = true
					return false
				}
			}
		case *ast.Ident:
			if _, ok := funcs[node.Name]; ok {
				refs[node.Name] = true
			}
		}
		return true
	})
	if found {
		return true
	}
	for name := range refs {
		if visited[name] {
			continue
		}
		visited[name] = true
		for _, target := range funcs[name] {
			if funcCallsSSRF(target, alias, funcs, visited, depth+1) {
				return true
			}
		}
	}
	return false
}

func testFuncExists(path, name string) bool {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return false
	}
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if ok && fd.Name != nil && fd.Name.Name == name {
			return true
		}
	}
	return false
}
