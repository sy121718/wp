package architecture

import (
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// T7 后模板统一使用执行期 t / tf / tn；扫描新形态，不把旧 data 取词当唯一入口。
var templateKeyCall = regexp.MustCompile(`(?m)(?:^|[^\w.])t\s*\(\s*"([^"]*)"`)

var templateComment = regexp.MustCompile("(?s)<!--.*?-->|\\{\\*.*?\\*\\}")

// flatUIKey 是 AGENTS.md 规定的扁平短 key 形态：ASCII 字母数字、首字符字母、长度 1–15。
var flatUIKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,14}$`)

func uiKeyAllowed(key string) bool {
	return flatUIKey.MatchString(key)
}

func TestTemplateTranslateKeysStayInUIDomain(t *testing.T) {
	root := filepath.Join(repoRoot(t), "internal", "templates")

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if ext := filepath.Ext(path); ext != ".html" && ext != ".jet" {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rel, _ := filepath.Rel(root, path)
		code := templateComment.ReplaceAllString(string(body), "")
		for _, m := range templateKeyCall.FindAllStringSubmatch(code, -1) {
			key := m[1]
			if !uiKeyAllowed(key) {
				t.Errorf("%s 的界面词条 %q 必须是扁平短 key", rel, key)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
}

func TestErrMsgEnumKeysAreFlat(t *testing.T) {
	root := repoRoot(t)
	dirs, err := filepath.Glob(filepath.Join(root, "internal", "module", "*", "enums"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("找不到模块枚举目录：%v", err)
	}
	dirs = append(dirs, filepath.Join(root, "pkg", "enums"))
	args := []string{"list", "-export", "-deps", "-f", "{{if .Export}}{{.ImportPath}}\t{{.Export}}{{end}}"}
	packages := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		packages = append(packages, filepath.ToSlash(rel))
		args = append(args, "./"+packages[len(packages)-1])
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("加载枚举常量值失败：%v\n%s", err, out)
	}
	exports := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if pkg, path, ok := strings.Cut(line, "\t"); ok {
			exports[pkg] = path
		}
	}
	fset := token.NewFileSet()
	// 读取编译器常量值，覆盖别名、拼接和隐式重复声明，不只匹配字符串字面量。
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})
	checked := 0
	for i, dir := range dirs {
		pkg, err := imp.Import("go_wp/" + packages[i])
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range goFiles(t, dir) {
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.CONST {
					continue
				}
				for _, spec := range gen.Specs {
					for _, name := range spec.(*ast.ValueSpec).Names {
						if !strings.HasPrefix(name.Name, "Err") && !strings.HasPrefix(name.Name, "Msg") {
							continue
						}
						obj, ok := pkg.Scope().Lookup(name.Name).(*types.Const)
						if !ok {
							t.Errorf("%s 找不到常量 %s", fset.Position(name.Pos()), name.Name)
							continue
						}
						if obj.Val().Kind() != constant.String {
							continue
						}
						checked++
						if key := constant.StringVal(obj.Val()); !flatUIKey.MatchString(key) {
							t.Errorf("%s 的 %s = %q 不是扁平短 key", fset.Position(name.Pos()), name.Name, key)
						}
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("未扫描到 Err/Msg 字符串常量")
	}
	t.Logf("检查了 %d 个 Err/Msg 字符串常量", checked)
}

var errorConstantName = regexp.MustCompile("^Err[A-Z]")

var pendingMsgTextDomain = map[string]int{}

func msgKeyIsErrorFact(value ast.Expr) bool {
	switch v := value.(type) {
	case *ast.SelectorExpr:
		return errorConstantName.MatchString(v.Sel.Name)
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return false
		}
		key, err := strconv.Unquote(v.Value)
		if err != nil {
			return false
		}
		return errorConstantName.MatchString(key)
	}
	return false
}

func TestMsgKeysStayInUIDomain(t *testing.T) {
	root := filepath.Join(repoRoot(t), "internal", "module")
	remaining := map[string]int{}

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !strings.Contains(filepath.ToSlash(path), "/inbound/http/") {
			return nil
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		fromRoot, _ := filepath.Rel(root, path)
		rel := filepath.ToSlash(filepath.Join("internal", "module", fromRoot))
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.CompositeLit)
			if !ok {
				return true
			}
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if ident, ok := kv.Key.(*ast.Ident); !ok || ident.Name != "Key" {
					continue
				}
				if !msgKeyIsErrorFact(kv.Value) {
					continue
				}
				remaining[rel]++
				if budget, ok := pendingMsgTextDomain[rel]; ok && remaining[rel] <= budget {
					continue
				}
				t.Errorf("%s:%d 用错误 key 当界面文案（Key 应取扁平短界面词条或 text.InternalKey）", rel, fset.Position(kv.Pos()).Line)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("遍历控制器目录失败: %v", err)
	}
	for file, budget := range pendingMsgTextDomain {
		switch {
		case remaining[file] == 0:
			t.Errorf("%s 已不再用错误 key 当界面文案，请从 pendingMsgTextDomain 删掉这条", file)
		case remaining[file] < budget:
			t.Errorf("%s 的混用处数已降到 %d（登记 %d），请同步改小清单里的数字", file, remaining[file], budget)
		}
	}
}
