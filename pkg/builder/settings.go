package builder

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"

	"golang.org/x/crypto/bcrypt"
)

const (
	LayoutBoxed = "boxed"
	LayoutFull  = "full"
)

const (
	bodyClassPage  = "sky-page"
	bodyClassBoxed = "sky-boxed"
	bodyClassFull  = "sky-full"
)

var bodyClassRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

type PageSettings struct {
	Layout PageLayout `json:"layout"`
	Base   BaseStyle  `json:"base"`

	Theme *ThemeSettings `json:"theme,omitempty"`

	ThemeOverride *ThemeSettings `json:"themeOverride,omitempty"`
	SEO           SEO            `json:"seo"`
	BodyClasses   []string       `json:"bodyClasses,omitempty"`

	Access *AccessGuardSettings `json:"access,omitempty"`

	Structure         StructureBindings  `json:"structure,omitempty"`
	StructureOverride *StructureOverride `json:"structureOverride,omitempty"`
	HeaderBehavior    *HeaderBehavior    `json:"headerBehavior,omitempty"`
}

// StructureSlotHidden 表示当前页面显式隐藏对应外壳槽位（覆盖主题默认绑定）。
const StructureSlotHidden = "none"

type HeaderBehavior = core.HeaderBehavior

// StructureOverride 保存单页对站点外壳（页眉/页脚/公告条/弹窗）和页眉行为的覆写声明。
// 空串表示跟随主题/页眉默认，"none" 表示本页隐藏，其余值作为目标模板 ID。
type StructureOverride struct {
	HeaderTemplateID       string `json:"headerTemplateId,omitempty"`
	FooterTemplateID       string `json:"footerTemplateId,omitempty"`
	AnnouncementTemplateID string `json:"announcementTemplateId,omitempty"`
	PopupTemplateID        string `json:"popupTemplateId,omitempty"`
	HeaderOverlap          string `json:"headerOverlap,omitempty"`
	HeaderSticky           string `json:"headerSticky,omitempty"`
}

type StructureBindings struct {
	HeaderTemplateID string `json:"headerTemplateId,omitempty"`
	FooterTemplateID string `json:"footerTemplateId,omitempty"`

	SlotTemplates map[string]string `json:"slotTemplates,omitempty"`
}

