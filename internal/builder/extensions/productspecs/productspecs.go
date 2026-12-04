package productspecs

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productSpecs"

const (
	ModeStatic  = "static"
	ModeCurrent = "current"

	LayoutTable   = "table"
	LayoutCards   = "cards"
	LayoutCompact = "compact"
)

type SpecRow struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Group string `json:"group,omitempty" l10n:"-"`
	Name  string `json:"name,omitempty" l10n:"-"`
	Value string `json:"value,omitempty" l10n:"-"`
}

type Props struct {
	DataMode   string    `json:"dataMode,omitempty" ct:"select,static=示例/静态,current=当前商品/档案页,default=static,sec=content,label=数据来源" l10n:"-"`
	Layout     string    `json:"layout,omitempty" ct:"select,table=双栏参数表,cards=分组卡片,compact=紧凑键值列,default=table,sec=content,label=展示样式" l10n:"-"`
	EmptyText  string    `json:"emptyText,omitempty" ct:"text,maxlen=50,sec=content,label=空态文案" l10n:"text"`
	SpecsField string    `json:"specsField,omitempty" ct:"string,maxlen=60,hidden,sec=content,label=规格参数字段" l10n:"-"`
	Specs      []SpecRow `json:"specs,omitempty"`

	StripeBg    string             `json:"stripeBg,omitempty" ct:"color,maxlen=200,sec=style,label=斑马纹底色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	LabelWidth  string             `json:"labelWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=参数名列宽" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=容器圆角" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "specs",
		Field:    "name",
		Noun:     "参数",
		Label:    "参数名",
		AddText:  "+ 添加规格参数",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "value", Label: "参数值", Kind: "text"},
			{Key: "group", Label: "所属分组", Kind: "text"},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "商品规格参数表",
		Hint:            "按分组或双栏表格展示规格参数与材质尺寸（支持绑定当前商品规格数据）",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":  ModeStatic,
			"layout":    LayoutTable,
			"emptyText": "暂无规格参数",
			"specs": []any{
				map[string]any{"group": "基本参数", "name": "驱动单元", "value": "40mm 定制动圈"},
				map[string]any{"group": "基本参数", "name": "频响范围", "value": "10Hz - 40kHz"},
				map[string]any{"group": "续航与连接", "name": "蓝牙协议", "value": "Bluetooth 5.3 / LDAC"},
				map[string]any{"group": "续航与连接", "name": "续航时间", "value": "约 48 小时（开启降噪）"},
			},
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCurrent:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch effectiveLayout(p) {
	case LayoutTable, LayoutCards, LayoutCompact:
	default:
		return fmt.Errorf("无效的展示样式 %q", p.Layout)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveLayout(p *Props) string {
	if p == nil || strings.TrimSpace(p.Layout) == "" {
		return LayoutTable
	}
	return strings.TrimSpace(p.Layout)
}

func effectiveSpecsField(p *Props) string {
	if p == nil || strings.TrimSpace(p.SpecsField) == "" {
		return "product.specs"
	}
	return strings.TrimSpace(p.SpecsField)
}

//go:embed productspecs.css
var specsCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	stripeBg := "var(--sky-c-surface-muted, #f3f4f6)"
	borderColor := "var(--sky-c-border, #e5e7eb)"
	labelWidth := "160px"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.StripeBg); v != "" {
			stripeBg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			borderColor = v
		}
		if v := strings.TrimSpace(p.LabelWidth); v != "" {
			labelWidth = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"stripeBg":    stripeBg,
		"borderColor": borderColor,
		"labelWidth":  labelWidth,
		"radius":      radius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, specsCSS, vars); err != nil {
		panic(fmt.Sprintf("productspecs 组件样式解析失败: %v", err))
	}
}

//go:embed product_specs.jet
var specsTemplate string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("product_specs", specsTemplate)
}
