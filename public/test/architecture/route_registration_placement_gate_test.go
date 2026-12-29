package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// 路由注册只能写在 router 文件里：
//  1. 扫描 internal/module/**/http/*.go（生产代码，跳过 _test.go）；
//  2. 文件名是 *_router.go 或 router*.go 的免检；
//  3. 其余文件里出现非注释代码中的路由注册调用（.GET(...) / .POST(...) 等）即失败；
//  4. 豁免清单 public/test/architecture/testdata/route-registration-allow.txt
//     （格式：<go 相对路径> TAB <理由>）中的条目不再命中即失败，理由缺失、格式错误或重复也失败。
//
// 原 shell 脚本只按纯文本查 .GET(" / .POST("，这里改用 go/ast 解析：
// 注释天然忽略，同时覆盖 Gin 风格的全部 HTTP 方法且不要求路径是字符串字面量。

const routePlacementAllowPath = "public/test/architecture/testdata/route-registration-allow.txt"

// routeRegistrationMethods 是视为路由注册的调用方法名集合。
var routeRegistrationMethods = map[string]bool{
	"GET":     true,
	"POST":    true,
	"PUT":     true,
	"PATCH":   true,
	"DELETE":  true,
	"HEAD":    true,
	"OPTIONS": true,
	"Any":     true,
	"Handle":  true,
}

// routePlacementHit 表示一条落在非 router 文件里的路由注册。
type routePlacementHit struct {
	File   string // 相对 baseDir 的斜杠路径
	Line   int
	Method string
}

// isRouteRouterFile 判断文件名是否属于免检的 router 命名形状。
func isRouteRouterFile(name string) bool {
	return strings.HasSuffix(name, "_router.go") || (strings.HasPrefix(name, "router") && strings.HasSuffix(name, ".go"))
}

// scanRoutePlacement 扫描 scanRoot 下所有 */http 目录中的非 _test.go 文件，
// 跳过 router 命名文件，返回其中出现的路由注册调用；路径相对于 baseDir。
// 同时返回枚举到的 http 目录数，供调用方防止门禁静默空转。
func scanRoutePlacement(scanRoot, baseDir string) ([]routePlacementHit, int, error) {
	var hits []routePlacementHit
	dirs := 0
	err := filepath.WalkDir(scanRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(filepath.ToSlash(path), "/http") {
			return nil
		}
		dirs++
		entries, rerr := os.ReadDir(path)
		if rerr != nil {
			return rerr
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || isRouteRouterFile(name) {
				continue
			}
			filePath := filepath.Join(path, name)
			rel, rerr := filepath.Rel(baseDir, filePath)
			if rerr != nil {
				return rerr
			}
			rel = filepath.ToSlash(rel)
			fset := token.NewFileSet()
			file, perr := parser.ParseFile(fset, filePath, nil, 0)
			if perr != nil {
				return fmt.Errorf("解析 %s 失败：%w", filePath, perr)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !routeRegistrationMethods[sel.Sel.Name] {
					return true
				}
				hits = append(hits, routePlacementHit{
					File:   rel,
					Line:   fset.Position(call.Pos()).Line,
					Method: sel.Sel.Name,
				})
				return true
			})
		}
		return filepath.SkipDir
	})
	if err != nil {
		return nil, 0, err
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].File != hits[j].File {
			return hits[i].File < hits[j].File
		}
		if hits[i].Line != hits[j].Line {
			return hits[i].Line < hits[j].Line
		}
		return hits[i].Method < hits[j].Method
	})
	return hits, dirs, nil
}

// parseRoutePlacementAllowList 解析豁免清单文本并校验格式。
func parseRoutePlacementAllowList(raw string) (map[string]string, error) {
	allowed := make(map[string]string)
	for i, line := range strings.Split(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("第 %d 行格式错误（需要 <go 相对路径> TAB <理由>）：%q", i+1, line)
		}
		rel := strings.TrimSpace(parts[0])
		reason := strings.TrimSpace(parts[1])
		if rel == "" || reason == "" {
			return nil, fmt.Errorf("第 %d 行缺少路径或理由（格式：<go 相对路径> TAB <理由>）：%q", i+1, line)
		}
		if strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") ||
			strings.Contains(rel, "//") || rel != filepath.ToSlash(filepath.Clean(rel)) ||
			rel == ".." || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/../") {
			return nil, fmt.Errorf("第 %d 行路径必须是仓库相对的斜杠路径：%q", i+1, rel)
		}
		if _, dup := allowed[rel]; dup {
			return nil, fmt.Errorf("第 %d 行豁免路径重复：%s", i+1, rel)
		}
		allowed[rel] = reason
	}
	return allowed, nil
}

