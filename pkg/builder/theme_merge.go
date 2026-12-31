package builder

import (
	json "go_wp/pkg/jsonx"
	"strings"
)

func MergeThemeSettings(base, override *ThemeSettings) *ThemeSettings {
	if override == nil {
		return base
	}
	if base == nil {
		out := *override
		out.Colors.Dark = mergeThemeColorsPtr(nil, override.Colors.Dark)
		out.Typography.CustomFonts = append([]ThemeCustomFont(nil), override.Typography.CustomFonts...)
		out.MobileToolbar.Custom = append([]ThemeMobileToolbarItem(nil), override.MobileToolbar.Custom...)
		return &out
	}
	out := *base
	if override.SchemaVersion != 0 {
		out.SchemaVersion = override.SchemaVersion
	}
	out.ThemeID = mergeThemeString(base.ThemeID, override.ThemeID)
	out.Colors = mergeThemeColors(base.Colors, override.Colors)
	out.Button = mergeThemeButton(base.Button, override.Button)
	out.Typography = mergeThemeTypography(base.Typography, override.Typography)
	out.Surface = mergeThemeSurface(base.Surface, override.Surface)
	out.Motion = mergeThemeMotion(base.Motion, override.Motion)
	out.Images = mergeThemeImages(base.Images, override.Images)
	out.MobileToolbar = mergeThemeMobileToolbar(base.MobileToolbar, override.MobileToolbar)
	return &out
}

func mergeThemeString(base, override string) string {
	if override != "" {
		return override
	}
	return base
}

func mergeBoolPtr(base, override *bool) *bool {
	if override != nil {
		v := *override
		return &v
	}
	if base != nil {
		v := *base
		return &v
	}
	return nil
}

func mergeThemeColorsPtr(base, override *ThemeColors) *ThemeColors {
	if override == nil {
		if base == nil {
			return nil
		}
		v := *base
		return &v
	}
	if base == nil {
		v := *override
		return &v
	}
	v := mergeThemeColors(*base, *override)
	return &v
}

func mergeThemeColors(base, override ThemeColors) ThemeColors {
	out := base
	out.Primary = mergeThemeString(base.Primary, override.Primary)
	out.Secondary = mergeThemeString(base.Secondary, override.Secondary)
	out.Accent = mergeThemeString(base.Accent, override.Accent)
	out.Success = mergeThemeString(base.Success, override.Success)
	out.Warning = mergeThemeString(base.Warning, override.Warning)
	out.Danger = mergeThemeString(base.Danger, override.Danger)
	out.Text = mergeThemeString(base.Text, override.Text)
	out.Heading = mergeThemeString(base.Heading, override.Heading)
	out.Background = mergeThemeString(base.Background, override.Background)
	out.Surface = mergeThemeString(base.Surface, override.Surface)
	out.Border = mergeThemeString(base.Border, override.Border)
	out.ColorSchemeMode = mergeThemeString(base.ColorSchemeMode, override.ColorSchemeMode)
	out.Dark = mergeThemeColorsPtr(base.Dark, override.Dark)
	return out
}

func mergeThemeTypography(base, override ThemeTypography) ThemeTypography {
	out := base
	out.Heading = mergeThemeHeadingStyle(base.Heading, override.Heading)
	out.Body = mergeThemeBodyStyle(base.Body, override.Body)
	out.Link = mergeThemeLinkStyle(base.Link, override.Link)
	out.Scale = mergeThemeString(base.Scale, override.Scale)
	if len(override.CustomFonts) > 0 {
		out.CustomFonts = append([]ThemeCustomFont(nil), override.CustomFonts...)
	} else {
		out.CustomFonts = append([]ThemeCustomFont(nil), base.CustomFonts...)
	}
	return out
}

func mergeThemeHeadingStyle(base, override ThemeHeadingStyle) ThemeHeadingStyle {
	out := base
	out.Color = mergeThemeString(base.Color, override.Color)
	out.FontWeight = mergeThemeString(base.FontWeight, override.FontWeight)
	out.FontSize = mergeThemeString(base.FontSize, override.FontSize)
	out.Spacing = mergeThemeString(base.Spacing, override.Spacing)
	out.FontFamily = mergeThemeString(base.FontFamily, override.FontFamily)
	return out
}

func mergeThemeBodyStyle(base, override ThemeBodyStyle) ThemeBodyStyle {
	out := base
	out.Color = mergeThemeString(base.Color, override.Color)
	out.FontSize = mergeThemeString(base.FontSize, override.FontSize)
	out.LineHeight = mergeThemeString(base.LineHeight, override.LineHeight)
	out.FontFamily = mergeThemeString(base.FontFamily, override.FontFamily)
	return out
}

func mergeThemeLinkStyle(base, override ThemeLinkStyle) ThemeLinkStyle {
	out := base
	out.Color = mergeThemeString(base.Color, override.Color)
	out.HoverColor = mergeThemeString(base.HoverColor, override.HoverColor)
	out.Underline = mergeThemeString(base.Underline, override.Underline)
	return out
}

