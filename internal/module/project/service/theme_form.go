package projectservice

import (
	"context"
	"errors"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

// ThemeFormWriter 只读写当前主题的表单设置。
type ThemeFormWriter interface {
	GetTheme(context.Context, string) (*projectdto.ThemeResp, error)
	UpdateTheme(context.Context, *projectdto.ThemeUpdateReq) (*projectdto.ThemeResp, error)
}

// InvalidThemeForm 保留可定位的主题字段校验错误，供页面回显。
type InvalidThemeForm struct{ Err error }

func (e *InvalidThemeForm) Error() string { return e.Err.Error() }

// SaveThemeForm 读取当前主题、合并本次提交的绑定并保存合法设置。
func SaveThemeForm(ctx context.Context, themes ThemeFormWriter, id string, form *projectdto.ThemeSettingsFormReq) (json.RawMessage, error) {
	if id == "" {
		return nil, ErrThemeNotFound
	}
	theme, err := themes.GetTheme(ctx, id)
	if err != nil {
		return nil, err
	}
	settings, err := themeFormSettings(theme, form)
	if err != nil {
		return settings, err
	}
	_, err = themes.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: id, Name: theme.Name, Settings: settings})
	return settings, err
}

// themeFormSettings 是保存和整页试用共用的纯转换，未提交的绑定沿用主题库当前值。
func themeFormSettings(theme *projectdto.ThemeResp, form *projectdto.ThemeSettingsFormReq) (json.RawMessage, error) {
	if theme == nil {
		return nil, ErrThemeNotFound
	}
	var current struct {
		builder.StructureBindings
		MobileToolbar builder.ThemeMobileToolbar `json:"mobileToolbar"`
		Current       builder.ThemeSettings      `json:"-"`
	}
	currentSettings, err := ParseThemeSettings(theme.Settings)
	if err != nil {
		return nil, err
	}
	if len(theme.Settings) > 0 && json.Unmarshal(theme.Settings, &current) != nil {
		return nil, ErrInvalidThemeSettings
	}
	current.Current = *currentSettings
	// 没有在本次表单中编辑的槽位以服务端当前绑定为准。
	if form.HeaderTemplateID != nil {
		current.HeaderTemplateID = strings.TrimSpace(*form.HeaderTemplateID)
	}
	if form.FooterTemplateID != nil {
		current.FooterTemplateID = strings.TrimSpace(*form.FooterTemplateID)
	}
	for slot, id := range map[string]*string{"announcement": form.AnnouncementTemplateID, "popup": form.PopupTemplateID} {
		if id == nil {
			continue
		}
		val := strings.TrimSpace(*id)
		if val == "" {
			delete(current.SlotTemplates, slot)
			continue
		}
		if current.SlotTemplates == nil {
			current.SlotTemplates = map[string]string{}
		}
		current.SlotTemplates[slot] = val
	}
	ts, err := themeSettingsFromForm(form, current.MobileToolbar, &current.Current)
	if err != nil {
		return nil, &InvalidThemeForm{Err: err}
	}
	settings, err := json.Marshal(struct {
		builder.ThemeSettings
		builder.StructureBindings
	}{ts, current.StructureBindings})
	if err != nil {
		return nil, err
	}
	if _, err := builder.ParseThemeSettings(settings); err != nil {
		return settings, &InvalidThemeForm{Err: err}
	}
	return settings, nil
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
			ColorSchemeMode: strings.TrimSpace(form.ColorSchemeMode),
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
			Accent:      strings.TrimSpace(form.TypographyAccent),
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
			Profile:             strings.TrimSpace(form.MotionProfile),
			DefaultHover:        strings.TrimSpace(form.MotionDefaultHover),
			DefaultActive:       strings.TrimSpace(form.MotionDefaultActive),
			TransitionDuration:  strings.TrimSpace(form.MotionTransitionDuration),
			Easing:              strings.TrimSpace(form.MotionEasing),
			DefaultEntrance:     strings.TrimSpace(form.MotionDefaultEntrance),
			ViewTransitionStyle: strings.TrimSpace(form.MotionViewTransitionStyle),
			ViewTransitions:     boolPtrOf(strings.TrimSpace(form.MotionViewTransitionStyle) != "" && strings.TrimSpace(form.MotionViewTransitionStyle) != "off"),
			ScrollRevealDefault: current.Motion.ScrollRevealDefault,
			ScrollProgress:      strings.TrimSpace(form.MotionScrollProgress),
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
		ThemeToggle: strings.TrimSpace(form.MobileToolbarThemeToggle),
	}
	if strings.TrimSpace(form.MobileToolbarFields) != "1" {
		out.Items = utils.FirstNonEmpty(strings.TrimSpace(form.MobileToolbarItems), current.Items)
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
