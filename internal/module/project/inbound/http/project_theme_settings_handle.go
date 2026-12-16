package projecthttp

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

// panelOption 是主题字段候选表的内部条目（值 + 中文标签），只用于构造视图。
type panelOption struct {
	Value    string
	Label    string
	Selected bool
}

// themeField 是主题设置字段的内部声明，只用于构造视图。
type themeField struct {
	Label   string
	Path    string
	Name    string
	Kind    string
	Options []panelOption
}

// themeFieldGroup 是主题设置字段分组的内部声明，只用于构造视图。
type themeFieldGroup struct {
	Title  string
	Fields []themeField
}

var themeLabelKeys = map[string]string{

	"颜色":                   projectenums.ThemeSettingsLabelColors,
	"排版 · 标题":              projectenums.ThemeSettingsLabelTypographyHeading,
	"排版 · 正文":              projectenums.ThemeSettingsLabelTypographyBody,
	"排版 · 链接":              projectenums.ThemeSettingsLabelTypographyLink,
	"按钮":                   projectenums.ThemeSettingsLabelButton,
	"表面":                   projectenums.ThemeSettingsLabelSurface,
	"图片":                   projectenums.ThemeSettingsLabelImages,
	"动效":                   projectenums.ThemeSettingsLabelMotion,
	"移动端底部栏":               projectenums.ThemeSettingsLabelMobileToolbar,
	"显示断点":                 projectenums.ThemeSettingsLabelMobBarBreak,
	"下滑自动隐藏":               projectenums.ThemeSettingsLabelMobBarAutoHide,
	"显示文字标签":               projectenums.ThemeSettingsLabelMobBarLabels,
	"底栏配色":                 projectenums.ThemeSettingsLabelMobBarScheme,
	"关闭（不显示）":              projectenums.ThemeSettingsLabelOptMbOff,
	"开启 · 仅手机 (≤767px)":    projectenums.ThemeSettingsLabelOptMbPhone,
	"开启 · 手机与平板 (≤1024px)": projectenums.ThemeSettingsLabelOptMbTablet,
	"开启 · 下滑隐藏（默认）":        projectenums.ThemeSettingsLabelOptMbAhDef,
	"开启 · 下滑隐藏，上滑恢复":       projectenums.ThemeSettingsLabelOptMbAhOn,
	"关闭 · 始终固定在底部":         projectenums.ThemeSettingsLabelOptMbAhOff,
	"显示（默认）":               projectenums.ThemeSettingsLabelOptMbLblDef,
	"显示标签":                 projectenums.ThemeSettingsLabelOptMbLblOn,
	"仅图标":                  projectenums.ThemeSettingsLabelOptMbLblIcon,
	"浅色（跟随表面）":             projectenums.ThemeSettingsLabelOptMbColDef,
	"浅色表面":                 projectenums.ThemeSettingsLabelOptMbColLight,
	"深色底栏":                 projectenums.ThemeSettingsLabelOptMbColDark,

	"主色":     projectenums.ThemeSettingsLabelPrimaryColor,
	"次色":     projectenums.ThemeSettingsLabelSecondaryColor,
	"点缀色":    projectenums.ThemeSettingsLabelAccentColor,
	"成功色":    projectenums.ThemeSettingsLabelSuccessColor,
	"警告色":    projectenums.ThemeSettingsLabelWarningColor,
	"危险色":    projectenums.ThemeSettingsLabelDangerColor,
	"正文色":    projectenums.ThemeSettingsLabelBodyColor,
	"标题色":    projectenums.ThemeSettingsLabelHeadingColor,
	"页面背景":   projectenums.ThemeSettingsLabelPageBackground,
	"卡片底色":   projectenums.ThemeSettingsLabelCardSurface,
	"边框色":    projectenums.ThemeSettingsLabelBorderColor,
	"字重":     projectenums.ThemeSettingsLabelFontWeight,
	"基准字号":   projectenums.ThemeSettingsLabelHeadingSize,
	"标题下间距":  projectenums.ThemeSettingsLabelHeadingSpacing,
	"字体":     projectenums.ThemeSettingsLabelFontFamily,
	"字号":     projectenums.ThemeSettingsLabelBodySize,
	"行高":     projectenums.ThemeSettingsLabelLineHeight,
	"悬停色":    projectenums.ThemeSettingsLabelLinkHoverColor,
	"下划线":    projectenums.ThemeSettingsLabelUnderline,
	"背景":     projectenums.ThemeSettingsLabelButtonBackground,
	"文字色":    projectenums.ThemeSettingsLabelButtonTextColor,
	"圆角":     projectenums.ThemeSettingsLabelRadius,
	"纵向内边距":  projectenums.ThemeSettingsLabelPaddingY,
	"横向内边距":  projectenums.ThemeSettingsLabelPaddingX,
	"悬停背景":   projectenums.ThemeSettingsLabelHoverBackground,
	"悬停文字色":  projectenums.ThemeSettingsLabelHoverTextColor,
	"边框宽":    projectenums.ThemeSettingsLabelBorderWidth,
	"边框样式":   projectenums.ThemeSettingsLabelBorderStyle,
	"阴影":     projectenums.ThemeSettingsLabelShadow,
	"全局圆角":   projectenums.ThemeSettingsLabelGlobalRadius,
	"默认阴影":   projectenums.ThemeSettingsLabelDefaultShadow,
	"懒加载默认":  projectenums.ThemeSettingsLabelLazyDefault,
	"懒加载骨架屏": projectenums.ThemeSettingsLabelLazySkeleton,
	"过渡时长":   projectenums.ThemeSettingsLabelTransitionDuration,
	"缓动":     projectenums.ThemeSettingsLabelEasing,
	"默认入场":   projectenums.ThemeSettingsLabelEntrance,

	"默认":            projectenums.ThemeSettingsLabelOptDefault,
	"无":             projectenums.ThemeSettingsLabelOptNone,
	"小":             projectenums.ThemeSettingsLabelOptSmall,
	"中":             projectenums.ThemeSettingsLabelOptMedium,
	"大":             projectenums.ThemeSettingsLabelOptLarge,
	"特大":            projectenums.ThemeSettingsLabelOptXLarge,
	"直角":            projectenums.ThemeSettingsLabelOptRadiusNone,
	"胶囊":            projectenums.ThemeSettingsLabelOptRadiusPill,
	"实线":            projectenums.ThemeSettingsLabelOptBorderSolid,
	"虚线":            projectenums.ThemeSettingsLabelOptBorderDashed,
	"点线":            projectenums.ThemeSettingsLabelOptBorderDotted,
	"双线":            projectenums.ThemeSettingsLabelOptBorderDouble,
	"无边框":           projectenums.ThemeSettingsLabelOptBorderNone,
	"悬停时":           projectenums.ThemeSettingsLabelOptUnderlineHover,
	"始终":            projectenums.ThemeSettingsLabelOptUnderlineAlways,
	"开启":            projectenums.ThemeSettingsLabelOptOn,
	"关闭":            projectenums.ThemeSettingsLabelOptOff,
	"开启（推荐）":        projectenums.ThemeSettingsLabelOptOnRecommended,
	"常规":            projectenums.ThemeSettingsLabelOptWeightRegular,
	"中等":            projectenums.ThemeSettingsLabelOptWeightMedium,
	"半粗":            projectenums.ThemeSettingsLabelOptWeightSemiBold,
	"粗体":            projectenums.ThemeSettingsLabelOptWeightBold,
	"淡入":            projectenums.ThemeSettingsLabelOptFadeIn,
	"淡入·上":          projectenums.ThemeSettingsLabelOptFadeUp,
	"上滑":            projectenums.ThemeSettingsLabelOptSlideUp,
	"缩放":            projectenums.ThemeSettingsLabelOptZoomIn,
	"无（瞬时）":         projectenums.ThemeSettingsLabelOptDurationNone,
	"8px（推荐）":       projectenums.ThemeSettingsLabelOptRadius8Recommended,
	"10px（推荐）":      projectenums.ThemeSettingsLabelOptRadius10Recommended,
	"12px（推荐）":      projectenums.ThemeSettingsLabelOptRadius12Recommended,
	"16px（推荐）":      projectenums.ThemeSettingsLabelOptSize16Recommended,
	"20px（推荐）":      projectenums.ThemeSettingsLabelOptSize20Recommended,
	"32px（推荐）":      projectenums.ThemeSettingsLabelOptSize32Recommended,
	"200ms（推荐）":     projectenums.ThemeSettingsLabelOptDuration200Recommended,
	"1.4（紧凑）":       projectenums.ThemeSettingsLabelOptLineHeight14Tight,
	"1.6（常用）":       projectenums.ThemeSettingsLabelOptLineHeight16Common,
	"1.7（推荐）":       projectenums.ThemeSettingsLabelOptLineHeight17Recommended,
	"1.8（宽松）":       projectenums.ThemeSettingsLabelOptLineHeight18Loose,
	"系统默认（推荐）":      projectenums.ThemeSettingsLabelOptFontSystemRecommended,
	"默认（跟随主题）":      projectenums.ThemeSettingsLabelOptFontThemeDefault,
	"Inter / 现代无衬线": projectenums.ThemeSettingsLabelOptFontInter,
	"Georgia（衬线）":   projectenums.ThemeSettingsLabelOptFontGeorgia,
	"衬线体":           projectenums.ThemeSettingsLabelOptFontSerif,
	"等宽体":           projectenums.ThemeSettingsLabelOptFontMono,
	"中文无衬线":         projectenums.ThemeSettingsLabelOptFontChineseSans,

	"亮暗模式":         projectenums.ThemeSettingsLabelColorMode,
	"亮色":           projectenums.ThemeSettingsLabelModeLight,
	"暗色":           projectenums.ThemeSettingsLabelModeDark,
	"跟随系统":         projectenums.ThemeSettingsLabelModeAuto,
	"可切换":          projectenums.ThemeSettingsLabelModeToggle,
	"亮暗切换按钮":       projectenums.ThemeSettingsLabelMobThemeToggle,
	"显示":           projectenums.ThemeSettingsLabelOptOn,
	"自托管字体":        projectenums.ThemeSettingsLabelFonts,
	"字体名":          projectenums.ThemeSettingsLabelFontFam,
	"字体 .woff2 地址": projectenums.ThemeSettingsLabelFontUrl,
	"字形":           projectenums.ThemeSettingsLabelFontSty,
	"添加字体":         projectenums.ThemeSettingsLabelFontAdd,
	"移除":           projectenums.ThemeSettingsLabelFontDel,
	"登记说明":         projectenums.ThemeSettingsLabelFontsHint,
}

