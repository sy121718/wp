// Package dialog 实现通用自由容器对话框：支持拖入任意子组件（表单、视频、按钮组等）或纯文本回退，
// 并支持自带触发按钮或隐藏触发按钮后通过 ModalID 由页面任意按钮（action=modal）唤起。
package dialog

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.dialog"

var fixedPanelWidthRe = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)px$`)

var modalIDRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"title": "sky-dlg-title"})
	core.RegisterTemplate("dialog", dialogTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initDialogs"},
		Feats:  []string{"data-dialog"},
		Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"trigger": "打开对话框", "title": "对话框标题", "content": "这里放对话框正文，也可直接向内部拖入表单、图片或按钮组。",
			"role": "dialog", "overlay": true, "visible": false, "closeText": "关闭",
		},
		DisplayName: "对话框", Hint: "自由容器弹窗+外部唤起",
		ContentKeys: []string{"trigger", "title", "content", "closeText"},
	}
}

type Props struct {
	Trigger string `json:"trigger,omitempty" ct:"text,maxlen=60,sec=content,label=触发按钮文字" l10n:"text,maxRunes=60"`

	HideTrigger bool `json:"hideTrigger,omitempty" ct:"bool,sec=content,label=隐藏自带触发按钮"`

	// ModalID 供页面其他按钮（core.button 的 action=modal）通过目标 ID 直接打开本对话框。
	ModalID string `json:"modalId,omitempty" ct:"text,maxlen=64,sec=content,label=弹窗ID(供其他按钮打开)" l10n:"-"`

	Title string `json:"title,omitempty" ct:"text,maxlen=60,sec=content,label=标题" l10n:"text"`

	Content string `json:"content,omitempty" ct:"text,maxlen=1000,sec=content,label=默认正文(无子组件时显示)" l10n:"text,maxRunes=1000"`

	// Role 决定辅助技术如何声明弹层：dialog 是普通会话，alertdialog 用于需要立即注意的确认。
	Role string `json:"role,omitempty" ct:"select,dialog=对话框,alertdialog=警告对话框,default=dialog,sec=content,label=语义角色" l10n:"-"`

	CloseText string `json:"closeText,omitempty" ct:"text,maxlen=20,sec=content,label=关闭按钮文字" l10n:"text"`

	Overlay bool `json:"overlay,omitempty" ct:"bool,default=true,sec=style,label=显示遮罩"`

	// Visible 让作者直接控制默认可见；false 时仍可点触发按钮或外部按钮打开。
	Visible bool `json:"visible,omitempty" ct:"bool,sec=style,label=默认可见"`

	Width string `json:"width,omitempty" ct:"text,maxlen=30,sec=style,label=面板宽度(CSS)" l10n:"-"`

	OverlayColor string `json:"overlayColor,omitempty" ct:"color,maxlen=200,sec=style,label=遮罩颜色" l10n:"-"`

	PanelBg string `json:"panelBg,omitempty" ct:"color,maxlen=200,sec=style,label=面板底色" l10n:"-"`

	TitleColor string `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=正文颜色" l10n:"-"`

	TriggerColor string `json:"triggerColor,omitempty" ct:"color,maxlen=200,sec=style,label=触发按钮颜色" l10n:"-"`

	TriggerMode      string `json:"triggerMode,omitempty" ct:"select,=仅手动触发,delay=延迟自动弹出,scroll=滚动百分比触发,exit=桌面端移出顶部触发,default=,sec=content,label=自动触发方式" l10n:"-"`
	TriggerDelaySec  int    `json:"triggerDelaySec,omitempty" ct:"slider,min=0,max=300,step=1,sec=content,label=延迟秒数,showif=triggerMode:delay"`
	TriggerScrollPct int    `json:"triggerScrollPct,omitempty" ct:"slider,min=0,max=100,step=5,sec=content,label=滚动触发百分比(%),showif=triggerMode:scroll"`
	FrequencyMode    string `json:"frequencyMode,omitempty" ct:"select,=每次都弹,session=每次会话一次,once=永久仅一次,days=按天数间隔,default=,sec=content,label=频控策略" l10n:"-"`
	FrequencyDays    int    `json:"frequencyDays,omitempty" ct:"int,min=0,max=365,sec=content,label=间隔天数,showif=frequencyMode:days"`
	PopupKey         string `json:"popupKey,omitempty" ct:"text,maxlen=64,sec=content,label=弹窗频控标识(留空自动取ID)" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return core.ValidateChildren(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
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
	if mid := strings.TrimSpace(p.ModalID); mid != "" {
		if !modalIDRe.MatchString(mid) {
			return fmt.Errorf("节点 %s: 弹窗ID %q 格式非法（需以字母开头，仅含字母数字下划线或连字符）", node.ID, p.ModalID)
		}
		if ids != nil && mid != node.ID {
			if ids[mid] {
				return fmt.Errorf("节点 %s: 弹窗ID %q 与页面已有 ID 冲突", node.ID, mid)
			}
			ids[mid] = true
		}
	}
	if role := roleOf(p.Role); role != "dialog" && role != "alertdialog" {
		return fmt.Errorf("节点 %s: 语义角色 %q 无效", node.ID, p.Role)
	}
	if w := strings.TrimSpace(p.Width); w != "" && !core.IsSafeCSSValue(w) {
		return fmt.Errorf("节点 %s: 面板宽度 %q 不安全", node.ID, p.Width)
	}
	switch strings.TrimSpace(p.TriggerMode) {
	case "", "manual", "delay", "scroll", "exit":
	default:
		return fmt.Errorf("节点 %s: 自动触发方式 %q 无效", node.ID, p.TriggerMode)
	}
	if p.TriggerDelaySec < 0 || p.TriggerDelaySec > 300 {
		return fmt.Errorf("节点 %s: 延迟秒数 %d 超出 0~300", node.ID, p.TriggerDelaySec)
	}
	if p.TriggerScrollPct < 0 || p.TriggerScrollPct > 100 {
		return fmt.Errorf("节点 %s: 滚动触发百分比 %d 超出 0~100", node.ID, p.TriggerScrollPct)
	}
	switch strings.TrimSpace(p.FrequencyMode) {
	case "", "always", "session", "once", "days":
	default:
		return fmt.Errorf("节点 %s: 频控策略 %q 无效", node.ID, p.FrequencyMode)
	}
	if p.FrequencyDays < 0 || p.FrequencyDays > 365 {
		return fmt.Errorf("节点 %s: 频控天数 %d 超出 0~365", node.ID, p.FrequencyDays)
	}
	if strings.TrimSpace(p.Title) == "" && len(node.Children) == 0 {
		return fmt.Errorf("%w: 节点 %s: 对话框需要标题或内部子组件", core.ErrIncompleteNode, node.ID)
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
var dialogPanelCSS string

var dialogCSS = core.DialogBaseCSS(".sky-dlg") + dialogPanelCSS

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	width := strings.TrimSpace(p.Width)
	if width == "" {
		width = "min(90vw, 480px)"
	}
	vars := map[string]string{
		"overlay":        core.BoolVar(p.Overlay),
		"panel":          orDefault(p.PanelBg, "var(--sky-c-surface, #fff)"),
		"title_color":    orDefault(p.TitleColor, "var(--sky-c-text, #111827)"),
		"text_color":     orDefault(p.TextColor, "var(--sky-c-text-mute, #6b7280)"),
		"trigger_color":  orDefault(p.TriggerColor, "var(--sky-c-primary, #2563eb)"),
		"overlay_color":  orDefault(p.OverlayColor, "rgba(0,0,0,.45)"),
		"panel_width":    width,
		"fixed_width":    core.BoolVar(fixedPanelWidthRe.MatchString(width)),
		"flexible_width": core.BoolVar(!fixedPanelWidthRe.MatchString(width)),
	}
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), dialogCSS, vars); err != nil {
		core.ReportCSSCompileFailure("dialog", err)
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed dialog.html
var dialogTemplate string

//go:embed assets/enhance.js
var enhanceJS string
