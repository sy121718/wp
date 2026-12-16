package projectservice

import (
	"context"
	"errors"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

type themeFormWriter interface {
	GetTheme(context.Context, string) (*projectdto.ThemeResp, error)
	UpdateTheme(context.Context, *projectdto.ThemeUpdateReq) (*projectdto.ThemeResp, error)
}

// InvalidThemeForm 保留可定位的主题字段校验错误，供页面回显。
type InvalidThemeForm struct{ Err error }

func (e *InvalidThemeForm) Error() string { return e.Err.Error() }

// SaveThemeForm 读取当前主题、合并本次提交的绑定并保存合法设置。
func SaveThemeForm(ctx context.Context, themes themeFormWriter, id string, form *projectdto.ThemeSettingsFormReq) (json.RawMessage, error) {
	if id == "" {
		return nil, ErrThemeNotFound
	}
	theme, err := themes.GetTheme(ctx, id)
	if err != nil {
		return nil, err
	}
	if theme == nil {
		return nil, ErrThemeNotFound
	}
	var current struct {
		builder.StructureBindings
		MobileToolbar builder.ThemeMobileToolbar `json:"mobileToolbar"`
		Current       builder.ThemeSettings      `json:"-"`
	}
	currentSettings, _ := builder.ParseThemeSettings(theme.Settings)
	if len(theme.Settings) > 0 {
		_ = json.Unmarshal(theme.Settings, &current)
	}
	current.Current = builder.ThemeSettings{}
	if currentSettings != nil {
		current.Current = *currentSettings
	}
	slots, err := ThemeSlotTemplateFormValues(form, current.SlotTemplates)
	if err != nil {
		return nil, err
	}
	sentinel := form.StructureTemplateFields
	slots = applyNamedSlotTemplate(slots, "announcement", sentinel, form.AnnouncementTemplateID, current.SlotTemplates["announcement"])
	slots = applyNamedSlotTemplate(slots, "popup", sentinel, form.PopupTemplateID, current.SlotTemplates["popup"])
	ts, err := themeSettingsFromForm(form, current.MobileToolbar, &current.Current)
	if err != nil {
		return nil, &InvalidThemeForm{Err: err}
	}
	settings, err := json.Marshal(struct {
		builder.ThemeSettings
		builder.StructureBindings
	}{ts, builder.StructureBindings{
		HeaderTemplateID: StructureTemplateFormValue(sentinel, form.HeaderTemplateID, current.HeaderTemplateID),
		FooterTemplateID: StructureTemplateFormValue(sentinel, form.FooterTemplateID, current.FooterTemplateID),
		SlotTemplates:    slots,
	}})
	if err != nil {
		return nil, err
	}
	if _, err := builder.ParseThemeSettings(settings); err != nil {
		return settings, &InvalidThemeForm{Err: err}
	}
	_, err = themes.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: id, Name: theme.Name, Settings: settings})
	return settings, err
}