func themeContrastWarningsView(ts *builder.ThemeSettings) []projectdto.ThemeContrastWarningResp {
	warnings := builder.ThemeContrastWarnings(ts)
	if len(warnings) == 0 {
		return nil
	}
	out := make([]projectdto.ThemeContrastWarningResp, 0, len(warnings))
	for _, w := range warnings {
		out = append(out, projectdto.ThemeContrastWarningResp{Pair: w.Pair, Ratio: w.Ratio, Target: w.Target})
	}
	return out
}

func themeLabelFact(label string) (key, fallback string) {
	return themeLabelKeys[label], label
}

var themeFieldGroups = []themeFieldGroup{{Title: "颜色", Fields: []themeField{
	{Label: "主色", Path: "colors.primary", Name: "colors.primary", Kind: "color"},
	{Label: "次色", Path: "colors.secondary", Name: "colors.secondary", Kind: "color"},
	{Label: "点缀色", Path: "colors.accent", Name: "colors.accent", Kind: "color"},
	{Label: "成功色", Path: "colors.success", Name: "colors.success", Kind: "color"},
	{Label: "警告色", Path: "colors.warning", Name: "colors.warning", Kind: "color"},
	{Label: "危险色", Path: "colors.danger", Name: "colors.danger", Kind: "color"},
	{Label: "正文色", Path: "colors.text", Name: "colors.text", Kind: "color"},
	{Label: "标题色", Path: "colors.heading", Name: "colors.heading", Kind: "color"},
	{Label: "页面背景", Path: "colors.background", Name: "colors.background", Kind: "color"},
	{Label: "卡片底色", Path: "colors.surface", Name: "colors.surface", Kind: "color"},
	{Label: "边框色", Path: "colors.border", Name: "colors.border", Kind: "color"},
}},
	{Title: "排版 · 标题", Fields: []themeField{
		{Label: "颜色", Path: "typography.heading.color", Name: "typography.heading.color", Kind: "color"},
		{Label: "字重", Path: "typography.heading.fontWeight", Name: "typography.heading.weight", Kind: "select",
			Options: weightOptions()},
		{Label: "基准字号", Path: "typography.heading.fontSize", Name: "typography.heading.size", Kind: "select",
			Options: optionsOf("", "默认", "20px", "20px", "24px", "24px", "28px", "28px", "32px", "32px（推荐）", "36px", "36px", "40px", "40px", "48px", "48px", "56px", "56px")},
		{Label: "标题下间距", Path: "typography.heading.spacing", Name: "typography.heading.spacing", Kind: "select",
			Options: optionsOf("", "默认", "0px", "0", "4px", "4px", "8px", "8px", "12px", "12px（推荐）", "16px", "16px", "24px", "24px", "32px", "32px")},
		{Label: "字体", Path: "typography.heading.fontFamily", Name: "typography.heading.font", Kind: "datalist",
			Options: fontOptions()},
	}},
	{Title: "排版 · 正文", Fields: []themeField{
		{Label: "颜色", Path: "typography.body.color", Name: "typography.body.color", Kind: "color"},
		{Label: "字号", Path: "typography.body.fontSize", Name: "typography.body.size", Kind: "select",
			Options: optionsOf("", "默认", "14px", "14px", "15px", "15px", "16px", "16px（推荐）", "17px", "17px", "18px", "18px", "20px", "20px")},
		{Label: "行高", Path: "typography.body.lineHeight", Name: "typography.body.line", Kind: "select",
			Options: optionsOf("", "默认", "1.4", "1.4（紧凑）", "1.5", "1.5", "1.6", "1.6（常用）", "1.7", "1.7（推荐）", "1.8", "1.8（宽松）", "2", "2.0")},
		{Label: "字体", Path: "typography.body.fontFamily", Name: "typography.body.font", Kind: "datalist",
			Options: fontOptions()},
	}},
	{Title: "排版 · 链接", Fields: []themeField{
		{Label: "颜色", Path: "typography.link.color", Name: "typography.link.color", Kind: "color"},
		{Label: "悬停色", Path: "typography.link.hoverColor", Name: "typography.link.hover", Kind: "color"},
		{Label: "下划线", Path: "typography.link.underline", Name: "typography.link.underline", Kind: "select",
			Options: optionsOf("", "默认", "none", "无", "hover", "悬停时", "always", "始终")},
	}},
	{Title: "按钮", Fields: []themeField{
		{Label: "背景", Path: "button.background", Name: "button.background", Kind: "color"},
		{Label: "文字色", Path: "button.color", Name: "button.color", Kind: "color"},
		{Label: "圆角", Path: "button.radius", Name: "button.radius", Kind: "select",
			Options: optionsOf("", "默认", "0", "直角", "4px", "4px", "6px", "6px", "8px", "8px（推荐）", "12px", "12px", "16px", "16px", "999px", "胶囊")},
		{Label: "字重", Path: "button.fontWeight", Name: "button.weight", Kind: "select", Options: weightOptions()},
		{Label: "纵向内边距", Path: "button.paddingY", Name: "button.py", Kind: "select",
			Options: optionsOf("", "默认", "6px", "6px", "8px", "8px", "10px", "10px（推荐）", "12px", "12px", "14px", "14px", "16px", "16px")},
		{Label: "横向内边距", Path: "button.paddingX", Name: "button.px", Kind: "select",
			Options: optionsOf("", "默认", "12px", "12px", "16px", "16px", "20px", "20px（推荐）", "24px", "24px", "28px", "28px", "32px", "32px")},
		{Label: "悬停背景", Path: "button.hoverBackground", Name: "button.hoverBg", Kind: "color"},
		{Label: "悬停文字色", Path: "button.hoverColor", Name: "button.hoverColor", Kind: "color"},
		{Label: "边框宽", Path: "button.borderWidth", Name: "button.borderWidth", Kind: "select",
			Options: optionsOf("", "默认", "0", "无边框", "1px", "1px", "2px", "2px", "3px", "3px", "4px", "4px")},
		{Label: "边框色", Path: "button.borderColor", Name: "button.borderColor", Kind: "color"},
		{Label: "边框样式", Path: "button.borderStyle", Name: "button.borderStyle", Kind: "select",
			Options: optionsOf("", "默认", "solid", "实线", "dashed", "虚线", "dotted", "点线", "double", "双线")},
		{Label: "阴影", Path: "button.shadow", Name: "button.shadow", Kind: "select",
			Options: optionsOf("", "无", "sm", "小", "md", "中", "lg", "大", "xl", "特大")},
	}},
	{Title: "表面", Fields: []themeField{
		{Label: "全局圆角", Path: "surface.radius", Name: "surface.radius", Kind: "select",
			Options: optionsOf("", "默认", "0", "直角", "6px", "6px", "8px", "8px", "10px", "10px（推荐）", "12px", "12px", "16px", "16px")},
		{Label: "边框宽", Path: "surface.borderWidth", Name: "surface.borderWidth", Kind: "select",
			Options: optionsOf("", "默认", "0", "无边框", "1px", "1px", "2px", "2px", "3px", "3px")},
		{Label: "边框色", Path: "surface.borderColor", Name: "surface.borderColor", Kind: "color"},
		{Label: "默认阴影", Path: "surface.shadow", Name: "surface.shadow", Kind: "select",
			Options: optionsOf("", "无", "sm", "小", "md", "中", "lg", "大", "xl", "特大")},
	}},
	{Title: "图片", Fields: []themeField{

		{Label: "懒加载默认", Path: "images.lazyLoad", Name: "images.lazyLoad", Kind: "select",
			Options: optionsOf("on", "开启（推荐）", "off", "关闭")},

		{Label: "懒加载骨架屏", Path: "images.skeleton", Name: "images.skeleton", Kind: "select",
			Options: optionsOf("false", "关闭", "true", "开启")},
	}},
	{Title: "动效", Fields: []themeField{
		{Label: "过渡时长", Path: "motion.transitionDuration", Name: "motion.duration", Kind: "select",
			Options: optionsOf("", "默认", "0ms", "无（瞬时）", "100ms", "100ms", "150ms", "150ms", "200ms", "200ms（推荐）", "300ms", "300ms", "500ms", "500ms")},
		{Label: "缓动", Path: "motion.easing", Name: "motion.easing", Kind: "select",
			Options: optionsOf("", "默认", "ease", "Ease", "ease-out", "Ease Out", "linear", "Linear")},
		{Label: "默认入场", Path: "motion.defaultEntrance", Name: "motion.entrance", Kind: "select",
			Options: optionsOf("", "无", "fade-in", "淡入", "fade-in-up", "淡入·上", "slide-in-up", "上滑", "zoom-in", "缩放")},
		{Label: "跨页转场", Path: "motion.viewTransitionStyle", Name: "motion.viewTransitionStyle", Kind: "select",
			Options: optionsOf("", "关闭", "fade", "默认淡入", "wipe-left", "幕布横扫", "clip-reveal", "裁切揭开", "scale-fade", "缩放淡入")},
	}},
	{Title: "移动端底部栏", Fields: []themeField{
		{Label: "显示断点", Path: "mobileToolbar.enabled", Name: "mobileToolbar.enabled", Kind: "select",
			Options: optionsOf("", "关闭（不显示）", "mobile", "开启 · 仅手机 (≤767px)", "tablet", "开启 · 手机与平板 (≤1024px)", "off", "关闭")},
		{Label: "下滑自动隐藏", Path: "mobileToolbar.autoHide", Name: "mobileToolbar.autoHide", Kind: "select",
			Options: optionsOf("", "开启 · 下滑隐藏（默认）", "on", "开启 · 下滑隐藏，上滑恢复", "off", "关闭 · 始终固定在底部")},
		{Label: "显示文字标签", Path: "mobileToolbar.showLabels", Name: "mobileToolbar.showLabels", Kind: "select",
			Options: optionsOf("", "显示（默认）", "on", "显示标签", "off", "仅图标")},
		{Label: "底栏配色", Path: "mobileToolbar.scheme", Name: "mobileToolbar.scheme", Kind: "select",
			Options: optionsOf("", "浅色（跟随表面）", "light", "浅色表面", "dark", "深色底栏")},
		{Label: "亮暗切换按钮", Path: "mobileToolbar.themeToggle", Name: "mobileToolbar.themeToggle", Kind: "select",
			Options: optionsOf("", "关闭", "on", "显示", "off", "关闭")},
	}},
}

