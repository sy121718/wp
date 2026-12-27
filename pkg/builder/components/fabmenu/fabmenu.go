// Package fabmenu 实现浮动按钮展开菜单：浮动 + 按钮展开一列小操作。
//
// 语料来源 Motion Prompt #1-017（Floating action button menu）：主 FAB 展开
// 出子操作按钮，逐个错峰弹出。
package fabmenu

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.fabmenu"

const maxActions = 6

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("fabmenu", fabmenuTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initFabMenus"},
		Feats:  []string{"data-fab-menu"},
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
			// 访客页的浮动菜单是给浏览者用的：咨询、关注、回顶部。
			// 每条操作都有真实行为（打开链接 / 弹二维码 / 回到顶部），不是一串死文字。
			"mainLabel": "快捷入口",
			"actions": []any{
				map[string]any{"label": "在线咨询", "icon": "message-circle", "kind": "link", "url": "/contact"},
				map[string]any{"label": "关注我们", "icon": "qr-code", "kind": "qr", "image": "/static/img/qr-sample.svg"},
				map[string]any{"label": "回到顶部", "icon": "arrow-up", "kind": "top"},
			},
		},
		DisplayName: "浮动菜单", Hint: "FAB 展开子操作",
		ContentKeys: []string{"mainLabel", "actions"},
	}
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "actions", Field: "label", Noun: "操作", Label: "名称", AddText: "+ 添加操作",
		Extra: []core.RepeaterExtra{
			{Key: "kind", Label: "点击行为", Kind: "select", Options: []core.RepeaterOption{
				{Value: "link", Label: "打开链接"},
				{Value: "call", Label: "拨打电话"},
				{Value: "email", Label: "发邮件"},
				{Value: "qr", Label: "显示二维码"},
				{Value: "top", Label: "回到顶部"},
			}},
			{Key: "url", Label: "链接，如 /contact", Kind: "text", ShowWhen: &core.RepeaterShowWhen{Key: "kind", Values: []string{"link"}}},
			{Key: "phone", Label: "电话，如 400-000-0000", Kind: "text", ShowWhen: &core.RepeaterShowWhen{Key: "kind", Values: []string{"call"}}},
			{Key: "email", Label: "邮箱，如 hi@example.com", Kind: "text", ShowWhen: &core.RepeaterShowWhen{Key: "kind", Values: []string{"email"}}},
			{Key: "image", Label: "二维码图片", Kind: "media", ShowWhen: &core.RepeaterShowWhen{Key: "kind", Values: []string{"qr"}}},
			{Key: "icon", Label: "图标", Kind: "icon"},
		},
		Plain: true,
	}
}

// Action 是一条浮动操作。Kind 决定点击后真的发生什么：
//
//	link  打开链接（URL；站内相对路径或 http(s) 外链）
//	call  拨打电话（Phone → tel:）
//	email 发邮件（Email → mailto:）
//	qr    显示二维码（Image，常用于客服/公众号）
//	top   回到顶部
//
// 空 Kind 按 link 处理，旧文档只有 url 时行为不变。
type Action struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" l10n:"plain"`

	Kind string `json:"kind,omitempty" l10n:"-"`

	URL string `json:"url,omitempty" l10n:"-"`

	Phone string `json:"phone,omitempty" l10n:"-"`

	Email string `json:"email,omitempty" l10n:"-"`

	Image string `json:"image,omitempty" l10n:"-"`

	Icon string `json:"icon,omitempty" ct:"icon,sec=content,label=图标" l10n:"-"`
}

