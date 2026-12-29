package routers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// 控制器和任务使用本模块具体服务。跨模块依赖、回调和外部适配器仍可使用契约。
func TestModuleUsesOwnConcreteService(t *testing.T) {
	root := filepath.Join("..", "module")
	modules, err := filepath.Glob(filepath.Join(root, "*", "contract"))
	if err != nil || len(modules) == 0 {
		t.Fatalf("读取模块契约目录失败 %v", err)
	}
	fset := token.NewFileSet()
	for _, dir := range modules {
		module := filepath.Dir(dir)
		path := "go_wp/internal/module/" + filepath.Base(module) + "/contract"
		services := map[string]bool{}
		var pkg string
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			src, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			pkg = src.Name.Name
			for node := range ast.Preorder(src) {
				if spec, ok := node.(*ast.TypeSpec); ok && strings.HasSuffix(spec.Name.Name, "Service") {
					if _, ok := spec.Type.(*ast.InterfaceType); ok {
						services[spec.Name.Name] = true
					}
				}
			}
		}
		if len(services) == 0 {
			continue
		}
		err = filepath.WalkDir(module, func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if file != module && filepath.Dir(file) == module && entry.Name() != "http" && entry.Name() != "tasks" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
				return nil
			}
			src, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, imp := range src.Imports {
				if strings.Trim(imp.Path.Value, "\"`") != path {
					continue
				}
				name := pkg
				if imp.Name != nil {
					name = imp.Name.Name
				}
				for node := range ast.Preorder(src) {
					sel, ok := node.(*ast.SelectorExpr)
					if !ok || !services[sel.Sel.Name] {
						continue
					}
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
						t.Errorf("%s 同模块请直接使用具体服务，移除 %s.%s", fset.Position(sel.Pos()), name, sel.Sel.Name)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
