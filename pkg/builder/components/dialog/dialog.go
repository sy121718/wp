// Package dialog 实现通用对话框：标题、正文、遮罩、语义 role、关闭动作与可见开关。
//
// 开合用 details/summary 原生行为（键盘可达）；遮罩点击与 Esc 退出由增强脚本补齐。
package dialog

import (
	_ "embed"
	"fmt"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.dialog"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("dialog", dialogTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initDialogs"},
		Feats:  []string{"data-dialog"},
		Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string           { return Type }
func (c *Component) Translatable() []string { return []string{"title", "content", "trigger", "closeText"} }
func (c *Component) PropsSpec() any         { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"trigger": "打开", "title": "对话框标题", "content": "这里放对话框正文。",
			"role": "dialog", "overlay": true, "visible": false, "closeText": "关闭",
		},
		DisplayName: "对话框", Hint: "标题+正文+遮罩+关闭",
	}
}

type Props struct {
	// Trigger 为空时不渲染触发按钮，对话框由 visible 或外部脚本控制。
	Trigger string `json:"trigger,omitempty" ct:"text,maxlen=20,sec=content,label=触发按钮文字"`

	Title string `json:"title,omitempty" ct:"text,maxlen=60,sec=content,label=标题"`

	Content string `json:"content,omitempty" ct:"text,maxlen=1000,sec=content,label=正文"`

	// Role 决定辅助技术如何声明弹层：dialog 是普通会话，alertdialog 用于需要立即注意的确认。
	Role string `json:"role,omitempty" ct:"select,dialog=对话框,alertdialog=警告对话框,default=dialog,sec=content,label=语义角色"`

	CloseText string `json:"closeText,omitempty" ct:"text,maxlen=10,sec=content,label=关闭按钮文字"`

	Overlay bool `json:"overlay,omitempty" ct:"bool,default=true,sec=style,label=显示遮罩"`

	// Visible 让作者直接控制默认可见；false 时仍可点触发按钮打开。
	Visible bool `json:"visible,omitempty" ct:"bool,sec=style,label=默认可见"`

	Width string `json:"width,omitempty" ct:"text,maxlen=30,sec=style,label=面板宽度(CSS)"`

	OverlayColor string `json:"overlayColor,omitempty" ct:"color,maxlen=200,sec=style,label=遮罩颜色"`

	PanelBg string `json:"panelBg,omitempty" ct:"color,maxlen=200,sec=style,label=面板底色"`

	TitleColor string `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=正文颜色"`

	TriggerColor string `json:"triggerColor,omitempty" ct:"color,maxlen=200,sec=style,label=触发按钮颜色"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 对话框为原子组件，不允许子节点", node.ID)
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
	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("%w: 节点 %s: 对话框需要标题", core.ErrIncompleteNode, node.ID)
	}
	if role := roleOf(p.Role); role != "dialog" && role != "alertdialog" {
		return fmt.Errorf("节点 %s: 语义角色 %q 无效", node.ID, p.Role)
	}
	if w := strings.TrimSpace(p.Width); w != "" && !core.IsSafeCSSValue(w) {
		return fmt.Errorf("节点 %s: 面板宽度 %q 不安全", node.ID, p.Width)
	}
	return nil
}

func roleOf(v string) string {
	if strings.TrimSpace(v) == "" {
		return "dialog"
	}
	return v
}

//go:embed dialog.css
var dialogCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	width := strings.TrimSpace(p.Width)
	if width == "" {
		width = "min(90vw, 480px)"
	}
	vars := map[string]string{
		"overlay":       core.BoolVar(p.Overlay),
		"panel":         orDefault(p.PanelBg, "var(--sky-c-surface, #fff)"),
		"title_color":   orDefault(p.TitleColor, "var(--sky-c-text, #111827)"),
		"text_color":    orDefault(p.TextColor, "var(--sky-c-text-mute, #6b7280)"),
		"trigger_color": orDefault(p.TriggerColor, "var(--sky-c-primary, #2563eb)"),
		"overlay_color": orDefault(p.OverlayColor, "rgba(0,0,0,.45)"),
		"panel_width":   width,
	}
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), dialogCSS, vars); err != nil {
		panic(fmt.Sprintf("dialog 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed dialog.jet
var dialogTemplate string

//go:embed assets/enhance.js
var enhanceJS string