func fontOptions() []panelOption {
	return optionsOf(
		"", "默认（跟随主题）",
		"system-ui, -apple-system, Segoe UI, Roboto, Helvetica, Arial, sans-serif", "系统默认（推荐）",
		"Georgia, serif", "Georgia（衬线）",
		"ui-serif, Georgia, Times New Roman, serif", "衬线体",
		"ui-monospace, SFMono-Regular, Menlo, monospace", "等宽体",
		"PingFang SC, Microsoft YaHei, Noto Sans SC, sans-serif", "中文无衬线",
	)
}

func weightOptions() []panelOption {
	return optionsOf("", "默认", "400", "常规", "500", "中等", "600", "半粗", "700", "粗体")
}

func optionsOf(pairs ...string) []panelOption {
	out := make([]panelOption, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, panelOption{Value: pairs[i], Label: pairs[i+1]})
	}
	return out
}

func buildThemeGroups(settings map[string]any) []projectdto.ThemeFieldGroupResp {
	groups := make([]projectdto.ThemeFieldGroupResp, 0, len(themeFieldGroups))
	for _, g := range themeFieldGroups {
		titleKey, titleFallback := themeLabelFact(g.Title)
		view := projectdto.ThemeFieldGroupResp{
			TitleKey: titleKey, TitleFallback: titleFallback,
			Fields: make([]projectdto.ThemeFieldResp, 0, len(g.Fields)),
		}
		for _, f := range g.Fields {
			value := propString(settings, f.Path)
			labelKey, labelFallback := themeLabelFact(f.Label)
			item := projectdto.ThemeFieldResp{
				LabelKey: labelKey, LabelFallback: labelFallback,
				Path: f.Path, Name: f.Name, Kind: f.Kind, Value: value,
			}
			for _, o := range f.Options {
				optionKey, optionFallback := themeLabelFact(o.Label)
				item.Options = append(item.Options, projectdto.PanelOptionResp{
					Value: o.Value, LabelKey: optionKey, LabelFallback: optionFallback,
					Selected: o.Value == value,
				})
			}
			view.Fields = append(view.Fields, item)
		}
		groups = append(groups, view)
	}
	return groups
}

