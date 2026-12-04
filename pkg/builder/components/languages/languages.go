package languages

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.languages"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("languages", languagesTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"orientation": "horizontal",
			"gap":         "16px",
		},
		DisplayName: "语言切换",
		Hint:        "多语言站点切换链接",
	}
}

type Props struct {
	Orientation string `json:"orientation,omitempty" ct:"select,horizontal=水平,vertical=垂直,sec=style,label=排列方向" l10n:"-"`

	Gap string `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=style,label=项间距" l10n:"-"`

	ShowCode bool `json:"showCode,omitempty" ct:"bool,sec=content,label=显示语言代码"`

	Preset string `json:"preset,omitempty" ct:"select,=极简文字,dropdown=地球下拉菜单,slash=斜杠分隔,pill=胶囊标签,underline=下划线,segmented=分段按钮,outline=描边标签,sec=style,label=预设" l10n:"-"`

	Color        string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=文字色" l10n:"-"`
	HoverColor   string `json:"hoverColor,omitempty" ct:"color,maxlen=200,sec=style,label=悬停文字色" l10n:"-"`
	CurrentColor string `json:"currentColor,omitempty" ct:"color,maxlen=200,sec=style,label=当前语言色" l10n:"-"`
	AccentColor  string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=预设主色" l10n:"-"`
	FontSize     string `json:"fontSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=字号" l10n:"-"`
	FontWeight   string `json:"fontWeight,omitempty" ct:"select,400=常规,500=中等,600=半粗,700=粗体,sec=style,label=字重" l10n:"-"`
	ItemPadding  string `json:"itemPadding,omitempty" ct:"dimension,maxlen=20,sec=style,label=项内距" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 语言切换器为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if err = core.ValidateAdvanced(core.AdvancedOf(&p), node.ID, ids); err != nil {
		return err
	}
	return core.ValidateSpec(&p, node.ID)
}

//go:embed languages.css
var languagesCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"vertical":         core.BoolVar(p.Orientation == "vertical"),
		"gap":              p.Gap,
		"color":            p.Color,
		"hover_color":      p.HoverColor,
		"current_color":    p.CurrentColor,
		"accent_color":     p.AccentColor,
		"font_size":        p.FontSize,
		"font_weight":      p.FontWeight,
		"item_padding":     p.ItemPadding,
		"preset_dropdown":  core.BoolVar(p.Preset == "dropdown"),
		"preset_slash":     core.BoolVar(p.Preset == "slash"),
		"preset_pill":      core.BoolVar(p.Preset == "pill"),
		"preset_underline": core.BoolVar(p.Preset == "underline"),
		"preset_segmented": core.BoolVar(p.Preset == "segmented"),
		"preset_outline":   core.BoolVar(p.Preset == "outline"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, languagesCSS, vars); err != nil {

		panic(fmt.Sprintf("languages 组件样式解析失败: %v", err))
	}
}

//go:embed languages.jet
var languagesTemplate string
