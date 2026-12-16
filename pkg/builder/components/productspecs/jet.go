package productspecs

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type SpecGroup struct {
	Title string
	Rows  []SpecRow
}

type View struct {
	Layout    string
	Empty     bool
	EmptyText string
	Groups    []SpecGroup
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		Layout:    effectiveLayout(p),
		EmptyText: strings.TrimSpace(p.EmptyText),
	}
	var rows []SpecRow
	useCurrent := effectiveMode(p) == ModeCurrent || (strings.TrimSpace(p.DataMode) == "" && content != nil && len(p.Specs) == 0)
	if useCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将商品规格参数表放在商品详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		raw, err := content.ResolveString(effectiveSpecsField(p))
		if err != nil {
			return View{}, fmt.Errorf("解析商品参数字段失败: %w", err)
		}
		rows = ParseSpecRows(strings.TrimSpace(raw))
	} else {
		for _, r := range p.Specs {
			name := strings.TrimSpace(r.Name)
			val := strings.TrimSpace(r.Value)
			if name == "" && val == "" {
				continue
			}
			rows = append(rows, SpecRow{
				Group: strings.TrimSpace(r.Group),
				Name:  name,
				Value: val,
			})
		}
	}
	if len(rows) == 0 {
		view.Empty = true
		return view, nil
	}
	view.Groups = GroupSpecRows(rows)
	return view, nil
}

// ParseSpecRows 兼容 [{group,name,value}] 与 [{key,value}] 两种商品规格载荷。
func ParseSpecRows(raw string) []SpecRow {
	if raw == "" {
		return nil
	}
	var list []struct {
		Group string `json:"group"`
		Name  string `json:"name"`
		Key   string `json:"key"`
		Label string `json:"label"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	out := make([]SpecRow, 0, len(list))
	for _, it := range list {
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = strings.TrimSpace(it.Label)
		}
		if name == "" {
			name = strings.TrimSpace(it.Key)
		}
		val := strings.TrimSpace(it.Value)
		if name == "" && val == "" {
			continue
		}
		out = append(out, SpecRow{
			Group: strings.TrimSpace(it.Group),
			Name:  name,
			Value: val,
		})
	}
	return out
}

func GroupSpecRows(rows []SpecRow) []SpecGroup {
	order := []string{}
	byGroup := map[string][]SpecRow{}
	for _, r := range rows {
		g := strings.TrimSpace(r.Group)
		if _, ok := byGroup[g]; !ok {
			order = append(order, g)
		}
		byGroup[g] = append(byGroup[g], r)
	}
	out := make([]SpecGroup, 0, len(order))
	for _, g := range order {
		out = append(out, SpecGroup{Title: g, Rows: byGroup[g]})
	}
	return out
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "product_specs", CompileCSS, BuildView)
}
