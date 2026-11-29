package aspectswitch

import (
	"math"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestSizesKeepArea(t *testing.T) {
	const area = 240000
	for _, r := range []string{"4:3", "1:1", "3:4"} {
		w, h := sizes(area, r)
		got := w * h
		// 浮点取整会有误差，允许 1% 以内。
		if math.Abs(float64(got-area))/area > 0.01 {
			t.Errorf("ratio=%s 面积 = %d, want ≈%d", r, got, area)
		}
	}
}

func TestSizesAspect(t *testing.T) {
	w, h := sizes(240000, "1:1")
	if w != h {
		t.Errorf("1:1 应宽高相等，实际 %dx%d", w, h)
	}
	w2, h2 := sizes(240000, "4:3")
	if w2 <= h2 {
		t.Errorf("4:3 应宽大于高，实际 %dx%d", w2, h2)
	}
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺图片应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"src":"javascript:1"}`)}, map[string]bool{}); err == nil {
		t.Fatal("危险协议应报错")
	}
}

func TestBuildViewRatios(t *testing.T) {
	v := BuildView(parseProps(t, `{"src":"/a.jpg","ratio":"1:1"}`))
	if len(v.Ratios) != 3 {
		t.Fatalf("应有三档比例，实际 %d", len(v.Ratios))
	}
	if !v.Ratios[1].Active {
		t.Error("1:1 应被标记为默认")
	}
}