type Props struct {
	Actions []Action `json:"actions,omitempty"`

	MainLabel string `json:"mainLabel,omitempty" ct:"text,maxlen=20,sec=content,label=主按钮文字" l10n:"text"`

	Position string `json:"position,omitempty" ct:"select,br=右下,bl=左下,tr=右上,tl=左上,default=br,sec=style,label=停靠位置" l10n:"-"`

	Layout string `json:"layout,omitempty" ct:"select,stack=竖排胶囊,radial=径向扇形,default=stack,sec=style,label=展开形态" l10n:"-"`

	ScrollRing bool `json:"scrollRing,omitempty" ct:"bool,sec=style,label=主按钮滚动进度环"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主按钮颜色" l10n:"-"`

	ActionBg string `json:"actionBg,omitempty" ct:"color,maxlen=200,sec=style,label=操作按钮底色" l10n:"-"`

	ActionText string `json:"actionText,omitempty" ct:"color,maxlen=200,sec=style,label=操作文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 浮动菜单为原子组件，不允许子节点", node.ID)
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
	if len(p.Actions) == 0 {
		return fmt.Errorf("%w: 节点 %s: 浮动菜单至少需要一个操作", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Actions) > maxActions {
		return fmt.Errorf("节点 %s: 操作最多 %d 个", node.ID, maxActions)
	}
	switch strings.TrimSpace(p.Layout) {
	case "", "stack", "radial":
	default:
		return fmt.Errorf("节点 %s: 无效的展开形态 %q", node.ID, p.Layout)
	}
	for i, a := range p.Actions {
		if strings.TrimSpace(a.Label) == "" {
			return fmt.Errorf("节点 %s: 第 %d 个操作缺少名称", node.ID, i+1)
		}
		kind := actionKind(a.Kind)
		if !validActionKind(kind) {
			return fmt.Errorf("节点 %s: 第 %d 个操作的点击行为 %q 无效", node.ID, i+1, a.Kind)
		}
		switch kind {
		case "link":
			u := strings.TrimSpace(a.URL)
			if u != "" && !core.IsSafeURL(u) {
				return fmt.Errorf("节点 %s: 第 %d 个操作链接含危险协议", node.ID, i+1)
			}
			if u == "" {
				return fmt.Errorf("%w: 节点 %s: 第 %d 个操作是打开链接，但没填链接", core.ErrIncompleteNode, node.ID, i+1)
			}
		case "call":
			phone := strings.TrimSpace(a.Phone)
			if phone != "" && !phoneRe.MatchString(phone) {
				return fmt.Errorf("节点 %s: 第 %d 个操作电话格式无效: %q", node.ID, i+1, a.Phone)
			}
			if phone == "" {
				return fmt.Errorf("%w: 节点 %s: 第 %d 个操作是拨打电话，但没填电话", core.ErrIncompleteNode, node.ID, i+1)
			}
		case "email":
			mail := strings.TrimSpace(a.Email)
			if mail != "" && !mailRe.MatchString(mail) {
				return fmt.Errorf("节点 %s: 第 %d 个操作邮箱格式无效: %q", node.ID, i+1, a.Email)
			}
			if mail == "" {
				return fmt.Errorf("%w: 节点 %s: 第 %d 个操作是发邮件，但没填邮箱", core.ErrIncompleteNode, node.ID, i+1)
			}
		case "qr":
			img := strings.TrimSpace(a.Image)
			if img != "" && !core.IsSafeURL(img) {
				return fmt.Errorf("节点 %s: 第 %d 个操作二维码图片地址无效", node.ID, i+1)
			}
			if img == "" {
				return fmt.Errorf("%w: 节点 %s: 第 %d 个操作是显示二维码，但没选图片", core.ErrIncompleteNode, node.ID, i+1)
			}
		case "top":
			// 无目标。
		}
	}
	return nil
}

var (
	// phoneRe 只接受拨号常用字符；真正的 href 会再收紧到数字与 +。
	phoneRe = regexp.MustCompile(`^[0-9+()\-\s]{3,30}$`)
	mailRe  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// actionKind 归一化点击行为；空值沿用旧文档的「打开链接」。
func actionKind(v string) string {
	k := strings.ToLower(strings.TrimSpace(v))
	if k == "" {
		return "link"
	}
	return k
}

func validActionKind(k string) bool {
	switch k {
	case "link", "call", "email", "qr", "top":
		return true
	}
	return false
}

// phoneHref 把展示用电话压成 tel: 可接受的形态（保留数字与 +）。
func phoneHref(v string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(v) {
		if (r >= '0' && r <= '9') || r == '+' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

//go:embed fabmenu.css
var fabmenuCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	vars := map[string]string{
		"accent":      orDefault(p.AccentColor, "var(--sky-c-primary, #2563eb)"),
		"br":          core.BoolVar(p.Position == "" || p.Position == "br"),
		"bl":          core.BoolVar(p.Position == "bl"),
		"tr":          core.BoolVar(p.Position == "tr"),
		"tl":          core.BoolVar(p.Position == "tl"),
		"action_bg":   orDefault(p.ActionBg, "var(--sky-c-surface, #fff)"),
		"action_text": orDefault(p.ActionText, "var(--sky-c-text, #111827)"),
		"radial":      core.BoolVar(strings.TrimSpace(p.Layout) == "radial"),
		"scroll_ring": core.BoolVar(p.ScrollRing),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, fabmenuCSS, vars); err != nil {
		core.ReportCSSCompileFailure("fabmenu", err)
	}
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

//go:embed fabmenu.html
var fabmenuTemplate string

//go:embed assets/enhance.js
var enhanceJS string