// themeSettingsFromForm 保留主题设置表单的字段归一规则。
func themeSettingsFromForm(form *projectdto.ThemeSettingsFormReq, currentToolbar builder.ThemeMobileToolbar, current *builder.ThemeSettings) (builder.ThemeSettings, error) {
	mt, err := themeMobileToolbarFromForm(form, currentToolbar)
	if err != nil {
		return builder.ThemeSettings{}, err
	}
	if current == nil {
		current = &builder.ThemeSettings{}
	}
	customFonts := append([]builder.ThemeCustomFont(nil), current.Typography.CustomFonts...)
	if strings.TrimSpace(form.CustomFontsFields) == "1" {
		customFonts, err = customFontsFromThemeForm(form)
		if err != nil {
			return builder.ThemeSettings{}, err
		}
	}
	ts := builder.ThemeSettings{

		Images: builder.ThemeImages{
			LazyLoad: strings.TrimSpace(form.ImagesLazyLoad),
			Skeleton: boolPtrFromForm(form.ImagesSkeleton),
		},
		Colors: builder.ThemeColors{
			Primary:         strings.TrimSpace(form.ColorPrimary),
			Secondary:       strings.TrimSpace(form.ColorSecondary),
			Accent:          strings.TrimSpace(form.ColorAccent),
			Success:         strings.TrimSpace(form.ColorSuccess),
			Warning:         strings.TrimSpace(form.ColorWarning),
			Danger:          strings.TrimSpace(form.ColorDanger),
			Text:            strings.TrimSpace(form.ColorText),
			Heading:         strings.TrimSpace(form.ColorHeading),
			Background:      strings.TrimSpace(form.ColorBackground),
			Surface:         strings.TrimSpace(form.ColorSurface),
			Border:          strings.TrimSpace(form.ColorBorder),
			ColorSchemeMode: firstNonEmpty(strings.TrimSpace(form.ColorSchemeMode), current.Colors.ColorSchemeMode),
			Dark:            current.Colors.Dark,
		},
		Typography: builder.ThemeTypography{
			Heading: builder.ThemeHeadingStyle{
				Color:      strings.TrimSpace(form.HeadingColor),
				FontWeight: strings.TrimSpace(form.HeadingFontWeight),
				FontSize:   strings.TrimSpace(form.HeadingFontSize),
				Spacing:    strings.TrimSpace(form.HeadingSpacing),
				FontFamily: strings.TrimSpace(form.HeadingFontFamily),
			},
			Body: builder.ThemeBodyStyle{
				Color:      strings.TrimSpace(form.BodyColor),
				FontSize:   strings.TrimSpace(form.BodyFontSize),
				LineHeight: strings.TrimSpace(form.BodyLineHeight),
				FontFamily: strings.TrimSpace(form.BodyFontFamily),
			},
			Link: builder.ThemeLinkStyle{
				Color:      strings.TrimSpace(form.LinkColor),
				HoverColor: strings.TrimSpace(form.LinkHoverColor),
				Underline:  strings.TrimSpace(form.LinkUnderline),
			},
			Scale:       current.Typography.Scale,
			CustomFonts: customFonts,
		},
		Button: themeButtonFromForm(form),
		Surface: builder.ThemeSurface{
			Radius:      strings.TrimSpace(form.SurfaceRadius),
			BorderWidth: strings.TrimSpace(form.SurfaceBorderWidth),
			BorderColor: strings.TrimSpace(form.SurfaceBorderColor),
			Shadow:      strings.TrimSpace(form.SurfaceShadow),
			Density:     current.Surface.Density,
		},
		Motion: builder.ThemeMotion{
			TransitionDuration:  strings.TrimSpace(form.MotionTransitionDuration),
			Easing:              strings.TrimSpace(form.MotionEasing),
			DefaultEntrance:     strings.TrimSpace(form.MotionDefaultEntrance),
			ViewTransitionStyle: strings.TrimSpace(form.MotionViewTransitionStyle),
			ViewTransitions:     boolPtrOf(strings.TrimSpace(form.MotionViewTransitionStyle) != "" && strings.TrimSpace(form.MotionViewTransitionStyle) != "off"),
			ScrollRevealDefault: current.Motion.ScrollRevealDefault,
		},
		MobileToolbar: mt,
		SchemaVersion: current.SchemaVersion,
		ThemeID:       current.ThemeID,
	}
	return ts, nil
}

