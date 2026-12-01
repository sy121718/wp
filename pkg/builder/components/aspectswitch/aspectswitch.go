// Package aspectswitch 实现等面积画幅切换：在 4:3 / 1:1 / 3:4 间切换时
// 图片框保持面积不变、只改变形状。
//
// 语料来源 Motion Prompt #1-245（Equal-area aspect switch）：画框面积不变，
// 只改形状，画面内容不缩放变形（object-fit: cover）。
package aspectswitch

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.aspectswitch"

// defaultArea 是画框面积的缺省值（≈400×300 的 4:3 画框）。
const defaultArea = 120000

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("aspectswitch", aspectswitchTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initAspectSwitches"},
		Feats:  []string{"data-aspect-switch"},
		Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label", "alt"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"src": "/static/img/aspect-sample.svg", "alt": "示例图片",
			"area": defaultArea, "ratio": "4:3", "label": "画幅",
		},
		// 图片是作者内容：服务端不替作者补图，缺图按未完成阻断发布。
		ContentKeys: []string{"src"},
		DisplayName: "等面积画幅", Hint: "切换画幅不变形",
	}
}

type Props struct {
	Src string `json:"src,omitempty" ct:"media,sec=content,label=图片"`

	Alt string `json:"alt,omitempty" ct:"text,maxlen=120,sec=content,label=图片描述"`

	// Area 是画框面积（像素²）；宽高按比例从它推算，切换比例时面积不变。
	Area int `json:"area,omitempty" ct:"int,min=40000,max=2000000,sec=content,label=画框大小（面积）,help=面积保持不变，只改形状；数值越大画框越大。"`

	// Ratio 是默认比例；切换按钮在三种比例间循环。
	Ratio string `json:"ratio,omitempty" ct:"select,4:3=4:3,1:1=1:1,3:4=3:4,default=4:3,sec=content,label=默认画幅"`

	Label string `json:"label,omitempty" ct:"text,maxlen=20,sec=content,label=按钮组标题"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色"`

	TrackColor string `json:"trackColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮底座色"`

	BtnTextColor string `json:"btnTextColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮文字色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 等面积画幅为原子组件，不允许子节点", node.ID)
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
	src := strings.TrimSpace(p.Src)
	if src == "" {
		return fmt.Errorf("%w: 节点 %s: 等面积画幅需要图片", core.ErrIncompleteNode, node.ID)
	}
	if !core.IsSafeURL(src) {
		return fmt.Errorf("节点 %s: 图片地址含危险协议", node.ID)
	}
	return nil
}

// ratios 是三种画幅的比例值（宽/高）。
var ratios = map[string]float64{"4:3": 4.0 / 3.0, "1:1": 1, "3:4": 3.0 / 4.0}

// sizes 按面积与比例算出宽高（px），保证三种画幅面积相同。
func sizes(area int, ratio string) (w, h int) {
	if area <= 0 {
		area = defaultArea
	}
	r, ok := ratios[ratio]
	if !ok {
		r = 4.0 / 3.0
	}
	// w * h = area, w / h = r → w = sqrt(area*r)
	wf := 1.0
	for i := 0; i < 40; i++ {
		wf = (wf + float64(area)*r/wf) / 2
	}
	return int(wf), int(float64(area) / wf)
}

func areaOf(p *Props) int {
	if p.Area <= 0 {
		return defaultArea
	}
	if p.Area < 40000 {
		return 40000
	}
	if p.Area > 2000000 {
		return 2000000
	}
	return p.Area
}

//go:embed aspectswitch.css
var aspectswitchCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"accent":   orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"track":    orDefault(p.TrackColor, "var(--sky-c-surface-alt, rgba(0,0,0,0.05))"),
		"btn_text": orDefault(p.BtnTextColor, "var(--sky-c-text-mute, #6b7280)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, aspectswitchCSS, vars); err != nil {
		panic(fmt.Sprintf("aspectswitch 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed aspectswitch.jet
var aspectswitchTemplate string

//go:embed assets/enhance.js
var enhanceJS string
