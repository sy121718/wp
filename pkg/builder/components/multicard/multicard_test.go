package multicard

import (
	"strings"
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

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空卡片应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"cards":[{"label":" "}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("空标题应报错")
	}
}

func TestColsClamp(t *testing.T) {
	for in, want := range map[int]int{0: 3, 2: 2, 4: 4, 9: 3} {
		if got := colsOf(&Props{Columns: in}); got != want {
			t.Errorf("cols=%d → %d, want %d", in, got, want)
		}
	}
}

// 列数 1–6 三端可配、空端继承上一端；四种布局模式与每页条数有确定回落。
func TestMulticardResponsiveColumnsAndLayout(t *testing.T) {
	p := &Props{Columns: 4, ColumnsTablet: 2, LayoutMode: LayoutPaged, PageSize: 5}
	if got := colsOfDevice(p, "desktop"); got != 4 {
		t.Errorf("桌面列数 = %d, want 4", got)
	}
	if got := colsOfDevice(p, "tablet"); got != 2 {
		t.Errorf("平板列数 = %d, want 2", got)
	}
	if got := colsOfDevice(p, "mobile"); got != 2 {
		t.Errorf("手机列数应继承平板 = %d, want 2", got)
	}
	if got := layoutOf(p); got != LayoutPaged {
		t.Errorf("布局模式 = %q, want paged", got)
	}
	if got := pageSizeOf(p); got != 5 {
		t.Errorf("每页条数 = %d, want 5", got)
	}
	// 越界列数夹到默认；未知模式回落网格。
	p = &Props{Columns: 9, ColumnsTablet: 0, LayoutMode: "unknown", PageSize: 0}
	if got := colsOfDevice(p, "desktop"); got != defaultCols {
		t.Errorf("越界列数应回落默认 = %d, want %d", got, defaultCols)
	}
	if got := colsOfDevice(p, "mobile"); got != defaultCols {
		t.Errorf("越界继承应回落默认 = %d, want %d", got, defaultCols)
	}
	if got := layoutOf(p); got != LayoutGrid {
		t.Errorf("未知模式应回落 grid, got %q", got)
	}
	if got := pageSizeOf(p); got != defaultCols {
		t.Errorf("空每页条数应回落默认 = %d, want %d", got, defaultCols)
	}
}

func TestMulticardValidateColumns(t *testing.T) {
	c := &Component{}
	base := `{"cards":[{"label":"a"}],"columns":3`
	for _, tc := range []struct {
		extra string
		want  bool
	}{
		{`}`, false},
		{`,"columns":7}`, true},
		{`,"columnsMobile":0}`, false},
		{`,"columnsMobile":6}`, false},
		{`,"pageSize":10}`, true},
	} {
		err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(base + tc.extra)}, map[string]bool{})
		if (err != nil) != tc.want {
			t.Errorf("props %s: err=%v, 期望报错=%t", tc.extra, err, tc.want)
		}
	}
}

func TestBuildViewValueFallback(t *testing.T) {
	v := BuildView(parseProps(t, `{"cards":[{"label":"基础"},{"label":"专业","value":"pro"}]}`))
	if v.Cards[0].Value != "基础" || v.Cards[1].Value != "pro" {
		t.Errorf("value 回落不符: %+v", v.Cards)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("m", parseProps(t, `{"cards":[{"label":"a"}],"columns":2}`), &b)
	css := b.String()
	for _, want := range []string{"sky-mc-card", "repeat(2,", "sky-mc-tick", ":checked", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
