// Package bottomsheet 实现底部弹出自由容器面板：支持拖入任意子组件或默认正文文本，
// 并支持隐藏自带触发按钮后由页面其他按钮通过 ModalID 打开。
package bottomsheet

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.bottomsheet"

var modalIDRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"title": "sky-bs-title"})
	core.RegisterTemplate("bottomsheet", bottomsheetTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initBottomSheets"},
		Feats:  []string{"data-bottom-sheet"},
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
			"trigger": "打开底部面板", "title": "面板标题",
			"content": "这里放面板内容：可直接拖入表单、筛选条件或按钮组。",
			"overlay": true,
		},
		DisplayName: "底部弹出", Hint: "自由容器底部上滑面板",
		ContentKeys: []string{"trigger", "title", "content"},
	}
}

type Props struct {
	Trigger string `json:"trigger,omitempty" ct:"text,maxlen=60,sec=content,label=触发按钮文字" l10n:"text"`

	HideTrigger bool `json:"hideTrigger,omitempty" ct:"bool,sec=content,label=隐藏自带触发按钮"`

	ModalID string `json:"modalId,omitempty" ct:"text,maxlen=64,sec=content,label=弹窗ID(供其他按钮打开)" l10n:"-"`

	Title string `json:"title,omitempty" ct:"text,maxlen=60,sec=content,label=面板标题" l10n:"text"`

	Content string `json:"content,omitempty" ct:"text,maxlen=1000,sec=content,label=默认正文(无子组件时显示)" l10n:"text"`

	CloseText string `json:"closeText,omitempty" ct:"text,maxlen=20,sec=content,label=关闭按钮文字" l10n:"text"`

	Overlay bool `json:"overlay,omitempty" ct:"bool,sec=style,label=显示遮罩"`

	SheetBg string `json:"sheetBg,omitempty" ct:"color,maxlen=200,sec=style,label=面板底色" l10n:"-"`

	TitleColor string `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=正文颜色" l10n:"-"`

	TriggerColor string `json:"triggerColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮颜色" l10n:"-"`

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
		if ids != nil {
			if ids[mid] {
				return fmt.Errorf("节点 %s: 弹窗ID %q 与页面已有 ID 冲突", node.ID, mid)
			}
			ids[mid] = true
		}
	}
	if !p.HideTrigger && strings.TrimSpace(p.Trigger) == "" {
		return fmt.Errorf("%w: 节点 %s: 底部弹出需要触发按钮文字", core.ErrIncompleteNode, node.ID)
	}
	if p.HideTrigger && strings.TrimSpace(p.ModalID) == "" && len(node.Children) == 0 && strings.TrimSpace(p.Content) == "" && strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("%w: 节点 %s: 隐藏触发按钮时需填写弹窗ID或面板内容", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed bottomsheet.css
var bottomsheetPanelCSS string

var bottomsheetCSS = core.DialogBaseCSS(".sky-bs") + bottomsheetPanelCSS

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"overlay":       core.BoolVar(p.Overlay),
		"overlay_color": "rgba(0,0,0,.45)",
		"sheet":         orDefault(p.SheetBg, "var(--sky-c-surface, #fff)"),
		"title_color":   orDefault(p.TitleColor, "var(--sky-c-text, #111827)"),
		"text_color":    orDefault(p.TextColor, "var(--sky-c-text-mute, #6b7280)"),
		"trigger_color": orDefault(p.TriggerColor, "var(--sky-c-primary, #2563eb)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, bottomsheetCSS, vars); err != nil {
		core.ReportCSSCompileFailure("bottomsheet", err)
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed bottomsheet.html
var bottomsheetTemplate string

//go:embed assets/enhance.js
var enhanceJS string
