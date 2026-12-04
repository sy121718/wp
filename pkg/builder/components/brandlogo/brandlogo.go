// Package brandlogo 实现品牌字标：图片或文字标识 + 可选副标题 + 可信链接。
//
// 站点复刻里品牌标识反复用 heading/image 拼凑且链接写死；本组件把图/文两种形态、
// 尺寸与链接做成真实 props。
package brandlogo

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.brandlogo"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("brandlogo", brandlogoTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"text", "subtitle", "imageAlt"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{"mode": "text", "text": "品牌名称", "href": "/"},
		DisplayName:  "品牌标识", Hint: "图片或文字字标 + 链接",
	}
}

type Props struct {
	// Mode 决定渲染图片字标还是文字字标。
	Mode string `json:"mode,omitempty" ct:"select,image=图片字标,text=文字字标,default=text,sec=content,label=标识形态" l10n:"-"`

	ImageSrc string `json:"imageSrc,omitempty" ct:"media,maxlen=500,sec=content,label=字标图片" l10n:"media"`

	ImageAlt string `json:"imageAlt,omitempty" ct:"text,maxlen=100,sec=content,label=图片替代文字" l10n:"text"`

	Text string `json:"text,omitempty" ct:"text,maxlen=60,sec=content,label=文字字标" l10n:"text"`

	Subtitle string `json:"subtitle,omitempty" ct:"text,maxlen=60,sec=content,label=副标题" l10n:"text"`

	Href string `json:"href,omitempty" ct:"text,maxlen=500,sec=content,label=点击链接" l10n:"-"`

	// Width 是图片字标宽度（px）；高度按比例自适应。
	Width int `json:"width,omitempty" ct:"int,min=32,max=600,sec=style,label=字标宽度(px)"`

	TextSize int `json:"textSize,omitempty" ct:"int,min=12,max=72,sec=style,label=文字字号(px)"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色" l10n:"-"`

	SubtitleColor string `json:"subtitleColor,omitempty" ct:"color,maxlen=200,sec=style,label=副标题颜色" l10n:"-"`

	FontWeight string `json:"fontWeight,omitempty" ct:"select,400=常规,500=中等,600=半粗,700=粗体,800=特粗,default=700,sec=style,label=字重" l10n:"-"`

	LetterSpacing string `json:"letterSpacing,omitempty" ct:"text,maxlen=20,sec=style,label=字间距(CSS)" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 品牌标识为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	switch modeOf(p.Mode) {
	case "image":
		src := strings.TrimSpace(p.ImageSrc)
		if src == "" {
			return fmt.Errorf("%w: 节点 %s: 图片字标需要选图", core.ErrIncompleteNode, node.ID)
		}
		if !core.IsSafeURL(src) {
			return fmt.Errorf("节点 %s: 字标图片地址无效", node.ID)
		}
	case "text":
		if strings.TrimSpace(p.Text) == "" {
			return fmt.Errorf("%w: 节点 %s: 文字字标需要文案", core.ErrIncompleteNode, node.ID)
		}
	default:
		return fmt.Errorf("节点 %s: 标识形态 %q 无效", node.ID, p.Mode)
	}
	if u := strings.TrimSpace(p.Href); u != "" && !core.IsSafeURL(u) {
		return fmt.Errorf("节点 %s: 字标链接含危险协议", node.ID)
	}
	if s := strings.TrimSpace(p.LetterSpacing); s != "" && !core.IsSafeCSSValue(s) {
		return fmt.Errorf("节点 %s: 字间距值不安全", node.ID)
	}
	if p.Width != 0 && (p.Width < 32 || p.Width > 600) {
		return fmt.Errorf("节点 %s: 字标宽度 %d 超出 32~600px", node.ID, p.Width)
	}
	if p.TextSize != 0 && (p.TextSize < 12 || p.TextSize > 72) {
		return fmt.Errorf("节点 %s: 文字字号 %d 超出 12~72px", node.ID, p.TextSize)
	}
	return nil
}

func modeOf(v string) string {
	if strings.TrimSpace(v) == "" {
		return "text"
	}
	return v
}

//go:embed brandlogo.css
var brandlogoCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	w := p.Width
	if w < 32 {
		w = 160
	}
	size := p.TextSize
	if size < 12 {
		size = 24
	}
	spacing := strings.TrimSpace(p.LetterSpacing)
	if spacing == "" {
		spacing = "0"
	}
	weight := strings.TrimSpace(p.FontWeight)
	if weight == "" {
		weight = "700"
	}
	vars := map[string]string{
		"image":          core.BoolVar(modeOf(p.Mode) == "image"),
		"text":           core.BoolVar(modeOf(p.Mode) == "text"),
		"width":          strconv.Itoa(w) + "px",
		"font_size":      strconv.Itoa(size) + "px",
		"font_weight":    weight,
		"letter_spacing": spacing,
		"text_color":     orDefault(p.TextColor, "var(--sky-c-text, #111827)"),
		"sub_color":      orDefault(p.SubtitleColor, "var(--sky-c-text-mute, #6b7280)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), brandlogoCSS, vars); err != nil {
		panic(fmt.Sprintf("brandlogo 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed brandlogo.jet
var brandlogoTemplate string
