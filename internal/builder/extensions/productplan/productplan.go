// Package productplan 实现 商品搭配清单 组件（core.Atom[P] 契约：Props 解码/子节点禁用/Advanced 校验统一由 Atom 处理）。
package productplan

import (
	_ "embed"
	"fmt"
	"net/url"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productplan"

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("productplan", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initProductplan"},
		Feats:         []string{"data-productplan"},
		Source:        enhanceJS,
		DeferViewport: false,
	})
}

// Widget 是组件契约：Props 的 l10n/ct 标签即字段元数据唯一来源。
var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		CollectionProp:  "collectionSource",
		DisplayName:     "商品搭配清单",
		Hint:            "挑选规格、组合收藏、跨页面复查",
		PaletteCategory: core.PaletteCategoryCommerce,
		PaletteIcon:     "component",
		DefaultProps: map[string]any{
			"text": "搭配清单", "mode": "list", "currency": "¥", "limit": 16, "collectionSource": "content:product",
		},
		ContentKeys:   []string{"text"},
		ValidateExtra: validateExtra,
	},
}}

type Component struct{ core.Atom[Props] }

func (*Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{AlignKey: "items", Field: "slug", Noun: "预选商品", Label: "商品网址别名", AddText: "+ 添加商品", Plain: true, Extra: []core.RepeaterExtra{{Key: "options", Label: "规格键值（如 size=m&color=blue）", Kind: "text"}}}
}

type Pick struct {
	ID      string `json:"id,omitempty" l10n:"-"`
	Slug    string `json:"slug" l10n:"-"`
	Options string `json:"options,omitempty" l10n:"-"`
}
type Props struct {
	Mode             string             `json:"mode,omitempty" ct:"select,list=清单入口,detail=查看指定规格,group=收藏整组,default=list,sec=content,label=用途" l10n:"-"`
	Text             string             `json:"text,omitempty" ct:"text,maxlen=60,sec=content,label=按钮名称" l10n:"plain"`
	Currency         string             `json:"currency,omitempty" ct:"text,maxlen=8,sec=content,label=货币符号" l10n:"-"`
	CollectionSource string             `json:"collectionSource,omitempty" ct:"select,content:product=已发布商品,default=content:product,sec=collection,label=数据源" l10n:"-"`
	Limit            int                `json:"limit,omitempty" ct:"int,min=1,max=100,default=16,sec=content,label=可选商品上限"`
	Capture          bool               `json:"capture,omitempty" ct:"bool,sec=content,label=点击商品链接打开选规格弹窗"`
	Compact          bool               `json:"compact,omitempty" ct:"bool,sec=style,label=仅显示书签与数量"`
	Items            []Pick             `json:"items,omitempty"`
	Advanced         core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, _ string) error {
	if p.Mode != "" && p.Mode != "list" && p.Mode != "detail" && p.Mode != "group" {
		return fmt.Errorf("未知清单用途")
	}
	if p.CollectionSource != "" && p.CollectionSource != "content:product" {
		return fmt.Errorf("仅支持商品集合")
	}
	if p.Limit < 0 || p.Limit > 100 || len(p.Items) > 16 || p.Mode == "detail" && len(p.Items) > 1 {
		return fmt.Errorf("商品数量超出范围")
	}
	seen := map[string]bool{}
	for _, pick := range p.Items {
		if pick.Slug == "" || seen[pick.Slug] || len(pick.Slug) > 240 || strings.ContainsAny(pick.Slug, "/?#") || len(pick.Options) > 512 {
			return fmt.Errorf("商品别名为空、重复或格式错误")
		}
		seen[pick.Slug] = true
		values, err := url.ParseQuery(pick.Options)
		if err != nil {
			return fmt.Errorf("商品预选规格无效: %w", err)
		}
		for k, v := range values {
			if k == "" || len(v) != 1 || v[0] == "" {
				return fmt.Errorf("预选规格需使用唯一的键值对")
			}
		}
	}
	return nil
}

//go:embed productplan.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	// 入口和独立挂载边界共用一份组件样式；高级显隐仍只作用于入口节点。
	nodeClass := core.NodeClass(id)
	sel := ":is(." + nodeClass + ", ." + nodeClass + "--plan-surface)"
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, map[string]string{"hub": core.BoolVar(p.Mode == "" || p.Mode == "list")}); err != nil {
		core.ReportCSSCompileFailure("productplan", err)
	}
}

//go:embed productplan.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
