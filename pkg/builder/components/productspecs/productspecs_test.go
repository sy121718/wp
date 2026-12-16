package productspecs

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	if v, ok := s[field]; ok {
		return v, nil
	}
	return "", errors.New("missing")
}

func TestBuildViewStaticAndGrouping(t *testing.T) {
	v, err := BuildView(&Props{
		DataMode: ModeStatic,
		Layout:   LayoutCards,
		Specs: []SpecRow{
			{Group: "A", Name: "材质", Value: "钛合金"},
			{Group: "B", Name: "重量", Value: "210g"},
			{Group: "A", Name: "工艺", Value: "CNC 精雕"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildView(static): %v", err)
	}
	if len(v.Groups) != 2 || v.Groups[0].Title != "A" || len(v.Groups[0].Rows) != 2 {
		t.Fatalf("分组聚合顺序异常: %+v", v.Groups)
	}
}

func TestBuildViewCurrentProductJSONCompat(t *testing.T) {
	if _, err := BuildView(&Props{DataMode: ModeCurrent}, nil); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("当前商品缺少上下文应报错，实际 %v", err)
	}
	v, err := BuildView(&Props{DataMode: ModeCurrent}, stubContent{
		"product.specs": `[{"key":"weight","label":"净重","value":"240g"},{"name":"接口","value":"USB-C"}]`,
	})
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if v.Empty || len(v.Groups) != 1 || len(v.Groups[0].Rows) != 2 || v.Groups[0].Rows[0].Name != "净重" {
		t.Fatalf("参数兼容解析失败: %+v", v)
	}
}

func TestCompileCSSVars(t *testing.T) {
	var b core.CSSBuckets
	CompileCSS("s1", &Props{StripeBg: "#f9fafb", LabelWidth: "180px"}, &b)
	css := b.String()
	for _, want := range []string{"#f9fafb", "180px", ".sky-c-s1"} {
		if !strings.Contains(css, want) {
			t.Fatalf("样式缺少 %q\n%s", want, css)
		}
	}
}