func propString(obj map[string]any, path string) string {
	var cur any = obj
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[seg]
		if !ok {
			return ""
		}
	}
	s, _ := cur.(string)
	return s
}

// ThemeSettingsPageTemplate 是主题设置页的模板。
const ThemeSettingsPageTemplate = "admin/project/theme_settings"

const themeSettingsSavedTextFallback = "主题设置已保存，该主题下页面已标记待重建 —— 重新构建后新样式才会出现在访问面。"

const themeSettingsFieldInvalidFallback = "这个值不合法：只能填颜色（#3d444f）、尺寸（16px）这类 CSS 值。"

// themeSettingsData 是主题设置页的渲染适配器：视图字段在 dto，
// 这里只补 pkg/view.Result 要求的状态与 no-store 语义。
type themeSettingsData struct {
	*projectdto.ThemeSettingsPageResp
}

// PageStatus 让失败重渲带上真实业务状态码（pkg/view.Result）。
// 校验失败是受控 4xx；内部错误（落库/序列化失败）仍报 500。
func (d *themeSettingsData) PageStatus() int { return d.Status }

// PageNoStore 让失败的设置页不被缓存：同一个 URL 下一次可能已是成功重渲。
func (d *themeSettingsData) PageNoStore() bool { return d.Status >= 400 }