func (s StructureBindings) TemplateBindings() map[string]string {
	out := make(map[string]string, len(s.SlotTemplates)+2)
	for slot, templateID := range s.SlotTemplates {
		if id := strings.TrimSpace(templateID); id != "" {
			out[slot] = id
		}
	}
	if id := strings.TrimSpace(s.HeaderTemplateID); id != "" && out[SlotHeader] == "" {
		out[SlotHeader] = id
	}
	if id := strings.TrimSpace(s.FooterTemplateID); id != "" && out[SlotFooter] == "" {
		out[SlotFooter] = id
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s StructureBindings) IsEmpty() bool {
	return len(s.TemplateBindings()) == 0
}

type PageLayout struct {
	Mode string `json:"mode"`

	MaxWidth string `json:"maxWidth,omitempty"`

	MainLandmark bool `json:"mainLandmark"`

	SafePadding struct {
		Desktop string `json:"desktop,omitempty"`
		Tablet  string `json:"tablet,omitempty"`
		Mobile  string `json:"mobile,omitempty"`
	} `json:"safePadding,omitempty"`
}

// UnmarshalJSON 让未显式写 mainLandmark 的页面默认开启 <main> 主地标（显式 false 仍可关闭）。
func (l *PageLayout) UnmarshalJSON(data []byte) error {
	type plain PageLayout
	raw := struct {
		*plain
		MainLandmark *bool `json:"mainLandmark"`
	}{plain: (*plain)(l)}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.MainLandmark == nil {
		l.MainLandmark = true
	} else {
		l.MainLandmark = *raw.MainLandmark
	}
	return nil
}

type BaseStyle struct {
	BackgroundColor string `json:"backgroundColor,omitempty"`

	BackgroundImage string `json:"backgroundImage,omitempty"`

	BackgroundFixed bool `json:"backgroundFixed,omitempty"`
}

type ProductOfferLD struct {
	SKU           string  `json:"sku,omitempty"`
	Price         string  `json:"price,omitempty"`
	PriceCurrency string  `json:"priceCurrency,omitempty"`
	Availability  string  `json:"availability,omitempty"`
	RatingValue   float64 `json:"ratingValue,omitempty"`
	RatingCount   int     `json:"ratingCount,omitempty"`
}

type SEO struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`

	FocusKeyword string `json:"focusKeyword,omitempty"`

	SecondaryKeywords []string `json:"secondaryKeywords,omitempty"`

	Canonical string `json:"canonical,omitempty"`

	OGImage string `json:"ogImage,omitempty"`

	Intent string `json:"intent,omitempty"`

	SchemaType string `json:"schemaType,omitempty"`

	ProductOffer *ProductOfferLD `json:"productOffer,omitempty"`

	RobotsIndex string `json:"robotsIndex,omitempty"`

	RobotsFollow string `json:"robotsFollow,omitempty"`
}

const (
	AccessPublic = "public"

	AccessPassword = "password"

	AccessMembers = "members"
)

const MaxAccessPasswordBytes = 72

type AccessGuardSettings struct {
	Type string `json:"type,omitempty"`

	PasswordHash string `json:"passwordHash,omitempty"`
}

func (a *AccessGuardSettings) IsPublic() bool {
	if a == nil {
		return true
	}
	return a.Type == "" || a.Type == AccessPublic
}

func (a *AccessGuardSettings) TypeOrDefault() string {
	if a == nil || a.Type == "" {
		return AccessPublic
	}
	return a.Type
}

func validateSettings(s *PageSettings) (err error) {
	switch s.Layout.Mode {
	case LayoutBoxed, LayoutFull:
	default:
		return fmt.Errorf("无效的版心模式: %q", s.Layout.Mode)
	}

	if s.Layout.Mode == LayoutBoxed {
		if s.Layout.MaxWidth == "" {
			return errors.New("定宽模式下必须设置最大内容宽度")
		}
		if !safeCSS(s.Layout.MaxWidth) {
			return fmt.Errorf("无效的最大内容宽度值: %q", s.Layout.MaxWidth)
		}
	}

	for bp, v := range map[string]string{
		"desktop": s.Layout.SafePadding.Desktop,
		"tablet":  s.Layout.SafePadding.Tablet,
		"mobile":  s.Layout.SafePadding.Mobile,
	} {
		if v != "" && !safeCSS(v) {
			return fmt.Errorf("无效的 %s 端安全留白值: %q", bp, v)
		}
	}

	if !safeCSS(s.Base.BackgroundColor) {
		return fmt.Errorf("无效的背景颜色值: %q", s.Base.BackgroundColor)
	}
	if s.Base.BackgroundImage != "" && !safeCSS(s.Base.BackgroundImage) {
		return fmt.Errorf("无效的背景图地址: %q", s.Base.BackgroundImage)
	}

	if len(s.SEO.Title) > 200 {
		return errors.New("页面标题过长（上限 200 字符）")
	}
	if len(s.SEO.Description) > 500 {
		return errors.New("页面描述过长（上限 500 字符）")
	}

	if s.Theme != nil {
		if err := ValidateThemeSettings(s.Theme); err != nil {
			return fmt.Errorf("页面主题非法: %w", err)
		}
	}
	if s.ThemeOverride != nil {
		if err := ValidateThemeSettings(s.ThemeOverride); err != nil {
			return fmt.Errorf("页面主题覆盖非法: %w", err)
		}
	}

	switch s.SEO.RobotsIndex {
	case "", robotIndex, robotNoIndex:
	default:
		return fmt.Errorf("无效的 robots 索引指令: %q", s.SEO.RobotsIndex)
	}
	switch s.SEO.RobotsFollow {
	case "", robotFollow, robotNoFollow:
	default:
		return fmt.Errorf("无效的 robots 跟踪指令: %q", s.SEO.RobotsFollow)
	}

	if err := validateAccessSettings(s.Access); err != nil {
		return err
	}
	if err := validateStructureOverride(s.StructureOverride); err != nil {
		return err
	}
	if err := s.HeaderBehavior.Validate(); err != nil {
		return err
	}

	for _, cls := range s.BodyClasses {
		if !bodyClassRe.MatchString(cls) {
			return fmt.Errorf("无效的 body 自定义 class: %q", cls)
		}
	}
	return nil
}

func safeCSS(v string) bool {
	return core.IsSafeCSSValue(v)
}

func validateStructureOverride(o *StructureOverride) error {
	if o == nil {
		return nil
	}
	for _, pair := range [][2]string{
		{"页眉", o.HeaderTemplateID},
		{"页脚", o.FooterTemplateID},
		{"公告条", o.AnnouncementTemplateID},
		{"全站弹窗", o.PopupTemplateID},
	} {
		if len(strings.TrimSpace(pair[1])) > 64 {
			return fmt.Errorf("%s 模板覆写 ID 过长", pair[0])
		}
	}
	switch strings.TrimSpace(o.HeaderOverlap) {
	case "", "on", "off":
	default:
		return fmt.Errorf("无效的页眉透明叠压覆写值: %q", o.HeaderOverlap)
	}
	switch strings.TrimSpace(o.HeaderSticky) {
	case "", core.HeaderStickyOff, core.HeaderStickyStick, core.HeaderStickySmart:
	default:
		return fmt.Errorf("无效的页眉吸顶覆写值: %q", o.HeaderSticky)
	}
	return nil
}

func validateAccessSettings(a *AccessGuardSettings) error {
	if a == nil {
		return nil
	}
	switch a.Type {
	case "", AccessPublic, AccessMembers:
		return nil
	case AccessPassword:
		hash := strings.TrimSpace(a.PasswordHash)
		if hash == "" {
			return errors.New("密码保护必须先设置访问密码")
		}
		if len(hash) > 100 {
			return errors.New("访问密码哈希长度非法")
		}

		if _, err := bcrypt.Cost([]byte(hash)); err != nil {
			return errors.New("访问密码哈希非法（需为 bcrypt 哈希）")
		}
		return nil
	default:
		return fmt.Errorf("无效的访问权限类型: %q", a.Type)
	}
}

func compileSettingsCSS(s *PageSettings, b *core.CSSBuckets) {
	// 浏览器默认样式里有两处会直接破坏页面级布局控制，编译产物必须自己清掉
	// （站点 CSS 是发布产物里唯一的样式来源，没有别的 reset 兜底）：
	//   - html 在移动端 Safari 默认 text-size-adjust: auto，横屏会自动放大正文，
	//     与「全宽铺满视口」的意图冲突。Safari 15 只认前缀写法，两条都写。
	//   - body 默认 margin: 8px。全宽模式下 compileSettingsCSS 不输出任何
	//     max-width/padding，这 8px 就是用户看到的「所有组件离边缘有细小空白」。
	b.AddReset(core.BreakpointDesktop, "html", []string{
		"-webkit-text-size-adjust: 100%",
		"text-size-adjust: 100%",
	})

	// 全站统一 border-box：组件把 padding/border 算进自己声明的宽度和高度，
	// 否则 width:100% + padding 会向外溢出容器（输入框、按钮、更多链接都踩过）。
	// 放在 sky-reset 层（最低优先级）：组件自己在更高层声明的规则仍然覆盖它，
	// 不会出现 body.sky-boxed .sky-section (0,2,1) 反向压过节点显式配置的情况。
	b.AddReset(core.BreakpointDesktop, "*, *::before, *::after", []string{"box-sizing: border-box"})

	const defaultSansFontFamily = `var(--sky-font-body, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif)`
	var themeBodyFont string
	if s.Theme != nil {
		themeBodyFont = strings.TrimSpace(s.Theme.Typography.Body.FontFamily)
	}
	var body []string
	body = append(body, "margin: 0")
	if themeBodyFont != "" {
		body = append(body, "font-family: "+themeBodyFont)
	} else {
		body = append(body, "font-family: "+defaultSansFontFamily)
	}
	if v := s.Base.BackgroundColor; v != "" {
		body = append(body, "background-color: "+v)
	}
	if v := s.Base.BackgroundImage; v != "" {
		body = append(body, "background-image: url("+v+")")
	}
	if s.Base.BackgroundFixed {
		body = append(body, "background-attachment: fixed")
	}

	body = append(body, "container-name: sky-theme")
	b.AddReset(core.BreakpointDesktop, "body", body)

	b.AddReset(core.BreakpointDesktop, "."+core.SROnlyClass, []string{
		"position: absolute",
		"width: 1px",
		"height: 1px",
		"margin: -1px",
		"padding: 0",
		"border: 0",
		"clip-path: inset(50%)",
		"overflow: hidden",
		"white-space: nowrap",
	})

	if s.Layout.Mode != LayoutBoxed {
		// 全宽模式不输出页面主体宽度规则：body 默认即视口 100% 宽，显式写 width:100% 是冗余声明，
		// 还会让所有全宽页面的产物字节变化（AGENTS.md 不变量 5）。
		// 窄视口不横向溢出由节点的 min(100%, 设计宽度) 保证（core.widthCap），不靠主体规则。
		return
	}

	var sec []string
	sec = append(sec, "max-width: "+s.Layout.MaxWidth)
	sec = append(sec, "margin-left: auto")
	sec = append(sec, "margin-right: auto")
	if v := s.Layout.SafePadding.Desktop; v != "" {
		sec = append(sec, "padding-left: "+v)
		sec = append(sec, "padding-right: "+v)
	}
	b.AddReset(core.BreakpointDesktop, "body."+bodyClassBoxed+" ."+core.SectionClass, sec)

	if v := s.Layout.SafePadding.Tablet; v != "" {
		b.AddReset(core.BreakpointTablet, "body."+bodyClassBoxed+" ."+core.SectionClass, []string{
			"padding-left: " + v, "padding-right: " + v,
		})
	}
	if v := s.Layout.SafePadding.Mobile; v != "" {
		b.AddReset(core.BreakpointMobile, "body."+bodyClassBoxed+" ."+core.SectionClass, []string{
			"padding-left: " + v, "padding-right: " + v,
		})
	}
}
