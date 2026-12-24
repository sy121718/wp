package templates

import (
	"bytes"
	"fmt"
	"testing"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
)

// BenchmarkAdminWarehouseList 测已编译后台整页的请求作用域创建和渲染，复用输出缓冲区。
// 业务数据与授权结果预先准备，不计入数据库查询、策略加载或模板编译。
func BenchmarkAdminWarehouseList(b *testing.B) {
	set := jet.NewSet(testTemplateLoader(), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	tmpl, err := set.GetTemplate("admin/inventory/inventory_warehouses.html")
	if err != nil {
		b.Fatal(err)
	}
	rows := make([]map[string]any, 20)
	for i := range rows {
		rows[i] = map[string]any{
			"ID": fmt.Sprintf("w%d", i), "Code": fmt.Sprintf("W%03d", i), "Name": fmt.Sprintf("仓库%d", i),
			"Status": "active", "Type": "self", "IsDefault": i == 0, "Sort": i,
		}
	}
	for _, write := range []bool{false, true} {
		b.Run(fmt.Sprintf("write=%t", write), func(b *testing.B) {
			access := func(path string, method ...string) bool {
				return write || len(method) == 0 || method[0] == "GET"
			}
			data := groupDData(map[string]any{
				"Projects": groupDProjects(), "SelectedProject": "pr1", "Warehouses": rows, "canAccess": access,
			})
			scope := groupDRenderScope()
			var buf bytes.Buffer
			run := func() {
				buf.Reset()
				vars := scope.VarMap()
				vars.Set("canAccess", access)
				if err := tmpl.Execute(&buf, vars, data); err != nil {
					b.Fatal(err)
				}
			}
			run()
			if !bytes.Contains(buf.Bytes(), []byte("仓库19")) || bytes.Contains(buf.Bytes(), []byte("/admin/inventory/warehouses/bulk-delete")) != write {
				b.Fatal("仓库行或写权限未按预期渲染")
			}
			b.ReportAllocs()
			b.SetBytes(int64(buf.Len()))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				run()
			}
		})
	}
}
