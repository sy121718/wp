package projecthttp

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/reqparams"
	pageview "go_wp/pkg/view"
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

	"颜色":      projectenums.ThemeSettingsLabelColors,
	"排版 · 标题": projectenums.ThemeSettingsLabelTypographyHeading,
	"排版 · 正文": projectenums.ThemeSettingsLabelTypographyBody,
	"排版 · 链接": projectenums.ThemeSettingsLabelTypographyLink,
	"按钮":      projectenums.ThemeSettingsLabelButton,
	"表面":      projectenums.ThemeSettingsLabelSurface,
	"图片":      projectenums.ThemeSettingsLabelImages,
	"动效":      projectenums.ThemeSettingsLabelMotion,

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
}

func fontOptions() []panelOption {
	return optionsOf(
		"", "默认（跟随主题）",
		"system-ui, -apple-system, Segoe UI, Roboto, Helvetica, Arial, sans-serif", "系统默认（推荐）",
		"Inter, system-ui, sans-serif", "Inter / 现代无衬线",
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

const (
	themeSettingsMsgTitle = "MsgThemeSettingsTitle"
)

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

func (h *themeAdminHandle) ThemeSettings(c *gin.Context) {
	query, err := binding.ParseQuery[projectdto.ThemeSettingsQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	themeID := strings.TrimSpace(query.ID)
	if themeID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"),
			themesBack(c), themesBackMsg)
		return
	}
	data := h.loadThemeSettings(c, themeID)
	if data == nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNotFound, "主题不存在"),
			themesBack(c), themesBackMsg)
		return
	}
	pageview.RenderPage(c, ThemeSettingsPageTemplate, data)
}

func (h *themeAdminHandle) loadThemeSettings(c *gin.Context, themeID string) *themeSettingsData {
	ctx := c.Request.Context()
	theme, err := h.projects.GetTheme(ctx, themeID)
	if err != nil || theme == nil {
		return nil
	}
	data := &themeSettingsData{ThemeSettingsPageResp: &projectdto.ThemeSettingsPageResp{
		Title: themeSettingsMsgTitle, ThemeID: theme.ID, ThemeName: theme.Name, ProjectID: theme.ProjectID,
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
	return data
}

func (h *themeAdminHandle) SaveThemeSettings(c *gin.Context) {
	// 主表单绑定成显式 DTO：点号键逐字映射（gin 的 form tag 按字面匹配，不折嵌套路径）。
	// 普通 urlencoded 表单走 binding.ParseForm（只读 body），失败不写响应，仍由本域页面出口给 400。
	form, err := binding.ParseForm[projectdto.ThemeSettingsFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	themeID := strings.TrimSpace(form.ID)

	if themeID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeIDRequired, "缺少主题 id"),
			themesBack(c), themesBackMsg)
		return
	}
	data := h.loadThemeSettings(c, themeID)
	if data == nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrThemeNotFound, "主题不存在"),
			themesBack(c), themesBackMsg)
		return
	}

	back := themeSettingsBack(c)

	slotTemplates, slotErr := themeSlotTemplateFormValues(form, data.SlotTemplates)
	if slotErr != nil {
		themeSettingsFailPage(c, data, http.StatusBadRequest,
			projectErrMsg(c, "theme", projectenums.MsgThemeSettingsInvalid, slotErr), nil, nil)
		return
	}
	slotTemplates = applyThemeStructureSlots(slotTemplates, form, data)

	settingsJSON, err := json.Marshal(themeSettingsJSON{
		ThemeSettings: themeSettingsFromForm(form),

		// 结构模板键的「哨兵 + 空串 = 主动解绑」语义保留在原归并函数里，只把读取值换成 DTO 字段。
		HeaderTemplateID: structureTemplateFormValue(form.StructureTemplateFields, form.HeaderTemplateID, data.HeaderTemplateID),
		FooterTemplateID: structureTemplateFormValue(form.StructureTemplateFields, form.FooterTemplateID, data.FooterTemplateID),
		SlotTemplates:    slotTemplates,
	})
	if err != nil {

		themeSettingsFailPage(c, data, http.StatusInternalServerError,
			projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err), nil, nil)
		return
	}

	if _, verr := builder.ParseThemeSettings(settingsJSON); verr != nil {

		logger.Scene("theme").With("theme_id", themeID).Error(verr, "主题设置校验失败")
		themeSettingsFailPage(c, data, http.StatusBadRequest,
			projectMsgOf(projectenums.MsgThemeSettingsInvalid, "主题设置不合法"), verr, settingsJSON)
		return
	}
	if _, err := h.projects.UpdateTheme(c.Request.Context(), &projectcontract.ThemeUpdateReq{
		ID: themeID, Name: data.ThemeName, Settings: settingsJSON,
	}); err != nil {
		themeSettingsFailPage(c, data, http.StatusInternalServerError,
			projectErrMsg(c, "theme", projectenums.ErrThemeInternal, err), nil, settingsJSON)
		return
	}

	if code := h.refreshThemePages(c, themeID, settingsJSON); code != 0 {

		projectJump(c, false, projectMsgOf(projectenums.MsgThemeSettingsRefreshFailed,
			"主题设置已保存，但整站页面刷新失败 —— 稍后在页面列表里重建即可，不必重填。"),
			back, themeSettingsBackMsg)
		return
	}

	projectJump(c, true, themeSettingsSavedMsg, back, themeSettingsBackMsg)
}

