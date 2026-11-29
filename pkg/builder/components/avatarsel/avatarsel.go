// Package avatarsel 实现头像叠入选择：选中的人头像依次叠进胶囊。
//
// 语料来源 Motion Prompt #1-244（Avatar stack select）：头像落进胶囊依次重叠排开，
// 胶囊随之变宽。原生 checkbox 做多选语义与表单。
package avatarsel

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.avatarsel"

const maxPeople = 16

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("avatarsel", avatarselTemplate)
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"label"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"label": "选择成员",
			"people": []any{
				map[string]any{"label": "张三", "avatar": ""},
				map[string]any{"label": "李四", "avatar": ""},
				map[string]any{"label": "王五", "avatar": ""},
			},
		},
		DisplayName: "头像选择", Hint: "选人叠进胶囊",
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "people", Field: "label", Noun: "成员", Label: "姓名", AddText: "+ 添加成员",
		Extra: []core.RepeaterExtra{
			{Key: "avatar", Label: "头像", Kind: "media"},
			{Key: "value", Label: "提交值", Kind: "text"},
		},
		Plain: true,
	}
}

type Person struct {
	Label  string `json:"label,omitempty"`
	Avatar string `json:"avatar,omitempty" ct:"media,sec=content,label=头像"`
	Value  string `json:"value,omitempty" ct:"text,maxlen=40,sec=content,label=提交值"`
}

type Props struct {
	People []Person `json:"people,omitempty"`

	Label string `json:"label,omitempty" ct:"text,maxlen=30,sec=content,label=标题"`

	Name string `json:"name,omitempty" ct:"text,maxlen=40,sec=content,label=表单字段名"`

	Size int `json:"size,omitempty" ct:"int,min=24,max=56,sec=style,label=头像尺寸(px)"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=选中颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 头像选择为原子组件，不允许子节点", node.ID)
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
	if len(p.People) == 0 {
		return fmt.Errorf("%w: 节点 %s: 头像选择至少需要一位成员", core.ErrIncompleteNode, node.ID)
	}
	if len(p.People) > maxPeople {
		return fmt.Errorf("节点 %s: 成员最多 %d 位", node.ID, maxPeople)
	}
	for i, pp := range p.People {
		if strings.TrimSpace(pp.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 位成员缺少姓名", node.ID, i+1)
		}
		if u := strings.TrimSpace(pp.Avatar); u != "" && !core.IsSafeURL(u) {
			return fmt.Errorf("节点 %s: 第 %d 位成员头像含危险协议", node.ID, i+1)
		}
	}
	return nil
}

func sizeOf(p *Props) int {
	if p.Size <= 0 {
		return 32
	}
	if p.Size < 24 {
		return 24
	}
	if p.Size > 56 {
		return 56
	}
	return p.Size
}

//go:embed avatarsel.css
var avatarselCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"size":   fmt.Sprintf("%dpx", sizeOf(p)),
		"accent": orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, avatarselCSS, vars); err != nil {
		panic(fmt.Sprintf("avatarsel 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed avatarsel.jet
var avatarselTemplate string
