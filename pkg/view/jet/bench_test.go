package jet

import (
	"net/http/httptest"
	"testing"

	jet "go_wp/pkg/view/engine"
)

type benchRow struct {
	Title string
	Count int
}

var benchRenderRows = []benchRow{{"alpha", 1}, {"beta", 2}, {"gamma", 3}, {"delta", 4}}

// BenchmarkJetInstanceRender 覆盖本仓真实渲染路径：取模板、组装 vars、
// 写入缓冲、交给 ResponseWriter。用于量出缓冲区池化的收益。
func BenchmarkJetInstanceRender(b *testing.B) {
	loader := jet.NewInMemLoader()
	loader.Set("bench.html", "<ul>{{range _, r := .rows}}<li>{{r.Title}}={{r.Count}}</li>{{end}}</ul>")
	set := jet.NewSet(loader, jet.WithSafeWriter(nil))

	inst := &jetInstance{
		set:  set,
		name: "bench.html",
		data: map[string]any{"rows": benchRenderRows},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		if err := inst.Render(rec); err != nil {
			b.Fatalf("渲染失败: %v", err)
		}
	}
}
