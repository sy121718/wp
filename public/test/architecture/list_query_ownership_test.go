package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// 只检查同一 DTO 中既绑定为切片又明确要求带回列表的查询键。
// 独立的详情 DTO 可以只声明返回条件，批量操作的 ids 等也无需加入返回条件。
func TestListQueryRetainsMultiSelect(t *testing.T) {
	root := repoRoot(t)
	for _, path := range goFilesUnder(t, filepath.Join(root, "internal", "module"), func(path string) bool {
		return filepath.Base(filepath.Dir(path)) == "dto" && !strings.HasSuffix(path, "_test.go")
	}) {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return false
			}
			var keys string
			multi := map[string]bool{}
			for _, f := range st.Fields.List {
				if f.Tag == nil {
					continue
				}
				raw, err := strconv.Unquote(f.Tag.Value)
				if err != nil {
					t.Fatal(err)
				}
				tag := reflect.StructTag(raw)
				if len(f.Names) == 1 && f.Names[0].Name == "ListQuery" {
					keys = tag.Get("listquery")
				}
				if a, ok := f.Type.(*ast.ArrayType); ok && a.Len == nil {
					key, _, _ := strings.Cut(tag.Get("form"), ",")
					if key != "" && key != "-" {
						multi[key] = true
					}
				}
			}
			for key := range strings.SplitSeq(keys, ",") {
				key = strings.TrimSpace(key)
				if multi[key] {
					t.Errorf("%s %s 的多选键 %s 在 listquery 中应写为 %s[]，否则只会返回首项", relToRoot(t, root, path), spec.Name, key, key)
				}
			}
			return false
		})
	}
}
