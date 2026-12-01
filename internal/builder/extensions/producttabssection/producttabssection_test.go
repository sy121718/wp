package producttabssection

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

func TestBuildViewCurrentBindsDescriptionAndSpecs(t *testing.T) {
	if _, err := BuildView(&Props{DataMode: ModeCurrent}, nil); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("当前商品缺少上下文应报错，实际 %v", err)
	}
	v, err := BuildView(&Props{
		DataMode: ModeCurrent,
		NavStyle: NavPills,
		Tabs: []ProductTabItem{
			{Title: "详情", Source: SourceDescription},
			{Title: "参数", Source: SourceSpecs},
			{Title: "售后", Source: SourceCustom, Content: "<p>质保两年</p>"},
		},
	}, stubContent{
		"product.description": "<p>高品质<strong>音频</strong>产品</p>",
		"product.specs":       `[{"name":"重量","value":"210g"}]`,
	})
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if len(v.Panels) != 3 || !strings.Contains(v.Panels[0].BodyHTML, "音频") || !strings.Contains(v.Panels[1].BodyHTML, "210g") {
		t.Fatalf("动态绑定选项卡渲染异常: %+v", v.Panels)
	}
}
