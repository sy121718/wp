package projectdto

import (
	json "go_wp/pkg/jsonx"
)

type ThemeCreateReq struct {
	ProjectID string          `json:"projectId" form:"projectId" binding:"required"`
	Name      string          `json:"name" form:"name" binding:"required,max=100"`
	Settings  json.RawMessage `json:"settings" form:"settings"`
}

type ThemeUpdateReq struct {
	ID       string          `json:"id" form:"id" binding:"required"`
	Name     string          `json:"name" form:"name" binding:"required,max=100"`
	Settings json.RawMessage `json:"settings" form:"settings"`
}

type ThemePresetReq struct {
	ID     string `json:"id" form:"id" binding:"required"`
	Preset string `json:"preset" form:"preset" binding:"required"`
}

type ThemeImportReq struct {
	ID       string          `json:"id" form:"id" binding:"required"`
	Settings json.RawMessage `json:"settings" form:"settings"`
}

// ThemeImportFormReq 是后台主题导入表单 DTO（settings 在表单中以 JSON 字符串提交，避免 Form 无法绑定 json.RawMessage）。
type ThemeImportFormReq struct {
	ID       string `form:"id" binding:"required"`
	Settings string `form:"settings"`
}

type ThemeCopyReq struct {
	ProjectID string `json:"projectId" form:"projectId" binding:"required"`
	SourceID  string `json:"sourceId" form:"sourceId" binding:"required"`
	Name      string `json:"name" form:"name"`
}

type ThemeCopySourceResp struct {
	ThemeID     string
	ProjectID   string
	ProjectName string
	ThemeName   string
}

type ThemeActivateReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	// ProjectID 只用于回跳筛选（列表页按工程过滤）；激活本身以主题自身归属为准。
	ProjectID string `json:"projectId" form:"projectId"`
}

// ThemePreviewFormReq 复用全部设计字段，预览页面只出现在预览请求中。
type ThemePreviewFormReq struct {
	ThemeSettingsFormReq
	PreviewPageID string `form:"previewPageId" binding:"required,uuid"`
}

// ThemeSettingsFormReq 是「主题设置」页主表单的显式字段表。
//
// 字段名与模板控件逐字一致：colors.* / typography.* / button.* / surface.* /
// motion.* / images.* 都是**字面量点号键**。form tag 按字面匹配，不把点号
// 折成嵌套路径，保存和预览按相同的字段表绑定，
// 所以这里用扁平字段逐字登记，不引入嵌套结构。
//
// 本 DTO 只负责字段映射；脚本白名单（builder.ValidateThemeSettings 的 IsSafeCSSValue）、
// 结构模板哨兵语义由服务层处理。字段语义由调用处逐字保持：空串 = 跟随主题内置默认，
// 懒加载骨架屏只有字面量 "true" 为真。
//
// 结构模板字段缺失表示未编辑，明确提交空值表示解除绑定。其余槽位不交浏览器回传。
type ThemeSettingsFormReq struct {
	ID                     string  `form:"id"`
	HeaderTemplateID       *string `form:"headerTemplateId"`
	FooterTemplateID       *string `form:"footerTemplateId"`
	AnnouncementTemplateID *string `form:"announcementTemplateId"`
	PopupTemplateID        *string `form:"popupTemplateId"`

	ImagesLazyLoad string `form:"images.lazyLoad"`
	ImagesSkeleton string `form:"images.skeleton"`

	ColorPrimary    string `form:"colors.primary"`
	ColorSecondary  string `form:"colors.secondary"`
	ColorAccent     string `form:"colors.accent"`
	ColorSuccess    string `form:"colors.success"`
	ColorWarning    string `form:"colors.warning"`
	ColorDanger     string `form:"colors.danger"`
	ColorText       string `form:"colors.text"`
	ColorHeading    string `form:"colors.heading"`
	ColorBackground string `form:"colors.background"`
	ColorSurface    string `form:"colors.surface"`
	ColorBorder     string `form:"colors.border"`
	ColorSchemeMode string `form:"colors.colorSchemeMode"`

	CustomFontsFields string   `form:"customFontsFields"`
	CustomFontFamily  []string `form:"customFontFamily"`
	CustomFontURL     []string `form:"customFontURL"`
	CustomFontWeight  []string `form:"customFontWeight"`
	CustomFontStyle   []string `form:"customFontStyle"`

	HeadingColor      string `form:"typography.heading.color"`
	HeadingFontWeight string `form:"typography.heading.weight"`
	HeadingFontSize   string `form:"typography.heading.size"`
	HeadingSpacing    string `form:"typography.heading.spacing"`
	HeadingFontFamily string `form:"typography.heading.font"`

	BodyColor      string `form:"typography.body.color"`
	BodyFontSize   string `form:"typography.body.size"`
	BodyLineHeight string `form:"typography.body.line"`
	BodyFontFamily string `form:"typography.body.font"`

	LinkColor        string `form:"typography.link.color"`
	LinkHoverColor   string `form:"typography.link.hover"`
	LinkUnderline    string `form:"typography.link.underline"`
	TypographyAccent string `form:"typography.accent"`

	ButtonBackground      string `form:"button.background"`
	ButtonColor           string `form:"button.color"`
	ButtonRadius          string `form:"button.radius"`
	ButtonFontWeight      string `form:"button.weight"`
	ButtonPaddingY        string `form:"button.py"`
	ButtonPaddingX        string `form:"button.px"`
	ButtonHoverBackground string `form:"button.hoverBg"`
	ButtonHoverColor      string `form:"button.hoverColor"`
	ButtonBorderWidth     string `form:"button.borderWidth"`
	ButtonBorderStyle     string `form:"button.borderStyle"`
	ButtonBorderColor     string `form:"button.borderColor"`
	ButtonShadow          string `form:"button.shadow"`

	SurfaceRadius      string `form:"surface.radius"`
	SurfaceBorderWidth string `form:"surface.borderWidth"`
	SurfaceBorderColor string `form:"surface.borderColor"`
	SurfaceShadow      string `form:"surface.shadow"`

	MotionProfile             string `form:"motion.profile"`
	MotionDefaultHover        string `form:"motion.defaultHover"`
	MotionDefaultActive       string `form:"motion.defaultActive"`
	MotionTransitionDuration  string `form:"motion.duration"`
	MotionEasing              string `form:"motion.easing"`
	MotionDefaultEntrance     string `form:"motion.entrance"`
	MotionViewTransitionStyle string `form:"motion.viewTransitionStyle"`
	MotionScrollProgress      string `form:"motion.scrollProgress"`

	MobileToolbarEnabled     string   `form:"mobileToolbar.enabled"`
	MobileToolbarAutoHide    string   `form:"mobileToolbar.autoHide"`
	MobileToolbarItems       string   `form:"mobileToolbar.items"`
	MobileToolbarShowLabels  string   `form:"mobileToolbar.showLabels"`
	MobileToolbarScheme      string   `form:"mobileToolbar.scheme"`
	MobileToolbarThemeToggle string   `form:"mobileToolbar.themeToggle"`
	MobileToolbarFields      string   `form:"mobileToolbarFields"`
	MobileToolbarBuiltin     []string `form:"mobileToolbarBuiltin"`
	MobileToolbarCustomLabel []string `form:"mobileToolbarCustomLabel"`
	MobileToolbarCustomURL   []string `form:"mobileToolbarCustomURL"`
	MobileToolbarCustomIcon  []string `form:"mobileToolbarCustomIcon"`
}
