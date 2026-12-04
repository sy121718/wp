// Package cookiebanner 实现 Cookie 同意浮层：文案、接受/拒绝按钮、停靠位置与本地持久化。
//
// 访客的选择由增强脚本写入 localStorage，再次访问不再弹出；发布产物仍是静态 HTML。
package cookiebanner

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.cookiebanner"

// storageKeyRe 限制持久化键名：它会作为 localStorage 的键与 data 属性写出。
var storageKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,59}$`)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("cookiebanner", cookiebannerTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initCookieBanners"},
		Feats:  []string{"data-cookie-banner"},
		Source: enhanceJS,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }
func (c *Component) Translatable() []string {
	return []string{"text", "acceptText", "rejectText", "policyText"}
}
func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type: Type, Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text":       "我们使用 Cookie 改善您的浏览体验。",
			"acceptText": "接受",
			"rejectText": "拒绝",
			"position":   "bottom",
			"persist":    true,
			"storageKey": "sky-cookie-consent",
		},
		DisplayName: "Cookie 提示", Hint: "同意浮层与本地持久化",
	}
}

type Props struct {
	Text string `json:"text,omitempty" ct:"text,maxlen=500,sec=content,label=提示文案" l10n:"text"`

	AcceptText string `json:"acceptText,omitempty" ct:"text,maxlen=20,sec=content,label=接受按钮文字" l10n:"text"`

	// RejectText 为空时不渲染拒绝按钮。
	RejectText string `json:"rejectText,omitempty" ct:"text,maxlen=20,sec=content,label=拒绝按钮文字" l10n:"text"`

	PolicyURL string `json:"policyUrl,omitempty" ct:"url,sec=content,label=隐私政策链接地址" l10n:"-"`

	PolicyText string `json:"policyText,omitempty" ct:"text,maxlen=40,sec=content,label=隐私政策链接文字,showif=policyUrl:*" l10n:"text"`

	Position string `json:"position,omitempty" ct:"select,bottom=底部通栏,bottomLeft=左下角,bottomRight=右下角,top=顶部通栏,default=bottom,sec=style,label=停靠位置" l10n:"-"`

	Persist bool `json:"persist,omitempty" ct:"bool,default=true,sec=content,label=记住选择"`

	StorageKey string `json:"storageKey,omitempty" ct:"text,maxlen=60,sec=content,label=持久化键名" l10n:"text"`

	BgColor string `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=style,label=浮层底色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文案颜色" l10n:"-"`

	AcceptBg string `json:"acceptBg,omitempty" ct:"color,maxlen=200,sec=style,label=接受按钮底色" l10n:"-"`

	AcceptTextColor string `json:"acceptTextColor,omitempty" ct:"color,maxlen=200,sec=style,label=接受按钮文字色" l10n:"-"`

	RejectBg string `json:"rejectBg,omitempty" ct:"color,maxlen=200,sec=style,label=拒绝按钮底色" l10n:"-"`

	RejectTextColor string `json:"rejectTextColor,omitempty" ct:"color,maxlen=200,sec=style,label=拒绝按钮文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: Cookie 提示为原子组件，不允许子节点", node.ID)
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
	if u := strings.TrimSpace(p.PolicyURL); u != "" && !core.IsSafeURL(u) {
		return fmt.Errorf("节点 %s: 隐私政策链接含危险协议: %q", node.ID, p.PolicyURL)
	}
	if strings.TrimSpace(p.Text) == "" {
		return fmt.Errorf("%w: 节点 %s: Cookie 提示需要文案", core.ErrIncompleteNode, node.ID)
	}
	if !validPosition(positionOf(p.Position)) {
		return fmt.Errorf("节点 %s: 停靠位置 %q 无效", node.ID, p.Position)
	}
	key := storageKey(p.StorageKey)
	if !storageKeyRe.MatchString(key) {
		return fmt.Errorf("节点 %s: 持久化键名 %q 无效（字母开头，限字母数字、下划线与连字符）", node.ID, p.StorageKey)
	}
	return nil
}

func validPosition(v string) bool {
	switch v {
	case "bottom", "bottomLeft", "bottomRight", "top":
		return true
	}
	return false
}

func positionOf(v string) string {
	if strings.TrimSpace(v) == "" {
		return "bottom"
	}
	return v
}

func storageKey(v string) string {
	if strings.TrimSpace(v) == "" {
		return "sky-cookie-consent"
	}
	return strings.TrimSpace(v)
}

//go:embed cookiebanner.css
var cookiebannerCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	pos := positionOf(p.Position)
	vars := map[string]string{
		"bottom":      core.BoolVar(pos == "bottom"),
		"bottomleft":  core.BoolVar(pos == "bottomLeft"),
		"bottomright": core.BoolVar(pos == "bottomRight"),
		"top":         core.BoolVar(pos == "top"),
		"bg":          orDefault(p.BgColor, "var(--sky-c-surface, #fff)"),
		"text_color":  orDefault(p.TextColor, "var(--sky-c-text, #111827)"),
		"accept_bg":   orDefault(p.AcceptBg, "var(--sky-c-primary, #2563eb)"),
		"accept_text": orDefault(p.AcceptTextColor, "var(--sky-c-on-primary, #fff)"),
		"reject_bg":   orDefault(p.RejectBg, "var(--sky-c-surface-alt, #f3f4f6)"),
		"reject_text": orDefault(p.RejectTextColor, "var(--sky-c-text, #111827)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), cookiebannerCSS, vars); err != nil {
		panic(fmt.Sprintf("cookiebanner 组件样式解析失败: %v", err))
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed cookiebanner.jet
var cookiebannerTemplate string

//go:embed assets/enhance.js
var enhanceJS string