type themeSettingsJSON struct {
	builder.ThemeSettings

	HeaderTemplateID string            `json:"headerTemplateId,omitempty"`
	FooterTemplateID string            `json:"footerTemplateId,omitempty"`
	SlotTemplates    map[string]string `json:"slotTemplates,omitempty"`
}

func (h *themeAdminHandle) ThemeSettings(c *web.Ctx) {
	query, err := binding.ParseQuery[projectdto.ThemeSettingsQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	themeID := strings.TrimSpace(query.ID)
	if themeID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	data := h.loadThemeSettings(c, themeID)
	if data == nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNotFound, "主题不存在"))
		return
	}
	pageview.RenderPage(c, ThemeSettingsPageTemplate, data)
}

func (h *themeAdminHandle) loadThemeSettings(c *web.Ctx, themeID string) *themeSettingsData {
	ctx := c.Request().Context()
	theme, err := h.projects.GetTheme(ctx, themeID)
	if err != nil || theme == nil {
		return nil
	}
	data := &themeSettingsData{ThemeSettingsPageResp: &projectdto.ThemeSettingsPageResp{
		ThemeID: theme.ID, ThemeName: theme.Name, ProjectID: theme.ProjectID,
	}}

	ts, perr := builder.ParseThemeSettings(theme.Settings)
	if perr != nil {
		logger.Scene("page").With("theme_id", themeID).Error(perr, "解析主题设置 JSON 失败")
	} else {
		data.PColor = ts.Colors.Primary
		data.TColor = ts.Colors.Text
		data.BgColor = ts.Colors.Background
		data.SColor = ts.Colors.Surface
		data.BdColor = ts.Colors.Border
		data.FontFamily = ts.Typography.Body.FontFamily
		data.ContrastWarnings = themeContrastWarningsView(ts)
		if b, err := json.Marshal(ts); err == nil {
			data.ThemeSettingsJSON = string(b)
		}
	}

	var s themeSettingsJSON
	if len(theme.Settings) > 0 {
		if err := json.Unmarshal(theme.Settings, &s); err != nil {
			logger.Scene("page").With("theme_id", themeID).Error(err, "解析主题结构绑定 JSON 失败")
		}
	}
	data.HeaderTemplateID = s.HeaderTemplateID
	data.FooterTemplateID = s.FooterTemplateID
	data.SlotTemplates = s.SlotTemplates
	data.AnnouncementTemplateID = s.SlotTemplates["announcement"]
	data.PopupTemplateID = s.SlotTemplates["popup"]

	if opts, oerr := h.projects.StructureTemplateOptions(ctx, theme.ProjectID); oerr != nil {
		logger.Scene("theme").With("theme_id", themeID).Error(oerr, "读取结构模板候选失败（下拉候选为空，页面其余部分照常）")
	} else {
		for _, o := range opts {
			view := projectdto.StructureTemplateOptionResp{ID: o.ID, Name: o.Name}
			if o.IsDefault {
				view.SuffixKey = projectenums.ThemeSettingsStructureCurrent
				view.SuffixFallback = "（当前生效）"
			}
			switch o.EntityType {
			case "footer":
				view.Selected = o.ID == data.FooterTemplateID
				data.FooterTemplateOptions = append(data.FooterTemplateOptions, view)
			case "announcement":
				view.Selected = o.ID == data.AnnouncementTemplateID
				data.AnnouncementTemplateOptions = append(data.AnnouncementTemplateOptions, view)
			case "popup":
				view.Selected = o.ID == data.PopupTemplateID
				data.PopupTemplateOptions = append(data.PopupTemplateOptions, view)
			case "header":
				view.Selected = o.ID == data.HeaderTemplateID
				data.HeaderTemplateOptions = append(data.HeaderTemplateOptions, view)
			}
		}
	}

	var rawSettings map[string]any
	if len(theme.Settings) > 0 {
		_ = json.Unmarshal(theme.Settings, &rawSettings)
	}
	data.Groups = buildThemeGroups(rawSettings)
	data.MobileToolbarBuiltins = buildMobileToolbarBuiltins(ts.MobileToolbar.Items)
	data.MobileToolbarCustom = buildMobileToolbarCustom(ts.MobileToolbar.Custom)
	data.MobileToolbarIconOptions = buildMobileToolbarIconOptions()
	data.CustomFonts = buildThemeCustomFonts(ts.Typography.CustomFonts)
	return data
}

