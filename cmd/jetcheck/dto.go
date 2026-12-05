package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// propRefPattern 抓模板里的 `.V.<Field>`（组件模板的 props 一律经 NodeView.V 暴露）。
var propRefPattern = regexp.MustCompile(`\.V\.([A-Za-z_][A-Za-z0-9_]*)`)

// componentProps 是一个组件目录里视图结构体（View）的字段集合。
//
// 组件模板里的 .V 指向 core.NodeView.V，它由组件自己的 jet.go 装配成
// `type View struct`；Props 是作者输入、字段名与模板不一致（派生字段如 IsEmbed
// 只存在于 View）。所以判据取 View 而不是 Props。
type componentProps struct {
	Fields map[string]struct{}
	// Found 为 false 表示该目录没有 Props 结构体（例如纯叶子/扩展组件），跳过检查。
	Found bool
}

// structIndex 是一个目录里的结构体定义表与 import 别名表。
type structIndex struct {
	structs map[string]*ast.StructType
	aliases map[string]string // 类型别名 → 目标类型名
	imports map[string]string // 包别名 → import 路径
}

// indexCache 缓存已解析目录，跨组件复用时避免重复解析。
var indexCache = map[string]*structIndex{}

// loadIndex 解析一个目录下的 Go 源码（跳过测试文件）。
func loadIndex(dir string) *structIndex {
	if cached, ok := indexCache[dir]; ok {
		return cached
	}
	index := &structIndex{
		structs: map[string]*ast.StructType{},
		aliases: map[string]string{},
		imports: map[string]string{},
	}
	indexCache[dir] = index
	entries, err := os.ReadDir(dir)
	if err != nil {
		return index
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if parseErr != nil {
			continue
		}
		for _, spec := range file.Imports {
			importPath := strings.Trim(spec.Path.Value, `"`)
			alias := importPath[strings.LastIndex(importPath, "/")+1:]
			if spec.Name != nil && spec.Name.Name != "" {
				alias = spec.Name.Name
			}
			index.imports[alias] = importPath
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				switch typ := typeSpec.Type.(type) {
				case *ast.StructType:
					index.structs[typeSpec.Name.Name] = typ
				case *ast.Ident:
					index.aliases[typeSpec.Name.Name] = typ.Name
				}
			}
		}
	}
	return index
}

// collectComponentProps 解析组件目录下的 Go 源码，取视图结构体（View，含嵌入字段）的字段名。
func collectComponentProps(dir string) componentProps {
	index := loadIndex(dir)
	structs, aliases := index.structs, index.aliases
	// 模板里的 .V 是渲染期视图，不是 Props：组件在自己的 jet.go 里定义
	// `type View struct` 并据此装配 NodeView.V。先认 View，再退回 Props。
	view, ok := structs["View"]
	if !ok {
		if target, aliased := aliases["View"]; aliased {
			view, ok = structs[target]
		}
	}
	if !ok {
		return componentProps{}
	}

	fields := map[string]struct{}{}
	unknown := collectStructFieldsInDir(view, index, fields, map[string]bool{}, 0)
	if unknown {
		// 嵌入类型解析不到（跨模块、生成代码等）时字段集不完整，
		// 此时报错只会变成误报：整块跳过，宁可漏查也不假红。
		return componentProps{}
	}
	return componentProps{Fields: fields, Found: true}
}

// collectStructFieldsInDir 递归展开嵌入字段，跨包嵌入按 import 路径定位到兄弟目录。
//
// 组件经常嵌入另一个组件的视图（如 layoutslot 嵌入 globalref.View）：
// 解析不到就会被误判成「模板引用了不存在的字段」。
func collectStructFieldsInDir(
	st *ast.StructType,
	index *structIndex,
	out map[string]struct{},
	seen map[string]bool,
	depth int,
) bool {
	if st == nil || depth > 4 {
		return true
	}
	unknown := false
	for _, field := range st.Fields.List {
		if len(field.Names) > 0 {
			for _, name := range field.Names {
				if name.IsExported() {
					out[name.Name] = struct{}{}
				}
			}
			continue
		}
		typeName := embeddedTypeName(field.Type)
		if typeName == "" {
			continue
		}
		targetIndex, targetName := index, typeName
		if selector, ok := field.Type.(*ast.SelectorExpr); ok {
			if pkgIdent, isIdent := selector.X.(*ast.Ident); isIdent {
				importPath := index.imports[pkgIdent.Name]
				if localDir := localDirOfImport(importPath); localDir != "" {
					targetIndex = loadIndex(localDir)
				}
			}
		}
		target, ok := targetIndex.structs[targetName]
		if !ok {
			if aliased, hasAlias := targetIndex.aliases[targetName]; hasAlias {
				target, ok = targetIndex.structs[aliased]
				targetName = aliased
			}
		}
		if !ok {
			unknown = true
			continue
		}
		if seen[targetName] {
			continue
		}
		seen[targetName] = true
		if collectStructFieldsInDir(target, targetIndex, out, seen, depth+1) {
			unknown = true
		}
	}
	return unknown
}

// localDirOfImport 把模块内 import 路径映射成磁盘目录（模块外或仓库外返回空）。
func localDirOfImport(importPath string) string {
	const modulePrefix = "go_wp/"
	if !strings.HasPrefix(importPath, modulePrefix) {
		return ""
	}
	root := repoRootDir()
	if root == "" {
		return ""
	}
	return filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(importPath, modulePrefix)))
}

// repoRootDir 从当前工作目录向上找到含 go.mod 的目录（进程内只算一次）。
var repoRootDir = func() func() string {
	var cached string
	var once bool
	return func() string {
		if once {
			return cached
		}
		once = true
		dir, err := os.Getwd()
		if err != nil {
			return ""
		}
		for {
			if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
				cached = dir
				return cached
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				return ""
			}
			dir = parent
		}
	}
}()

// embeddedTypeName 取嵌入字段的类型名（`core.TextStyle` → TextStyle）。
func embeddedTypeName(expr ast.Expr) string {
	switch typ := expr.(type) {
	case *ast.Ident:
		return typ.Name
	case *ast.SelectorExpr:
		return typ.Sel.Name
	case *ast.StarExpr:
		return embeddedTypeName(typ.X)
	}
	return ""
}

// checkComponentDTO 校验模板里的 .V.<Field> 都存在于该组件的 Props 结构体。
//
// 组件模板的 props 是强类型的（core.Atom[Props]），写错字段名在渲染期才炸；
// 这里把可静态判定的部分提前到门禁里。
func checkComponentDTO(rel, content, dir string) []string {
	props := collectComponentProps(dir)
	if !props.Found {
		return nil
	}
	var issues []string
	for _, m := range propRefPattern.FindAllStringSubmatchIndex(content, -1) {
		name := content[m[2]:m[3]]
		if _, ok := props.Fields[name]; ok {
			continue
		}
		line := 1 + strings.Count(content[:m[0]], "\n")
		issues = append(issues, fmt.Sprintf(
			"%s:%d: 模板引用了 Props 里不存在的字段 .V.%s（可用字段：%s）",
			rel, line, name, strings.Join(sortedKeys(props.Fields), ", "),
		))
	}
	return issues
}

// sortedKeys 返回字典序键表（报错信息要稳定，便于回归对比）。
func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	if len(out) > 12 {
		out = append(out[:12], "…")
	}
	return out
}