func mergeThemeButton(base, override ThemeButton) ThemeButton {
	out := base
	out.Background = mergeThemeString(base.Background, override.Background)
	out.Color = mergeThemeString(base.Color, override.Color)
	out.Radius = mergeThemeString(base.Radius, override.Radius)
	out.FontWeight = mergeThemeString(base.FontWeight, override.FontWeight)
	out.PaddingY = mergeThemeString(base.PaddingY, override.PaddingY)
	out.PaddingX = mergeThemeString(base.PaddingX, override.PaddingX)
	out.HoverBackground = mergeThemeString(base.HoverBackground, override.HoverBackground)
	out.HoverColor = mergeThemeString(base.HoverColor, override.HoverColor)
	out.BorderWidth = mergeThemeString(base.BorderWidth, override.BorderWidth)
	out.BorderStyle = mergeThemeString(base.BorderStyle, override.BorderStyle)
	out.BorderColor = mergeThemeString(base.BorderColor, override.BorderColor)
	out.Shadow = mergeThemeString(base.Shadow, override.Shadow)
	return out
}

func mergeThemeSurface(base, override ThemeSurface) ThemeSurface {
	out := base
	out.Radius = mergeThemeString(base.Radius, override.Radius)
	out.BorderWidth = mergeThemeString(base.BorderWidth, override.BorderWidth)
	out.BorderColor = mergeThemeString(base.BorderColor, override.BorderColor)
	out.Shadow = mergeThemeString(base.Shadow, override.Shadow)
	out.Density = mergeThemeString(base.Density, override.Density)
	return out
}

func mergeThemeMotion(base, override ThemeMotion) ThemeMotion {
	out := base
	out.TransitionDuration = mergeThemeString(base.TransitionDuration, override.TransitionDuration)
	out.Easing = mergeThemeString(base.Easing, override.Easing)
	out.Profile = mergeThemeString(base.Profile, override.Profile)
	out.DefaultHover = mergeThemeString(base.DefaultHover, override.DefaultHover)
	out.DefaultActive = mergeThemeString(base.DefaultActive, override.DefaultActive)
	out.ScrollProgress = mergeThemeString(base.ScrollProgress, override.ScrollProgress)
	out.DefaultEntrance = mergeThemeString(base.DefaultEntrance, override.DefaultEntrance)
	out.ViewTransitionStyle = mergeThemeString(base.ViewTransitionStyle, override.ViewTransitionStyle)
	out.ViewTransitions = mergeBoolPtr(base.ViewTransitions, override.ViewTransitions)
	out.ScrollRevealDefault = mergeBoolPtr(base.ScrollRevealDefault, override.ScrollRevealDefault)
	return out
}

func mergeThemeImages(base, override ThemeImages) ThemeImages {
	out := base
	out.LazyLoad = mergeThemeString(base.LazyLoad, override.LazyLoad)
	out.Skeleton = mergeBoolPtr(base.Skeleton, override.Skeleton)
	return out
}

func mergeThemeMobileToolbar(base, override ThemeMobileToolbar) ThemeMobileToolbar {
	out := base
	out.Enabled = mergeThemeString(base.Enabled, override.Enabled)
	out.Items = mergeThemeString(base.Items, override.Items)
	out.ShowLabels = mergeThemeString(base.ShowLabels, override.ShowLabels)
	out.Scheme = mergeThemeString(base.Scheme, override.Scheme)
	out.AutoHide = mergeThemeString(base.AutoHide, override.AutoHide)
	if len(override.Custom) > 0 {
		out.Custom = append([]ThemeMobileToolbarItem(nil), override.Custom...)
	} else {
		out.Custom = append([]ThemeMobileToolbarItem(nil), base.Custom...)
	}
	return out
}

func InjectThemeID(themeJSON json.RawMessage, themeID string) json.RawMessage {
	if strings.TrimSpace(themeID) == "" {
		return themeJSON
	}
	m := rawToThemeMap(themeJSON)
	if m == nil {

		return themeJSON
	}
	m["themeId"] = themeID
	out, err := json.Marshal(m)
	if err != nil {
		return themeJSON
	}
	return out
}

func MergeThemeRawJSON(themeJSON, overrideJSON json.RawMessage) json.RawMessage {
	base := rawToThemeMap(themeJSON)
	override := rawToThemeMap(overrideJSON)
	switch {
	case len(base) == 0 && len(override) == 0:
		return nil
	case len(override) == 0:
		return themeJSON
	case len(base) == 0:
		return overrideJSON
	}
	out, err := json.Marshal(mergeThemeMap(base, override))
	if err != nil {
		return themeJSON
	}
	return out
}

func isEmptyThemeValue(v any) bool {
	switch val := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(val) == ""
	case map[string]any:
		return len(val) == 0
	case []any:
		return len(val) == 0
	}
	return false
}

func rawToThemeMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

func mergeThemeMap(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, ov := range override {

		if isEmptyThemeValue(ov) {
			continue
		}
		bv, ok := out[k]
		if !ok {
			out[k] = ov
			continue
		}
		bMap, bIsMap := bv.(map[string]any)
		oMap, oIsMap := ov.(map[string]any)
		if bIsMap && oIsMap {
			out[k] = mergeThemeMap(bMap, oMap)
			continue
		}
		out[k] = ov
	}
	return out
}