// readRoutePlacementAllowList 读取并解析豁免清单文件。
func readRoutePlacementAllowList(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取豁免清单失败：%w", err)
	}
	return parseRoutePlacementAllowList(string(raw))
}

// applyRoutePlacementAllowList 按豁免清单过滤命中项，并返回已不再命中的过期条目。
func applyRoutePlacementAllowList(hits []routePlacementHit, allowed map[string]string) (violations []routePlacementHit, stale []string) {
	hitAllowed := make(map[string]bool)
	for _, hit := range hits {
		if _, ok := allowed[hit.File]; ok {
			hitAllowed[hit.File] = true
			continue
		}
		violations = append(violations, hit)
	}
	for rel := range allowed {
		if !hitAllowed[rel] {
			stale = append(stale, rel)
		}
	}
	sort.Strings(stale)
	return violations, stale
}

// TestRouteRegistrationPlacementGate 校验真实仓库：路由注册只允许出现在 router 文件。
func TestRouteRegistrationPlacementGate(t *testing.T) {
	root := repoRoot(t)
	allowed, err := readRoutePlacementAllowList(filepath.Join(root, filepath.FromSlash(routePlacementAllowPath)))
	if err != nil {
		t.Fatalf("%v", err)
	}
	hits, dirs, err := scanRoutePlacement(filepath.Join(root, "internal", "module"), root)
	if err != nil {
		t.Fatalf("扫描路由注册落点失败：%v", err)
	}
	if dirs == 0 {
		t.Fatalf("没有枚举到任何 http 目录（internal/module）：目录结构变了？")
	}
	violations, stale := applyRoutePlacementAllowList(hits, allowed)
	if len(violations) > 0 {
		lines := make([]string, 0, len(violations))
		for _, hit := range violations {
			lines = append(lines, fmt.Sprintf("%s:%d: .%s 路由注册出现在非 router 文件", hit.File, hit.Line, hit.Method))
		}
		t.Fatalf("路由注册出现在非 router 文件：\n  %s\n"+
			"修法：把注册语句搬进同目录的 <模块>_router.go（API）或 <模块>_page_router.go（后台页面），"+
			"装配函数随注册一起搬；确实不能搬的登记进 %s 并写明理由。",
			strings.Join(lines, "\n  "), routePlacementAllowPath)
	}
	if len(stale) > 0 {
		t.Fatalf("豁免清单条目不再命中（已修好或文件已改名，请删掉这一条）：\n  %s",
			strings.Join(stale, "\n  "))
	}
	t.Logf("扫描 %d 个 http 目录，未发现非 router 注册", dirs)
}

// writeRoutePlacementProbe 在探针目录中写入一个文件。
func writeRoutePlacementProbe(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建探针目录失败：%v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入探针文件失败：%v", err)
	}
}

// TestRoutePlacementProbeNonRouterRejected 负向探针：非 router 文件里的注册必须被抓住。
func TestRoutePlacementProbeNonRouterRejected(t *testing.T) {
	root := t.TempDir()
	writeRoutePlacementProbe(t, root, "internal/module/bad/http/bad_sample_handle.go", `package badhttp

func SetupBad(rg interface{ GET(string, interface{}) }) {
	rg.GET("/bad", nil)
}
`)
	hits, dirs, err := scanRoutePlacement(filepath.Join(root, "internal", "module"), root)
	if err != nil {
		t.Fatalf("扫描探针失败：%v", err)
	}
	if dirs != 1 {
		t.Fatalf("期望枚举到 1 个 http 目录，实际 %d", dirs)
	}
	const wantFile = "internal/module/bad/http/bad_sample_handle.go"
	if len(hits) != 1 || hits[0].File != wantFile || hits[0].Method != "GET" || hits[0].Line != 4 {
		t.Fatalf("期望抓住 %s 的 GET 注册，实际：%+v", wantFile, hits)
	}
}