func mobileToolbarBuiltinFact(key, fallback string) (string, string) {
	switch key {
	case "home":
		return projectenums.ThemeSettingsLabelMobOptHome, fallback
	case "shop":
		return projectenums.ThemeSettingsLabelMobOptShop, fallback
	case "cart":
		return projectenums.ThemeSettingsLabelMobOptCart, fallback
	case "account":
		return projectenums.ThemeSettingsLabelMobOptAccount, fallback
	case "articles":
		return projectenums.ThemeSettingsLabelMobOptArticles, fallback
	case "orders":
		return projectenums.ThemeSettingsLabelMobOptOrders, fallback
	case "search":
		return projectenums.ThemeSettingsLabelMobOptSearch, fallback
	default:
		return "", fallback
	}
}

func buildMobileToolbarBuiltins(itemsRaw string) []projectdto.MobileToolbarBuiltinOptionResp {
	checkedSet := make(map[string]bool)
	for _, k := range builder.MobileToolbarItemKeys(itemsRaw) {
		checkedSet[k] = true
	}
	defs := builder.MobileToolbarBuiltins()
	out := make([]projectdto.MobileToolbarBuiltinOptionResp, 0, len(defs))
	for _, d := range defs {
		lblKey, lblFallback := mobileToolbarBuiltinFact(d.Key, d.Fallback)
		out = append(out, projectdto.MobileToolbarBuiltinOptionResp{
			Key:           d.Key,
			Path:          d.Path,
			LabelKey:      lblKey,
			LabelFallback: lblFallback,
			DefaultOn:     d.DefaultOn,
			Checked:       checkedSet[d.Key],
		})
	}
	return out
}

func buildMobileToolbarCustom(custom []builder.ThemeMobileToolbarItem) []projectdto.MobileToolbarCustomItemResp {
	if len(custom) == 0 {
		return nil
	}
	out := make([]projectdto.MobileToolbarCustomItemResp, 0, len(custom))
	for _, it := range custom {
		out = append(out, projectdto.MobileToolbarCustomItemResp{
			Label: it.Label,
			URL:   it.URL,
			Icon:  it.Icon,
		})
	}
	return out
}

func mobileToolbarIconFact(name string) (string, string) {
	switch name {
	case "star":
		return projectenums.ThemeSettingsLabelMobIcoStar, "星标 (star)"
	case "sparkles":
		return projectenums.ThemeSettingsLabelMobIcoSpark, "精选 (sparkles)"
	case "tag":
		return projectenums.ThemeSettingsLabelMobIcoTag, "促销标签 (tag)"
	case "gift":
		return projectenums.ThemeSettingsLabelMobIcoGift, "礼遇 (gift)"
	case "message-circle":
		return projectenums.ThemeSettingsLabelMobIcoChat, "客服消息 (message-circle)"
	case "phone":
		return projectenums.ThemeSettingsLabelMobIcoPhone, "电话 (phone)"
	case "compass":
		return projectenums.ThemeSettingsLabelMobIcoComp, "探索 (compass)"
	case "flame":
		return projectenums.ThemeSettingsLabelMobIcoFlame, "热门 (flame)"
	case "heart":
		return projectenums.ThemeSettingsLabelMobIcoHeart, "收藏 (heart)"
	case "bookmark":
		return projectenums.ThemeSettingsLabelMobIcoMark, "书签 (bookmark)"
	case "link":
		return projectenums.ThemeSettingsLabelMobIcoLink, "链接 (link)"
	case "globe":
		return projectenums.ThemeSettingsLabelMobIcoGlobe, "官网 (globe)"
	case "shield-check":
		return projectenums.ThemeSettingsLabelMobIcoShield, "保障 (shield-check)"
	case "truck":
		return projectenums.ThemeSettingsLabelMobIcoTruck, "物流 (truck)"
	default:
		return "", name
	}
}