func customFontsFromThemeForm(form *projectdto.ThemeSettingsFormReq) ([]builder.ThemeCustomFont, error) {
	if strings.TrimSpace(form.CustomFontsFields) != "1" {
		return nil, nil
	}
	n := len(form.CustomFontFamily)
	if len(form.CustomFontURL) != n || (len(form.CustomFontWeight) > 0 && len(form.CustomFontWeight) != n) || (len(form.CustomFontStyle) > 0 && len(form.CustomFontStyle) != n) {
		return nil, errors.New("theme custom fonts are not pairable")
	}
	out := make([]builder.ThemeCustomFont, 0, n)
	for i := 0; i < n; i++ {
		family := strings.TrimSpace(form.CustomFontFamily[i])
		rawURL := strings.TrimSpace(form.CustomFontURL[i])
		if family == "" && rawURL == "" {
			continue
		}
		weight := ""
		if i < len(form.CustomFontWeight) {
			weight = strings.TrimSpace(form.CustomFontWeight[i])
		}
		style := ""
		if i < len(form.CustomFontStyle) {
			style = strings.TrimSpace(form.CustomFontStyle[i])
		}
		out = append(out, builder.ThemeCustomFont{Family: family, URL: rawURL, Weight: weight, Style: style})
	}
	return out, nil
}

func themeMobileToolbarFromForm(form *projectdto.ThemeSettingsFormReq, current builder.ThemeMobileToolbar) (builder.ThemeMobileToolbar, error) {
	out := builder.ThemeMobileToolbar{
		Enabled:     strings.TrimSpace(form.MobileToolbarEnabled),
		AutoHide:    strings.TrimSpace(form.MobileToolbarAutoHide),
		ShowLabels:  strings.TrimSpace(form.MobileToolbarShowLabels),
		Scheme:      strings.TrimSpace(form.MobileToolbarScheme),
		ThemeToggle: firstNonEmpty(strings.TrimSpace(form.MobileToolbarThemeToggle), current.ThemeToggle),
	}
	if strings.TrimSpace(form.MobileToolbarFields) != "1" {
		out.Items = firstNonEmpty(strings.TrimSpace(form.MobileToolbarItems), current.Items)
		out.Custom = current.Custom
		return out, nil
	}
	out.Items = mobileToolbarBuiltinFormValue(form.MobileToolbarBuiltin)
	custom, err := MobileToolbarCustomFormValues(form.MobileToolbarCustomLabel, form.MobileToolbarCustomURL, form.MobileToolbarCustomIcon)
	if err != nil {
		return out, err
	}
	out.Custom = custom
	return out, nil
}

func mobileToolbarBuiltinFormValue(selected []string) string {
	seen := make(map[string]bool, len(selected))
	keys := make([]string, 0, len(selected))
	for _, raw := range selected {
		k := strings.TrimSpace(raw)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return builder.MobileToolbarNoBuiltins
	}
	return strings.Join(keys, ",")
}

// MobileToolbarCustomFormValues 配对自定义底栏按钮的静态平行数组，跳过名称与链接均为空的占位行。
func MobileToolbarCustomFormValues(labels, urls, icons []string) ([]builder.ThemeMobileToolbarItem, error) {
	if len(labels) != len(urls) || (len(icons) > 0 && len(icons) != len(labels)) {
		return nil, errors.New("theme mobile toolbar custom items are not pairable")
	}
	var out []builder.ThemeMobileToolbarItem
	for i := range labels {
		label := strings.TrimSpace(labels[i])
		rawURL := strings.TrimSpace(urls[i])
		var icon string
		if i < len(icons) {
			icon = strings.TrimSpace(icons[i])
		}
		if label == "" && rawURL == "" {
			continue
		}
		out = append(out, builder.ThemeMobileToolbarItem{
			Label: label,
			URL:   rawURL,
			Icon:  icon,
		})
	}
	return out, nil
}

func themeButtonFromForm(form *projectdto.ThemeSettingsFormReq) builder.ThemeButton {
	return builder.ThemeButton{
		Background:      strings.TrimSpace(form.ButtonBackground),
		Color:           strings.TrimSpace(form.ButtonColor),
		Radius:          strings.TrimSpace(form.ButtonRadius),
		FontWeight:      strings.TrimSpace(form.ButtonFontWeight),
		PaddingY:        strings.TrimSpace(form.ButtonPaddingY),
		PaddingX:        strings.TrimSpace(form.ButtonPaddingX),
		HoverBackground: strings.TrimSpace(form.ButtonHoverBackground),
		HoverColor:      strings.TrimSpace(form.ButtonHoverColor),
		BorderWidth:     strings.TrimSpace(form.ButtonBorderWidth),
		BorderStyle:     strings.TrimSpace(form.ButtonBorderStyle),
		BorderColor:     strings.TrimSpace(form.ButtonBorderColor),
		Shadow:          strings.TrimSpace(form.ButtonShadow),
	}
}

