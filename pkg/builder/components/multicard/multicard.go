// Package multicard 实现多选卡片：整张卡片可点选/取消，选中高亮。
//
// 语料来源 Motion Prompt #1-036（Multi-select cards）：卡片可多选，
// 选中时描边高亮 + 角标对勾。原生 checkbox 做语义与表单。
package multicard

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.multicard"

const (
	maxCards    = 9
	defaultCols = 3
	minCols     = 1
	maxCols     = 6
)

// 布局模式：网格（默认） / 横向轮播 / 分页网格 / 固定数量列。
// 固定数量列用 columns 指定每行列数，其余模式沿用三端列数。
const (
	LayoutGrid      = "grid"
	LayoutCarousel  = "carousel"
	LayoutPaged     = "paged"
	LayoutFixedCols = "fixed"
)

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"title": "sky-mc-label", "text": "sky-mc-desc"})
	core.RegisterTemplate("multicard", multicardTemplate)
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"columns":       3,
			"columnsTablet": 2,
			"columnsMobile": 1,
			"cards": []any{
				map[string]any{"label": "基础版", "desc": "适合个人"},
				map[string]any{"label": "专业版", "desc": "适合团队"},
				map[string]any{"label": "企业版", "desc": "适合大型组织"},
			},
		},
		DisplayName: "多选卡片", Hint: "整卡多选",
		ContentKeys: []string{"cards"},
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "cards", Field: "label", Noun: "卡片", Label: "标题", AddText: "+ 添加卡片",
		Extra: []core.RepeaterExtra{
			{Key: "desc", Label: "描述", Kind: "text"},
			{Key: "value", Label: "提交值", Kind: "text"},
			{Key: "category", Label: "筛选分类", Kind: "text"},
			{Key: "checked", Label: "默认选中"},
		},
		Plain: true,
	}
}

type Card struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label    string `json:"label,omitempty" l10n:"plain"`
	Desc     string `json:"desc,omitempty" ct:"text,maxlen=80,sec=content,label=描述" l10n:"text"`
	Value    string `json:"value,omitempty" ct:"text,maxlen=40,sec=content,label=提交值" l10n:"-"`
	Category string `json:"category,omitempty" ct:"text,maxlen=60,sec=content,label=筛选分类" l10n:"-"`
	Checked  bool   `json:"checked,omitempty" ct:"bool,sec=content,label=默认选中"`
}

type Props struct {
	Cards []Card `json:"cards,omitempty"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名" l10n:"-"`

	// LayoutMode 决定卡片的排布方式；分页模式的每页条数由 PageSize 控制。
	LayoutMode string `json:"layoutMode,omitempty" ct:"select,grid=网格,carousel=轮播,paged=分页网格,fixed=固定数量列,default=grid,sec=layout,label=布局模式" l10n:"-"`
	PageSize   int    `json:"pageSize,omitempty" ct:"slider,min=1,max=9,default=3,sec=layout,label=每页卡片数,showif=layoutMode:paged"`

	// 列数 1–6 三端可配：桌面为主值，平板/手机留空则继承上一端；
	// 老文档的 columns（整数）仍作为桌面端回落，避免历史产物漂移。
	Columns       int `json:"columns,omitempty" ct:"select,1=一列,2=两列,3=三列,4=四列,5=五列,6=六列,default=3,sec=layout,label=桌面列数"`
	ColumnsTablet int `json:"columnsTablet,omitempty" ct:"select,1=一列,2=两列,3=三列,4=四列,5=五列,6=六列,sec=layout,label=平板列数"`
	ColumnsMobile int `json:"columnsMobile,omitempty" ct:"select,1=一列,2=两列,3=三列,4=四列,5=五列,6=六列,sec=layout,label=手机列数"`

	Gap string `json:"gap,omitempty" ct:"dimension,maxlen=20,default=12px,sec=layout,label=卡片间距" l10n:"-"`

	CardRadius string `json:"cardRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色" l10n:"-"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 多选卡片为原子组件，不允许子节点", node.ID)
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	for _, c := range []struct {
		name string
		n    int
	}{{"桌面列数", p.Columns}, {"平板列数", p.ColumnsTablet}, {"手机列数", p.ColumnsMobile}} {
		if c.n != 0 && (c.n < minCols || c.n > maxCols) {
			return fmt.Errorf("节点 %s: %s必须在 1~%d 之间: %d", node.ID, c.name, maxCols, c.n)
		}
	}
	if p.PageSize != 0 && (p.PageSize < 1 || p.PageSize > maxCards) {
		return fmt.Errorf("节点 %s: 每页卡片数必须在 1~%d 之间: %d", node.ID, maxCards, p.PageSize)
	}
	if p.Gap != "" && !core.IsSafeCSSValue(p.Gap) {
		return fmt.Errorf("节点 %s: 无效的卡片间距: %q", node.ID, p.Gap)
	}
	if p.CardRadius != "" && !core.IsSafeCSSValue(p.CardRadius) {
		return fmt.Errorf("节点 %s: 无效的卡片圆角: %q", node.ID, p.CardRadius)
	}
	if len(p.Cards) == 0 {
		return fmt.Errorf("%w: 节点 %s: 多选卡片至少需要一张", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Cards) > maxCards {
		return fmt.Errorf("节点 %s: 卡片最多 %d 张", node.ID, maxCards)
	}
	for i, cd := range p.Cards {
		if strings.TrimSpace(cd.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 张卡片缺少标题", node.ID, i+1)
		}
	}
	return nil
}

// colAt 按端取列数：空（0）继承上一端，整体夹到 1–6。
func colAt(primary, fallback int) int {
	n := primary
	if n == 0 {
		n = fallback
	}
	if n < minCols || n > maxCols {
		return defaultCols
	}
	return n
}

func colsOf(p *Props) int {
	return colAt(p.Columns, defaultCols)
}

func colsOfDevice(p *Props, device string) int {
	switch device {
	case "tablet":
		return colAt(p.ColumnsTablet, colsOf(p))
	case "mobile":
		return colAt(p.ColumnsMobile, colAt(p.ColumnsTablet, colsOf(p)))
	}
	return colsOf(p)
}

func layoutOf(p *Props) string {
	switch p.LayoutMode {
	case LayoutCarousel, LayoutPaged, LayoutFixedCols:
		return p.LayoutMode
	}
	return LayoutGrid
}

func pageSizeOf(p *Props) int {
	if p.PageSize < minCols || p.PageSize > maxCards {
		return defaultCols
	}
	return p.PageSize
}

//go:embed multicard.css
var multicardCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"cols":        fmt.Sprint(colsOfDevice(p, "desktop")),
		"colsTablet":  fmt.Sprint(colsOfDevice(p, "tablet")),
		"colsMobile":  fmt.Sprint(colsOfDevice(p, "mobile")),
		"gap":         orDefault(p.Gap, "12px"),
		"card_radius": orDefault(p.CardRadius, "var(--sky-radius-md, 6px)"),
		"accent":      orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"card_bg":     orDefault(p.CardBg, "var(--sky-c-surface, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, multicardCSS, vars); err != nil {
		core.ReportCSSCompileFailure("multicard", err)
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed multicard.html
var multicardTemplate string
