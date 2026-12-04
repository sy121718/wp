package engine

import (
	"io"
	"testing"
)

type benchRow struct {
	Title string
	Count int
}

var benchRows = []benchRow{
	{"alpha", 1}, {"beta", 2}, {"gamma", 3}, {"delta", 4},
}

// BenchmarkTemplateExecute 测「解析已缓存后」的执行路径：模板解析不进基准，
// 只测 Execute（变量解析、字段缓存、转义、写出）。
func BenchmarkTemplateExecute(b *testing.B) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("bench.jet", "{{range _, r := rows}}<li>{{r.Title}}={{r.Count}}</li>{{end}}")
	if err != nil {
		b.Fatalf("解析失败: %v", err)
	}
	vars := make(VarMap).Set("rows", benchRows)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := tpl.Execute(io.Discard, vars, nil); err != nil {
			b.Fatalf("执行失败: %v", err)
		}
	}
}

// BenchmarkTemplateExecuteNamedScope 测带作用域变量的执行路径（let 绑定 + 查找）。
func BenchmarkTemplateExecuteNamedScope(b *testing.B) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("bench-scope.jet", "{{range _, r := rows}}{{title := r.Title}}{{title}}:{{r.Count}};{{end}}")
	if err != nil {
		b.Fatalf("解析失败: %v", err)
	}
	vars := make(VarMap).Set("rows", benchRows)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := tpl.Execute(io.Discard, vars, nil); err != nil {
			b.Fatalf("执行失败: %v", err)
		}
	}
}