// StructureTemplateFormValue 归并结构模板的一个绑定键。
//
// 哨兵 structureTemplateFields=1 表示本次提交带了结构模板区块：此时空串就是主动解绑；
// 没有哨兵时（旧表单 / 脚本只提交单键）空值视为「未改」，保留当前绑定。
// 绑定后的 DTO 对「缺失」与「空串」都给出零值，而本函数只按值归并，
// 因此两种来源（DTO 字段 / 回显时读原始表单）都可以直接传入。
func StructureTemplateFormValue(sentinel, value, current string) string {
	if strings.TrimSpace(sentinel) != "1" {
		return firstNonEmpty(strings.TrimSpace(value), current)
	}
	return strings.TrimSpace(value)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ThemeSlotTemplateFormValues 把静态平行数组还原成「槽位名 → 模板 id」。
//
// 线上是 slotTemplateSlot / slotTemplateID 两个同名数组，按 DOM 顺序配对。
// 配对失败返回错误：缺值会让槽位串位，整份设置必须拒绝；没有提交任何槽位时
// 返回 current（保留库里已有绑定），这是「本页未编辑额外槽位」的合法语义。
// 空 id 表示清空该槽位绑定。
func ThemeSlotTemplateFormValues(form *projectdto.ThemeSettingsFormReq, current map[string]string) (map[string]string, error) {
	if len(form.SlotTemplateSlot) == 0 && len(form.SlotTemplateID) == 0 {
		return current, nil
	}
	if len(form.SlotTemplateSlot) != len(form.SlotTemplateID) {
		return nil, ErrThemeSlotMismatch
	}
	out := make(map[string]string, len(form.SlotTemplateSlot))
	for i, rawSlot := range form.SlotTemplateSlot {
		slot := strings.TrimSpace(rawSlot)
		if !ValidThemeSlotName(slot) {
			return nil, ErrThemeSlotMismatch
		}
		if _, dup := out[slot]; dup {
			return nil, ErrThemeSlotMismatch
		}
		out[slot] = strings.TrimSpace(form.SlotTemplateID[i])
	}
	return out, nil
}

// ValidThemeSlotName 只接受小写字母、数字与下划线：槽位名会作为设置对象的键，
// 不接受斜杠、点号或空白。
func ValidThemeSlotName(slot string) bool {
	if slot == "" || len(slot) > 64 {
		return false
	}
	for _, r := range slot {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
		default:
			return false
		}
	}
	return true
}

// ErrThemeSlotMismatch 表示槽位名与模板 ID 无法配对。
var ErrThemeSlotMismatch = errors.New("theme slot template rows are not pairable")

// applyNamedSlotTemplate 将主题设置页单独声明的槽位模板字段（如 announcementTemplateId）
// 写入 slotTemplates；当带有哨兵且值被主动清空时，移除该槽位绑定。
func applyNamedSlotTemplate(current map[string]string, slot, sentinel, value, fallback string) map[string]string {
	resolved := StructureTemplateFormValue(sentinel, value, fallback)
	out := make(map[string]string, len(current)+1)
	for k, v := range current {
		if k != slot && strings.TrimSpace(v) != "" {
			out[k] = v
		}
	}
	if resolved != "" {
		out[slot] = resolved
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func boolPtrOf(v bool) *bool { return &v }

func boolPtrFromForm(raw string) *bool {
	switch strings.TrimSpace(raw) {
	case "true":
		return boolPtrOf(true)
	case "false":
		return boolPtrOf(false)
	default:
		return nil
	}
}