func buildMobileToolbarIconOptions() []projectdto.MobileToolbarIconOptionResp {
	icons := builder.MobileToolbarCustomIcons()
	out := make([]projectdto.MobileToolbarIconOptionResp, 0, len(icons))
	for _, name := range icons {
		k, fb := mobileToolbarIconFact(name)
		out = append(out, projectdto.MobileToolbarIconOptionResp{
			Value:         name,
			LabelKey:      k,
			LabelFallback: fb,
		})
	}
	return out
}

func (h *themeAdminHandle) SaveThemeSettings(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemeSettingsFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	id := strings.TrimSpace(form.ID)
	settings, err := projectservice.SaveThemeForm(c.Request().Context(), h.projects, id, form)
	if err != nil {
		h.renderThemeSaveFailure(c, id, settings, err)
		return
	}
	h.renderThemeSaveResult(c, h.refreshThemePages(c, id, settings))
}

func (h *themeAdminHandle) renderThemeSaveFailure(c *web.Ctx, id string, settings json.RawMessage, err error) {
	if id == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"))
		return
	}
	data := h.loadThemeSettings(c, id)
	if data == nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNotFound, "主题不存在"))
		return
	}
	var invalid *projectservice.InvalidThemeForm
	switch {
	case errors.Is(err, projectservice.ErrThemeSlotMismatch):
		themeSettingsFailPage(c, data, http.StatusBadRequest,
			projectErrMsg(c, "theme", projectenums.MsgThemeSettingsInvalid, err), nil, nil)
	case errors.As(err, &invalid):
		logger.Scene("theme").With("theme_id", id).Error(err, "主题设置校验失败")
		themeSettingsFailPage(c, data, http.StatusBadRequest,
			projectMsgOf(projectenums.MsgThemeSettingsInvalid, "主题设置不合法"), invalid.Err, settings)
	default:
		themeSettingsFailPage(c, data, http.StatusInternalServerError,
			projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err), nil, settings)
	}
}

func (h *themeAdminHandle) renderThemeSaveResult(c *web.Ctx, refreshStatus int) {
	if refreshStatus != 0 {
		projectJump(c, false, projectMsgOf(projectenums.MsgThemeSettingsRefreshFailed,
			"主题设置已保存，但整站页面刷新失败 —— 稍后在页面列表里重建即可，不必重填。"))
		return
	}
	projectJump(c, true, themeSettingsSavedMsg)
}

// themeSettingsFailPage 是保存失败的唯一出口，按**发起方**给两种受控响应：
//
//   - HTMX 请求（工作台全局面板）：4xx + 共享失败片段，写基座把它写进宿主状态行，
//     正在编辑的字段不替换（输入保留由基座保证）；
//   - 普通表单提交（后台主题设置页）：4xx + 就地重渲整页，带回全部已填值与字段级错误。
//
// 以前这里无条件重渲整页且不给状态码：HTMX 拿到整页 HTML 被判非法响应，
// 非 HTMX 拿到 200 的「失败页」，两边都不是「受控 4xx + 保留输入」。
func themeSettingsFailPage(c *web.Ctx, data *themeSettingsData, status int, msg facing.Msg, fieldErr error, echoSettings json.RawMessage) {
	if reqparams.IsHXRequest(c) {
		pageview.FailStatus(c, status, "project", facing.NewMessage(msg.Key, msg.Fallback))
		return
	}
	data.Err = msg
	data.Status = status
	if len(echoSettings) > 0 {
		data.ThemeSettingsJSON = string(echoSettings)
		if ts, perr := builder.ParseThemeSettings(echoSettings); perr == nil {
			data.ContrastWarnings = themeContrastWarningsView(ts)
		}
	}
	themeSettingsEchoForm(c, data)
	if name, _, _ := themeSettingsInvalidField(data.Groups, fieldErr); name != "" {
		themeSettingsMarkInvalid(data.Groups, name,
			facing.Msg{Key: projectenums.ThemeSettingsErrFieldInvalid, Fallback: themeSettingsFieldInvalidFallback})
	}
	pageview.RenderPage(c, ThemeSettingsPageTemplate, data)
}