// TestRoutePlacementProbeRouterFilesAllowed 正向探针：router 命名文件必须免检。
func TestRoutePlacementProbeRouterFilesAllowed(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"mod_router.go", "router.go", "router_page.go"} {
		writeRoutePlacementProbe(t, root, "internal/module/ok/http/"+name, `package okhttp

func SetupOK(rg interface {
	GET(string, interface{})
	POST(string, interface{})
}) {
	rg.GET("/ok", nil)
	rg.POST("/ok", nil)
}
`)
	}
	hits, dirs, err := scanRoutePlacement(filepath.Join(root, "internal", "module"), root)
	if err != nil {
		t.Fatalf("扫描探针失败：%v", err)
	}
	if dirs != 1 {
		t.Fatalf("期望枚举到 1 个 http 目录，实际 %d", dirs)
	}
	if len(hits) != 0 {
		t.Fatalf("router 命名文件被误判成违规：%+v", hits)
	}
}

// TestRoutePlacementProbeCommentsIgnored 探针：注释（以及普通字符串）里的字样不得触发违规。
func TestRoutePlacementProbeCommentsIgnored(t *testing.T) {
	root := t.TempDir()
	writeRoutePlacementProbe(t, root, "internal/module/ok/http/ok_handle.go", `package okhttp

// rg.GET("/commented", nil)
/*
rg.POST("/block", nil)
*/
var _ = "example .GET(\"/in-string\", nil)"
`)
	hits, _, err := scanRoutePlacement(filepath.Join(root, "internal", "module"), root)
	if err != nil {
		t.Fatalf("扫描探针失败：%v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("注释/字符串被误判成路由注册：%+v", hits)
	}
}

// TestRoutePlacementProbeStaleAllowEntryFails 探针：豁免清单条目不再命中时必须失败。
func TestRoutePlacementProbeStaleAllowEntryFails(t *testing.T) {
	root := t.TempDir()
	const badRel = "internal/module/bad/http/bad_sample_handle.go"
	writeRoutePlacementProbe(t, root, badRel, `package badhttp

func SetupBad(rg interface{ GET(string, interface{}) }) {
	rg.GET("/bad", nil)
}
`)
	const staleRel = "internal/module/gone/http/gone_handle.go"
	allowed, err := parseRoutePlacementAllowList(
		"# header\n" +
			badRel + "\t历史原因暂不搬\n" +
			staleRel + "\t文件已改名\n",
	)
	if err != nil {
		t.Fatalf("解析豁免清单失败：%v", err)
	}
	hits, _, err := scanRoutePlacement(filepath.Join(root, "internal", "module"), root)
	if err != nil {
		t.Fatalf("扫描探针失败：%v", err)
	}
	violations, stale := applyRoutePlacementAllowList(hits, allowed)
	if len(violations) != 0 {
		t.Fatalf("已登记豁免的命中不应算违规：%+v", violations)
	}
	if len(stale) != 1 || stale[0] != staleRel {
		t.Fatalf("期望仅 %s 判为过期条目，实际：%v", staleRel, stale)
	}
}

// TestRoutePlacementAllowListFormatValidation 探针：理由为空、缺少 TAB、重复条目必须解析失败。
func TestRoutePlacementAllowListFormatValidation(t *testing.T) {
	cases := map[string]string{
		"缺少 TAB":   "internal/module/a/http/a_handle.go 理由\n",
		"理由为空":     "internal/module/a/http/a_handle.go\t\n",
		"路径为空":     "\t理由\n",
		"重复条目":     "internal/module/a/http/a_handle.go\t理由一\ninternal/module/a/http/a_handle.go\t理由二\n",
		"路径不是相对路径": "internal//module/a/http/a_handle.go\t理由\n",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseRoutePlacementAllowList(raw); err == nil {
				t.Fatalf("期望解析失败，实际通过：%q", raw)
			}
		})
	}
}

// 模块入口必须与 service 同级，避免旧目录躲过路由和控制器扫描。
func TestModuleEntryDirectoriesAreFlat(t *testing.T) {
	root := filepath.Join(repoRoot(t), "internal", "module")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(root, entry.Name(), "inbound")
		if _, err := os.Lstat(path); err == nil {
			t.Errorf("请将 %s 的子目录移至模块根目录", path)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}
