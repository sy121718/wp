package moduleroutes

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
)

// ManifestDecl 来自模块 http 包的静态声明，体检工具和门禁使用同一套判据。
type ManifestDecl struct {
	File, Name         string
	Tables, I18nShards []string
}

func ReadManifest(dir string) (ManifestDecl, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return ManifestDecl{}, err
	}
	var decl ManifestDecl
	var provider bool
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return ManifestDecl{}, err
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fn.Recv != nil && fn.Name.Name == "ModuleManifest" {
				provider = true
			}
			if fn.Recv != nil || fn.Name.Name != "Manifest" {
				continue
			}
			if decl.File != "" {
				return decl, fmt.Errorf("%s 和 %s 重复声明 Manifest", path, decl.File)
			}
			decl, err = parseManifest(path, fn)
			if err != nil {
				return decl, err
			}
		}
	}
	if decl.File == "" {
		return decl, fmt.Errorf("%s 中缺少 Manifest() 声明", dir)
	}
	if !provider {
		return decl, fmt.Errorf("%s 缺少 ModuleManifest() 方法", dir)
	}
	return decl, nil
}

func parseManifest(path string, fn *ast.FuncDecl) (ManifestDecl, error) {
	decl := ManifestDecl{File: filepath.Base(path)}
	if fn.Type.Params.NumFields() != 0 || fn.Type.Results.NumFields() != 1 || fn.Body == nil || len(fn.Body.List) != 1 {
		return decl, fmt.Errorf("%s 的 Manifest() 必须直接返回 modulekit.Manifest 字面量", path)
	}
	sel, ok := fn.Type.Results.List[0].Type.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Manifest" {
		return decl, fmt.Errorf("%s 的 Manifest() 返回类型有误", path)
	}
	if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "modulekit" {
		return decl, fmt.Errorf("%s 的 Manifest() 必须返回 modulekit.Manifest", path)
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return decl, fmt.Errorf("%s 的 Manifest() 缺少单个返回值", path)
	}
	lit, ok := ret.Results[0].(*ast.CompositeLit)
	if !ok {
		return decl, fmt.Errorf("%s 的 Manifest() 必须直接返回字面量", path)
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Name":
			decl.Name = stringLiteral(kv.Value)
		case "Tables", "I18nShards":
			list, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return decl, fmt.Errorf("%s 的 %s 需为切片字面量", path, key.Name)
			}
			for _, v := range list.Elts {
				name := stringLiteral(v)
				if name == "" || strings.ContainsAny(name, `/\`) {
					return decl, fmt.Errorf("%s 的 %s 含无效文件名", path, key.Name)
				}
				if key.Name == "Tables" {
					decl.Tables = append(decl.Tables, name)
				} else {
					decl.I18nShards = append(decl.I18nShards, name)
				}
			}
		}
	}
	if decl.Name == "" {
		return decl, fmt.Errorf("%s 的 Manifest.Name 不能为空", path)
	}
	return decl, nil
}

func stringLiteral(e ast.Expr) string {
	if bl, ok := e.(*ast.BasicLit); ok && bl.Kind == token.STRING {
		s, err := strconv.Unquote(bl.Value)
		if err == nil {
			return s
		}
	}
	return ""
}
