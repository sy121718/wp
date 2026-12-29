package userforms

import (
	_ "embed"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.userForms"

const (
	ModeLogin    = "login"
	ModeRegister = "register"
	ModeForgot   = "forgot"
	ModeReset    = "reset"
	ModeAccount  = "account"

	ModeProfile    = "profile"
	ModePreference = "preference"
	ModePassword   = "password"
	ModeSessions   = "sessions"
)

var formModes = map[string]struct{}{
	ModeLogin:      {},
	ModeRegister:   {},
	ModeForgot:     {},
	ModeReset:      {},
	ModeAccount:    {},
	ModeProfile:    {},
	ModePreference: {},
	ModePassword:   {},
	ModeSessions:   {},
}

type Props struct {
	ShowMemberContent bool `json:"showMemberContent,omitempty" ct:"bool,sec=content,label=显示会员专享内容"`
	ShowGiftCard      bool `json:"showGiftCard,omitempty" ct:"bool,sec=content,label=显示礼品卡"`
	ShowLoyalty       bool `json:"showLoyalty,omitempty" ct:"bool,sec=content,label=显示积分与个人券"`
	ShowAffiliate     bool `json:"showAffiliate,omitempty" ct:"bool,sec=content,label=显示推广联盟"`
	ShowSubscription  bool `json:"showSubscription,omitempty" ct:"bool,sec=content,label=显示订阅与续费"`
	ShowFunnel        bool `json:"showFunnel,omitempty" ct:"bool,sec=content,label=显示销售活动与漏斗"`

	Mode string `json:"mode,omitempty" ct:"select,login=登录,register=注册,forgot=找回密码,reset=重置密码,account=我的账号,profile=账号资料,preference=账号偏好,password=修改密码,sessions=登录设备,default=account,sec=content,label=功能视图" l10n:"-"`

	Title       string `json:"title,omitempty" ct:"text,maxlen=30,sec=content,label=标题" l10n:"text,maxRunes=30"`
	Description string `json:"description,omitempty" ct:"textarea,maxlen=240,sec=content,label=说明" l10n:"text"`

	ShowTitle bool `json:"showTitle,omitempty" ct:"bool,sec=content,label=显示标题"`

	Next string `json:"next,omitempty" ct:"string,maxlen=200,sec=content,label=登录后跳转地址" l10n:"-"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=主色" l10n:"-"`

	MaxWidth string `json:"maxWidth,omitempty" ct:"dimension,maxlen=20,sec=style,label=容器最大宽度" l10n:"-"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=圆角" l10n:"-"`

	BtnColor string `json:"btnColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct{ core.Atom[Props] }

func (*Component) Actions() []core.ActionSpec {
	return []core.ActionSpec{{Key: "authenticated", AllowedKinds: []core.ActionKind{core.ActionPage, core.ActionPresentation, core.ActionLocal, core.ActionInstance}, TargetCapability: "user.account"}}
}
func (*Component) RequiredActions() []string { return nil }
func (*Component) Parts() []core.PartSpec {
	parts := make([]core.PartSpec, 0, 9)
	for _, mode := range []string{ModeLogin, ModeRegister, ModeForgot, ModeReset, ModeAccount, ModeProfile, ModePreference, ModePassword, ModeSessions} {
		parts = append(parts, core.PartSpec{Key: mode, Capabilities: []string{"user." + mode}})
	}
	return parts
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "账号中心",
		Hint:            "登录注册、找回密码、资料偏好与设备管理，自动衔接完整流程",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"mode":      "account",
			"title":     "",
			"showTitle": true,
			"next":      "",
		},
		TypeName: Type,
	},
}}

func effectiveMode(p *Props) string {
	if mode := strings.TrimSpace(p.Mode); mode != "" {
		if _, ok := formModes[mode]; ok {
			return mode
		}
	}
	return ModeLogin
}

func effectiveTitle(p *Props) string {
	return strings.TrimSpace(p.Title)
}

func effectiveColor(p *Props) string {
	if c := strings.TrimSpace(p.Color); c != "" {
		return c
	}
	return "var(--sky-c-primary, #171717)"
}

//go:embed userforms.css
var userFormsCSS string

func (p *Props) hasBusiness() bool {
	return p != nil && (p.ShowMemberContent || p.ShowGiftCard || p.ShowLoyalty || p.ShowAffiliate || p.ShowSubscription || p.ShowFunnel)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	maxWidth := "680px"
	cardBg := "var(--sky-c-surface, #fff)"
	borderColor := "var(--sky-c-border, #e5e7eb)"
	radius := "var(--sky-radius-xl, 12px)"
	btnColor := "var(--sky-c-surface, #fff)"
	if p != nil {
		if v := strings.TrimSpace(p.MaxWidth); v != "" {
			maxWidth = v
		}
		if v := strings.TrimSpace(p.CardBg); v != "" {
			cardBg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			borderColor = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
		if v := strings.TrimSpace(p.BtnColor); v != "" {
			btnColor = v
		}
	}
	vars := map[string]string{
		"color":       effectiveColor(p),
		"maxWidth":    maxWidth,
		"cardBg":      cardBg,
		"borderColor": borderColor,
		"radius":      radius,
		"btnColor":    btnColor,
	}
	styles := userFormsCSS
	if p.hasBusiness() {
		styles += businessCSS
		if p.ShowMemberContent {
			styles += membershipCSS
		}
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, styles, vars); err != nil {
		core.ReportCSSCompileFailure("userForms", err)
	}
}

//go:embed membership.css
var membershipCSS string

//go:embed business.css
var businessCSS string

//go:embed user_forms_widget.html
var userFormsTemplate string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-user-title"})
	core.RegisterTemplate("user_forms_widget", userFormsTemplate)
}
