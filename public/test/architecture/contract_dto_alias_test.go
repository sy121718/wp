package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestContractStructsAliasDTO 守「contract = dto 类型别名」的模块拆分约定。
//
// 契约层（internal/module/<mod>/contract）只放接口与不可变 DTO。
// 如果某个契约结构体与同模块 dto 里的结构体字段完全同形，就应当写成
// `type X = <dto>.Y`（或同名别名）：结构体只保留一份，改 dto 自动透传，
// 也就不用再写逐字段拷贝的转换函数。
//
// 判据只认「字段名、顺序、类型完全相同」的结构体（忽略注释与 struct tag），
// 避免把语义不同的同名/同形类型误判成该删的副本。
//
// 修法：把 contract 里的 struct 声明改成类型别名；
// 若确实需要两套形状（例如校验前后的差异），请让字段产生真实差异，而不是复制。

type structField struct {
	names []string
	typ   string
}

type structShape struct {
	file   string
	fields []structField
}

func (s structShape) signature() string {
	var b strings.Builder
	for _, f := range s.fields {
		b.WriteString(strings.Join(f.names, ","))
		b.WriteString(" ")
		b.WriteString(f.typ)
		b.WriteString(";")
	}
	return b.String()
}

func parseStructShapes(t *testing.T, path string) map[string]structShape {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		t.Fatalf("解析 %s 失败: %v", path, err)
	}
	out := map[string]structShape{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Assign.IsValid() { // 已经是 `type X = Y` 别名
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok || st.Fields == nil || len(st.Fields.List) == 0 {
				continue
			}
			shape := structShape{file: filepath.Base(path)}
			for _, field := range st.Fields.List {
				names := make([]string, 0, len(field.Names))
				for _, n := range field.Names {
					names = append(names, n.Name)
				}
				if len(names) == 0 { // 嵌入字段
					names = []string{"<embedded>"}
				}
				shape.fields = append(shape.fields, structField{names: names, typ: types.ExprString(field.Type)})
			}
			out[ts.Name.Name] = shape
		}
	}
	return out
}

func moduleDirs(t *testing.T) []string {
	t.Helper()
	root := filepath.Join(repoRoot(t), "internal", "module")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("读取模块目录失败: %v", err)
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if st, err := os.Stat(filepath.Join(dir, "dto")); err == nil && st.IsDir() {
			if st, err := os.Stat(filepath.Join(dir, "contract")); err == nil && st.IsDir() {
				dirs = append(dirs, dir)
			}
		}
	}
	sort.Strings(dirs)
	return dirs
}

func goFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", dir, err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	sort.Strings(files)
	return files
}

func TestContractStructsAliasDTO(t *testing.T) {
	checked := 0
	for _, mod := range moduleDirs(t) {
		dtoShapes := map[string]structShape{}
		for _, path := range goFiles(t, filepath.Join(mod, "dto")) {
			for name, shape := range parseStructShapes(t, path) {
				dtoShapes[name] = shape
			}
		}
		for _, path := range goFiles(t, filepath.Join(mod, "contract")) {
			for name, shape := range parseStructShapes(t, path) {
				checked++
				for dtoName, dtoShape := range dtoShapes {
					if shape.signature() != dtoShape.signature() {
						continue
					}
					t.Errorf("%s：contract 结构体 %s 与 dto.%s 完全同形（%s）。\n"+
						"修法：改成类型别名 type %s = %s.%s，删掉逐字段转换；不要复制结构体。",
						filepath.Join(mod, "contract", shape.file), name, dtoName, dtoShape.file,
						name, filepath.Base(mod)+"dto", dtoName)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("没有扫描到任何 contract 结构体 —— 判据成了空转（路径或解析口径已失效）")
	}
}