// themeSettingsFromForm 保留主题设置表单的字段归一规则。
func themeSettingsFromForm(form *projectdto.ThemeSettingsFormReq) builder.ThemeSettings {
	return builder.ThemeSettings{

		Images: builder.ThemeImages{
			LazyLoad: strings.TrimSpace(form.ImagesLazyLoad),
			Skeleton: strings.TrimSpace(form.ImagesSkeleton) == "true",
		},
		Colors: builder.ThemeColors{
			Primary:    strings.TrimSpace(form.ColorPrimary),
			Secondary:  strings.TrimSpace(form.ColorSecondary),
			Accent:     strings.TrimSpace(form.ColorAccent),
			Success:    strings.TrimSpace(form.ColorSuccess),
			Warning:    strings.TrimSpace(form.ColorWarning),
			Danger:     strings.TrimSpace(form.ColorDanger),
			Text:       strings.TrimSpace(form.ColorText),
			Heading:    strings.TrimSpace(form.ColorHeading),
			Background: strings.TrimSpace(form.ColorBackground),
			Surface:    strings.TrimSpace(form.ColorSurface),
			Border:     strings.TrimSpace(form.ColorBorder),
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
		},
		Button: themeButtonFromForm(form),
		Surface: builder.ThemeSurface{
			Radius:      strings.TrimSpace(form.SurfaceRadius),
			BorderWidth: strings.TrimSpace(form.SurfaceBorderWidth),
			BorderColor: strings.TrimSpace(form.SurfaceBorderColor),
			Shadow:      strings.TrimSpace(form.SurfaceShadow),
		},
		Motion: builder.ThemeMotion{
			TransitionDuration:  strings.TrimSpace(form.MotionTransitionDuration),
			Easing:              strings.TrimSpace(form.MotionEasing),
			DefaultEntrance:     strings.TrimSpace(form.MotionDefaultEntrance),
			ViewTransitionStyle: strings.TrimSpace(form.MotionViewTransitionStyle),
			ViewTransitions:     strings.TrimSpace(form.MotionViewTransitionStyle) != "" && strings.TrimSpace(form.MotionViewTransitionStyle) != "off",
		},
	}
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

func applyThemeStructureSlots(slots map[string]string, form *projectdto.ThemeSettingsFormReq, data *themeSettingsData) map[string]string {
	slots = applyNamedSlotTemplate(slots, "announcement", form.StructureTemplateFields, form.AnnouncementTemplateID, data.AnnouncementTemplateID)
	return applyNamedSlotTemplate(slots, "popup", form.StructureTemplateFields, form.PopupTemplateID, data.PopupTemplateID)
}

// themeSettingsFailPage 是保存失败的唯一出口，按**发起方**给两种受控响应：
//
//   - HTMX 请求（工作台全局面板）：4xx + 共享失败片段，写基座把它写进宿主状态行，
//     正在编辑的字段不替换（输入保留由基座保证）；
//   - 普通表单提交（后台主题设置页）：4xx + 就地重渲整页，带回全部已填值与字段级错误。
//
// 以前这里无条件重渲整页且不给状态码：HTMX 拿到整页 HTML 被判非法响应，
// 非 HTMX 拿到 200 的「失败页」，两边都不是「受控 4xx + 保留输入」。
func themeSettingsFailPage(c *gin.Context, data *themeSettingsData, status int, msg projectMsg, fieldErr error, echoSettings json.RawMessage) {
	if reqparams.IsHXRequest(c) {
		pageview.FailStatus(c, status, "project", facing.NewMessage(msg.Key, msg.Fallback))
		return
	}
	data.Err = msg
	data.Status = status
	if len(echoSettings) > 0 {
		data.ThemeSettingsJSON = string(echoSettings)
	}
	themeSettingsEchoForm(c, data)
	if name, _, _ := themeSettingsInvalidField(data.Groups, fieldErr); name != "" {
		themeSettingsMarkInvalid(data.Groups, name,
			projectMsg{Key: projectenums.ThemeSettingsErrFieldInvalid, Fallback: themeSettingsFieldInvalidFallback})
	}
	pageview.RenderPage(c, ThemeSettingsPageTemplate, data)
}

// themeSettingsEchoForm 是保存失败后的就地回显：它只决定页面上显示什么，
// 不参与落库，因此仍按原始表单区分「键缺失」与「提交了空串」（前者保留库里值）。
func themeSettingsEchoForm(c *gin.Context, data *themeSettingsData) {
	_ = c.Request.ParseForm()
	values := c.Request.PostForm
	data.Groups = themeSettingsEchoGroups(values, data.Groups)
	// 回显只决定页面显示、不落库：values.Get 对缺失返回空串，与本函数只用值归并的语义一致。
	sentinel := values.Get("structureTemplateFields")
	data.HeaderTemplateID = structureTemplateFormValue(sentinel, values.Get("headerTemplateId"), data.HeaderTemplateID)
	data.FooterTemplateID = structureTemplateFormValue(sentinel, values.Get("footerTemplateId"), data.FooterTemplateID)
	data.AnnouncementTemplateID = structureTemplateFormValue(sentinel, values.Get("announcementTemplateId"), data.AnnouncementTemplateID)
	data.PopupTemplateID = structureTemplateFormValue(sentinel, values.Get("popupTemplateId"), data.PopupTemplateID)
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

func themeSettingsMarkInvalid(groups []projectdto.ThemeFieldGroupResp, name string, msg projectMsg) {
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

// structureTemplateFormValue 归并结构模板的一个绑定键。
//
// 哨兵 structureTemplateFields=1 表示本次提交带了结构模板区块：此时空串就是主动解绑；
// 没有哨兵时（旧表单 / 脚本只提交单键）空值视为「未改」，保留当前绑定。
// 绑定后的 DTO 对「缺失」与「空串」都给出零值，而本函数只按值归并，
// 因此两种来源（DTO 字段 / 回显时读原始表单）都可以直接传入。
func structureTemplateFormValue(sentinel, value, current string) string {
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

// themeSlotTemplateFormValues 把静态平行数组还原成「槽位名 → 模板 id」。
//
// 线上是 slotTemplateSlot / slotTemplateID 两个同名数组，按 DOM 顺序配对。
// 配对失败返回错误：缺值会让槽位串位，整份设置必须拒绝；没有提交任何槽位时
// 返回 current（保留库里已有绑定），这是「本页未编辑额外槽位」的合法语义。
// 空 id 表示清空该槽位绑定。
func themeSlotTemplateFormValues(form *projectdto.ThemeSettingsFormReq, current map[string]string) (map[string]string, error) {
	if len(form.SlotTemplateSlot) == 0 && len(form.SlotTemplateID) == 0 {
		return current, nil
	}
	if len(form.SlotTemplateSlot) != len(form.SlotTemplateID) {
		return nil, errThemeSlotMismatch
	}
	out := make(map[string]string, len(form.SlotTemplateSlot))
	for i, rawSlot := range form.SlotTemplateSlot {
		slot := strings.TrimSpace(rawSlot)
		if !validThemeSlotName(slot) {
			return nil, errThemeSlotMismatch
		}
		if _, dup := out[slot]; dup {
			return nil, errThemeSlotMismatch
		}
		out[slot] = strings.TrimSpace(form.SlotTemplateID[i])
	}
	return out, nil
}

// validThemeSlotName 只接受小写字母、数字与下划线：槽位名会作为设置对象的键，
// 不接受斜杠、点号或空白。
func validThemeSlotName(slot string) bool {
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

var errThemeSlotMismatch = errors.New("theme slot template rows are not pairable")

// echoThemeSlotTemplates 从原始表单读静态平行数组，供保存失败后的就地回显。
func echoThemeSlotTemplates(values url.Values) (map[string]string, error) {
	slots, ids := values["slotTemplateSlot"], values["slotTemplateID"]
	if len(slots) == 0 && len(ids) == 0 {
		return nil, nil
	}
	if len(slots) != len(ids) {
		return nil, errThemeSlotMismatch
	}
	out := make(map[string]string, len(slots))
	for i, raw := range slots {
		slot := strings.TrimSpace(raw)
		if !validThemeSlotName(slot) {
			return nil, errThemeSlotMismatch
		}
		out[slot] = strings.TrimSpace(ids[i])
	}
	return out, nil
}

// applyNamedSlotTemplate 将主题设置页单独声明的槽位模板字段（如 announcementTemplateId）
// 写入 slotTemplates；当带有哨兵且值被主动清空时，移除该槽位绑定。
func applyNamedSlotTemplate(current map[string]string, slot, sentinel, value, fallback string) map[string]string {
	resolved := structureTemplateFormValue(sentinel, value, fallback)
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
