package projecthttp

import (
	"context"
	"net/http"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	seoscore "go_wp/pkg/seo"
	"go_wp/pkg/seo/scoreview"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	GlobalPanelFragmentTemplate   = "fragments/global_panel"
	SettingsPanelFragmentTemplate = "fragments/settings_panel"
	SeoScoreFragmentTemplate      = "fragments/seo_score"
)

func requestScoreLang(c *web.Ctx) string {
	return response.RequestLanguage(c)
}

var themeOverrideColorFields = []struct {
	Path     string
	LabelKey string
}{
	{"colors.primary", projectenums.ThemeSettingsLabelPrimaryColor},
	{"colors.secondary", projectenums.ThemeSettingsLabelSecondaryColor},
	{"colors.accent", projectenums.ThemeSettingsLabelAccentColor},
	{"colors.success", projectenums.ThemeSettingsLabelSuccessColor},
	{"colors.warning", projectenums.ThemeSettingsLabelWarningColor},
	{"colors.danger", projectenums.ThemeSettingsLabelDangerColor},
	{"colors.text", projectenums.ThemeSettingsLabelBodyColor},
	{"colors.heading", projectenums.ThemeSettingsLabelHeadingColor},
	{"colors.background", projectenums.ThemeSettingsLabelPageBackground},
	{"colors.surface", projectenums.ThemeSettingsLabelCardSurface},
	{"colors.border", projectenums.ThemeSettingsLabelBorderColor},
}

func themeOverrideFields(overrides map[string]any) []projectdto.ThemeOverrideFieldResp {
	out := make([]projectdto.ThemeOverrideFieldResp, 0, len(themeOverrideColorFields))
	for _, f := range themeOverrideColorFields {
		out = append(out, projectdto.ThemeOverrideFieldResp{
			LabelKey: f.LabelKey,
			Path:     "settings.themeOverride." + f.Path,
			Value:    propString(overrides, f.Path),
		})
	}
	return out
}

type scoreView = scoreview.View

type workbenchPanelHandle struct {
	projects projectcontract.ProjectService
}

// WorkbenchSettingsPanel 是复杂编辑器面板：输入是明确 JSON 对象（整份编辑器文档），
// 输出是 HTML 片段。用显式 JSON 绑定声明唯一输入协议，不按 Content-Type 自动选择。
func WorkbenchSettingsPanel(c *web.Ctx) {
	(&workbenchPanelHandle{}).SettingsPanel(c)
}

func (h *workbenchPanelHandle) SettingsPanel(c *web.Ctx) {
	// 原生 JSON 绑定：面板只收 application/json，不按 Content-Type 自动选择。
	req, err := binding.ParseJSON[projectdto.SettingsPanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	pageview.RenderBare(c, SettingsPanelFragmentTemplate, h.panelView(c.Request().Context(), *req))
}

// panelView 补齐当前编辑对象和工程可用的结构覆盖选项。
func (h *workbenchPanelHandle) panelView(ctx context.Context, req projectdto.SettingsPanelReq) *projectdto.SettingsPanelView {
	view, overrides, err := projectservice.WorkbenchSettings(ctx, h.projects, req)
	view.ThemeOverrides = themeOverrideFields(overrides)
	if err != nil {
		view.AccessError = err.Error()
	}
	return &projectdto.SettingsPanelView{Settings: view}
}

func WorkbenchSeoScorePanel(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.SeoScorePanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	pageview.RenderBare(c, SeoScoreFragmentTemplate, &projectdto.SeoScorePanelView{Score: scoreViewOf(req.Document, req.URL, requestScoreLang(c), projectTr(c))})
}

func scoreViewOf(doc json.RawMessage, pageURL, lang string, _ ...func(key, fallback string) string) scoreView {
	if len(doc) == 0 {
		return scoreView{}
	}
	res, err := seoscore.ScoreDocument(doc, pageURL, lang)
	if err != nil || res == nil {
		return scoreView{}
	}
	sv := scoreview.Of(res)

	settings, _ := projectservice.WorkbenchSettingsOf(doc)
	sv.SerpTitle = settings.SEOTitle
	sv.HasSerpTitle = strings.TrimSpace(settings.SEOTitle) != ""
	sv.SerpDesc = settings.SEODescription
	sv.HasSerpDesc = strings.TrimSpace(settings.SEODescription) != ""
	sv.SerpURL = pageURL
	if strings.TrimSpace(pageURL) == "" {
		sv.SerpURL = "https://example.com/page"
	}
	sv.HasSerpURL = true
	return sv
}
func WorkbenchGlobalPanel(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.GlobalPanelReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	pageview.RenderBare(c, GlobalPanelFragmentTemplate, globalPanelViewOf(*req))
}

// globalPanelViewOf 由主题标识与该主题的设置对象构造面板视图。
// 未挂主题时给空态（ThemeID 为空），由模板显示「未挂接主题」提示。
//
// 面板只负责渲染设置文档里的设计令牌；页眉/页脚/公告槽这些**面板不渲染**的
// 绑定事实必须原样带回去再提交 —— 保存端点是整份主题设置，缺键会被当成
// 「本页未编辑」而按零值覆盖。
func globalPanelViewOf(req projectdto.GlobalPanelReq) *projectdto.GlobalPanelView {
	themeID := strings.TrimSpace(req.ThemeID)
	if themeID == "" {
		return &projectdto.GlobalPanelView{ThemeID: ""}
	}
	var settings map[string]any
	if len(req.Settings) > 0 {
		_ = json.Unmarshal(req.Settings, &settings)
	}
	view := &projectdto.GlobalPanelView{
		ThemeID:     themeID,
		ProjectID:   strings.TrimSpace(req.ProjectID),
		Values:      flattenThemeValues(settings),
		Workbench:   true,
		Presets:     projectservice.ThemePresetOptions(),
		PresetsJSON: projectservice.ThemePresetsJSON(),
	}
	if ts, perr := builder.ParseThemeSettings(req.Settings); perr == nil {
		view.ContrastWarnings = themeContrastWarningsView(ts)
		view.CustomFonts = buildThemeCustomFonts(ts.Typography.CustomFonts)
	}
	view.HeaderTemplateID = propString(settings, "headerTemplateId")
	view.FooterTemplateID = propString(settings, "footerTemplateId")
	if slots, ok := settings["slotTemplates"].(map[string]any); ok {
		slotMap := map[string]string{}
		for k, raw := range slots {
			if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
				slotMap[k] = strings.TrimSpace(s)
			}
		}
		if len(slotMap) > 0 {
			view.SlotTemplates = slotMap
		}
	}
	return view
}