// themeSettingsEchoForm 是保存失败后的就地回显：它只决定页面上显示什么，
// 不参与落库，因此仍按原始表单区分「键缺失」与「提交了空串」（前者保留库里值）。
func themeSettingsEchoForm(c *web.Ctx, data *themeSettingsData) {
	_ = c.Request().ParseForm()
	values := c.Request().PostForm
	data.Groups = themeSettingsEchoGroups(values, data.Groups)
	// 回显只决定页面显示、不落库：values.Get 对缺失返回空串，与本函数只用值归并的语义一致。
	sentinel := values.Get("structureTemplateFields")
	data.HeaderTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("headerTemplateId"), data.HeaderTemplateID)
	data.FooterTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("footerTemplateId"), data.FooterTemplateID)
	data.AnnouncementTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("announcementTemplateId"), data.AnnouncementTemplateID)
	data.PopupTemplateID = projectservice.StructureTemplateFormValue(sentinel, values.Get("popupTemplateId"), data.PopupTemplateID)
	themeSettingsMarkTemplateSelected(data.HeaderTemplateOptions, data.HeaderTemplateID)
	themeSettingsMarkTemplateSelected(data.FooterTemplateOptions, data.FooterTemplateID)
	themeSettingsMarkTemplateSelected(data.AnnouncementTemplateOptions, data.AnnouncementTemplateID)
	themeSettingsMarkTemplateSelected(data.PopupTemplateOptions, data.PopupTemplateID)
	// 回显只按原始表单读静态平行数组；配不上时不改显示值（不制造假回显）。
	if slots, err := echoThemeSlotTemplates(values); err == nil && slots != nil {
		data.SlotTemplates = slots
	}
	for slot, val := range map[string]string{
		"announcement": data.AnnouncementTemplateID,
		"popup":        data.PopupTemplateID,
	} {
		if val != "" {
			if data.SlotTemplates == nil {
				data.SlotTemplates = map[string]string{}
			}
			data.SlotTemplates[slot] = val
		} else if strings.TrimSpace(sentinel) == "1" {
			delete(data.SlotTemplates, slot)
		}
	}
	if strings.TrimSpace(values.Get("mobileToolbarFields")) == "1" {
		checked := make(map[string]bool)
		for _, k := range values["mobileToolbarBuiltin"] {
			if trimmed := strings.TrimSpace(k); trimmed != "" {
				checked[trimmed] = true
			}
		}
		for i := range data.MobileToolbarBuiltins {
			data.MobileToolbarBuiltins[i].Checked = checked[data.MobileToolbarBuiltins[i].Key]
		}
		if items, err := projectservice.MobileToolbarCustomFormValues(
			values["mobileToolbarCustomLabel"],
			values["mobileToolbarCustomURL"],
			values["mobileToolbarCustomIcon"],
		); err == nil {
			data.MobileToolbarCustom = buildMobileToolbarCustom(items)
		}
	}
}

func themeSettingsEchoGroups(form url.Values, groups []projectdto.ThemeFieldGroupResp) []projectdto.ThemeFieldGroupResp {
	for gi := range groups {
		for fi := range groups[gi].Fields {
			f := &groups[gi].Fields[fi]
			values, ok := form[f.Name]
			if !ok || len(values) == 0 {
				continue
			}
			f.Value = values[0]
			for oi := range f.Options {
				f.Options[oi].Selected = f.Options[oi].Value == f.Value
			}
		}
	}
	return groups
}

func themeSettingsMarkTemplateSelected(options []projectdto.StructureTemplateOptionResp, current string) {
	for i := range options {
		options[i].Selected = options[i].ID == current
	}
}

func themeSettingsInvalidField(groups []projectdto.ThemeFieldGroupResp, err error) (name, label, value string) {
	if err == nil {
		return "", "", ""
	}
	bad, ok := themeSettingsQuotedValue(err.Error())
	if !ok {
		return "", "", ""
	}
	for _, g := range groups {
		for _, f := range g.Fields {

			if f.Value == bad || strings.TrimSpace(f.Value) == bad {
				return f.Name, f.LabelFallback, bad
			}
		}
	}
	return "", "", bad
}

func themeSettingsQuotedValue(msg string) (string, bool) {
	i := strings.LastIndex(msg, `: "`)
	if i < 0 || !strings.HasSuffix(msg, `"`) || len(msg)-i < 4 {
		return "", false
	}
	v, err := strconv.Unquote(msg[i+2:])
	if err != nil {
		return "", false
	}
	return v, true
}

func themeSettingsMarkInvalid(groups []projectdto.ThemeFieldGroupResp, name string, msg facing.Msg) {
	if name == "" {
		return
	}
	for gi := range groups {
		for fi := range groups[gi].Fields {
			if groups[gi].Fields[fi].Name == name {
				groups[gi].Fields[fi].Invalid = true
				groups[gi].Fields[fi].ErrorKey = msg.Key
				groups[gi].Fields[fi].ErrorFallback = msg.Fallback
				return
			}
		}
	}
}

// echoThemeSlotTemplates 从原始表单读静态平行数组，供保存失败后的就地回显。
func echoThemeSlotTemplates(values url.Values) (map[string]string, error) {
	slots, ids := values["slotTemplateSlot"], values["slotTemplateID"]
	if len(slots) == 0 && len(ids) == 0 {
		return nil, nil
	}
	if len(slots) != len(ids) {
		return nil, projectservice.ErrThemeSlotMismatch
	}
	out := make(map[string]string, len(slots))
	for i, raw := range slots {
		slot := strings.TrimSpace(raw)
		if !projectservice.ValidThemeSlotName(slot) {
			return nil, projectservice.ErrThemeSlotMismatch
		}
		out[slot] = strings.TrimSpace(ids[i])
	}
	return out, nil
}

func buildThemeCustomFonts(fonts []builder.ThemeCustomFont) []projectdto.ThemeCustomFontResp {
	out := make([]projectdto.ThemeCustomFontResp, 0, len(fonts))
	for _, f := range fonts {
		out = append(out, projectdto.ThemeCustomFontResp{Family: f.Family, URL: f.URL, Weight: f.Weight, Style: f.Style})
	}
	return out
}
