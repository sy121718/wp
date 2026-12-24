package projecthttp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectservice "go_wp/internal/module/project/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	SiteSettingsPageTemplate = "admin/project/settings"

	LocaleRowsFragmentTemplate = "admin/partials/locale_rows"
)

const (
	siteLocalesSavedFallback = "语言清单已保存。"
)

func buildURLPatternRows(configured map[string]string) []projectdto.URLPatternRowResp {
	rows := make([]projectdto.URLPatternRowResp, 0, len(projectcontract.KnownURLKinds))
	for _, kind := range projectcontract.KnownURLKinds {
		rows = append(rows, projectdto.URLPatternRowResp{
			Kind:    kind,
			Value:   strings.TrimSpace(configured[kind]),
			Default: projectcontract.URLPatternOf(kind, nil),
			Field:   "urlPattern_" + kind,
		})
	}
	return rows
}

// PageI18nStalePort 是站点多语言设置保存后标记页面待重建的最小端口。
type PageI18nStalePort interface {
	MarkStaleForI18n(ctx context.Context) error
}

// projectI18nStalePort 是按单工程标记待重建的可选端口；
// 端口实现后可避免单工程设置/语言保存触发跨工程全站标脏。
type projectI18nStalePort interface {
	MarkStaleForI18nProject(ctx context.Context, projectID string) error
}

type siteSettingsAdminHandle struct {
	projects projectcontract.ProjectService
	pages    PageI18nStalePort

	dict sysconfigcontract.DictReader
}

func NewSiteSettingsAdminHandle(projects projectcontract.ProjectService, pages PageI18nStalePort, dict sysconfigcontract.DictReader) *siteSettingsAdminHandle {
	return &siteSettingsAdminHandle{projects: projects, pages: pages, dict: dict}
}

func (h *siteSettingsAdminHandle) SiteSettings(c *web.Ctx) {
	query, err := binding.ParseQuery[projectdto.SiteSettingsQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	data := h.buildSiteSettingsData(c, strings.TrimSpace(query.Project))
	pageview.RenderPage(c, SiteSettingsPageTemplate, data)
}

func (h *siteSettingsAdminHandle) buildSiteSettingsData(c *web.Ctx, selected string) *projectdto.SiteSettingsPageResp {
	data := &projectdto.SiteSettingsPageResp{}
	data.CanEditScripts = pageview.CanAccess(c, "/admin/settings/scripts/save", "POST")
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {

		data.Err = projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err)
		return data
	}
	data.Projects = projects
	data.Selected = projectcontract.PickSelected(selected, projects)

	if h.dict != nil {
		if opts, derr := h.dict.ListDictOptions(c.Request().Context(), "language"); derr == nil {
			data.LangOptions = opts
		}
	}
	if data.Selected != "" {
		h.fillProjectSettings(c, data)
	}
	return data
}

func (h *siteSettingsAdminHandle) fillProjectSettings(c *web.Ctx, data *projectdto.SiteSettingsPageResp) {
	project, err := h.projects.Detail(c.Request().Context(), &projectcontract.DetailReq{ID: data.Selected})
	if err != nil || project == nil {
		logger.Scene("settings").With("project", data.Selected).Error(err, "读取站点工程失败")
		return
	}
	data.Name = project.Name

	fields := projectcontract.ParseSiteSettings(project.Settings)
	data.SiteName = fields.SiteName
	data.SiteDesc = fields.SiteDesc
	data.Domain = fields.Domain
	data.ContactEmail = fields.ContactEmail
	data.GA4MeasurementID = fields.GA4MeasurementID
	data.SearchConsoleVerification = fields.SearchConsoleVerification

	data.HeadScripts = fields.HeadScripts
	data.BodyScripts = fields.BodyScripts
	data.IndexNowKey = fields.IndexNowKey
	data.NotFoundHTML = fields.NotFoundHTML
	if strings.TrimSpace(fields.SitemapMode) == "split" {
		data.SitemapMode = "split"
	} else {
		data.SitemapMode = "default"
	}

	data.ShippingBaseFeeYuan = projectdto.FormatCentsAsYuan(fields.ShippingBaseFee)
	data.ShippingFreeThresholdYuan = projectdto.FormatCentsAsYuan(fields.ShippingFreeThreshold)

	data.URLPatterns = buildURLPatternRows(fields.URLPatterns)

	data.Locales = h.localeRowsOf(c, data.Selected)
	for _, row := range data.Locales {
		// 已禁用但因撤回失败仍残留激活路径的语言也必须计入，确保页面渲染确认下线复选框供重试收敛。
		if row.ActiveRoutes > 0 {
			data.LocaleImpactTotal += row.ActiveRoutes
		}
	}

	data.LangURLMode = strings.TrimSpace(fields.LangURLMode)
	if data.LangURLMode == "" {

		data.LangURLMode = string(i18n.DefaultSiteLangURLMode())
	}
	data.LangURLOffWarning = langURLOffWarning(data.LangURLMode, data.Locales)
}

func langURLOffWarning(mode string, rows []projectdto.LocaleRowResp) bool {
	if strings.TrimSpace(mode) != string(i18n.SiteLangURLModeOff) {
		return false
	}
	enabled := 0
	for _, r := range rows {
		if r.Enabled {
			enabled++
		}
	}
	return enabled > 1
}

func (h *siteSettingsAdminHandle) SaveSiteSettings(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.SiteSettingsForm](c)
	if err != nil {
		return nil, err
	}
	form.ProjectID = strings.TrimSpace(form.ProjectID)
	changed, err := projectservice.SaveSiteSettings(c.Request().Context(), h.projects, form)
	if err != nil {
		return nil, err
	}
	h.markPagesStaleForSiteSettingsChange(c.Request().Context(), form.ProjectID, changed)
	return web.SuccessMessage(siteSettingsSavedMsg.Key, siteSettingsSavedMsg.Fallback), nil
}

// SaveSiteScripts 保存站点自定义 Head / Body 脚本（独立高权限写端点）。
func (h *siteSettingsAdminHandle) SaveSiteScripts(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.SiteScriptsForm](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	changed, err := h.projects.UpdateScripts(ctx, form)
	if err != nil {
		return nil, err
	}
	h.markPagesStaleForSiteSettingsChange(ctx, form.ProjectID, changed)
	return web.SuccessMessage(siteSettingsSavedMsg.Key, siteSettingsSavedMsg.Fallback), nil
}

func (h *siteSettingsAdminHandle) markPagesStaleForSiteSettingsChange(ctx context.Context, projectID string, changed bool) {
	if !changed || h.pages == nil {
		return
	}
	if err := h.markI18nStaleForProject(ctx, projectID); err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "站点设置变更后标记待重建失败")
	}
}

func (h *siteSettingsAdminHandle) markI18nStaleForProject(ctx context.Context, projectID string) error {
	if scoped, ok := h.pages.(projectI18nStalePort); ok && strings.TrimSpace(projectID) != "" {
		return scoped.MarkStaleForI18nProject(ctx, projectID)
	}
	return h.pages.MarkStaleForI18n(ctx)
}

func (h *siteSettingsAdminHandle) localeRowsOf(c *web.Ctx, projectID string) []projectdto.LocaleRowResp {
	if h.projects == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	rows, err := h.projects.ListLocales(c.Request().Context(), projectID)
	if err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "读取语言清单失败")
		return nil
	}
	langs := make([]string, 0, len(rows))
	for _, r := range rows {
		if strings.TrimSpace(r.Lang) != "" {
			langs = append(langs, r.Lang)
		}
	}
	impacts := h.localeImpactsOf(c.Request().Context(), projectID, langs)
	out := make([]projectdto.LocaleRowResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, projectdto.LocaleRowResp{
			Lang:         r.Lang,
			IsDefault:    r.IsDefault,
			Enabled:      r.Enabled,
			ActiveRoutes: impacts[r.Lang],
		})
	}
	return out
}

func (h *siteSettingsAdminHandle) localeImpactsOf(ctx context.Context, projectID string, langs []string) map[string]int {
	if h.projects == nil || strings.TrimSpace(projectID) == "" || len(langs) == 0 {
		return nil
	}
	impacts, err := h.projects.LocaleRetireImpacts(ctx, projectID, langs)
	if err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "读取语言激活路径影响失败")
		return nil
	}
	return impacts
}

func parseLocaleRows(form *projectdto.LocalesForm) []projectdto.LocaleRowResp {
	if form == nil || len(form.Langs) == 0 {
		return nil
	}
	enabled := map[int]bool{}
	for _, raw := range form.EnabledIndex {
		if i, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && i >= 0 {
			enabled[i] = true
		}
	}
	defaultIdx := -1
	if raw := strings.TrimSpace(form.DefaultIndex); raw != "" {
		if i, err := strconv.Atoi(raw); err == nil && i >= 0 && i < len(form.Langs) {
			defaultIdx = i
		}
	}
	rows := make([]projectdto.LocaleRowResp, 0, len(form.Langs))
	for i, lang := range form.Langs {
		rows = append(rows, projectdto.LocaleRowResp{
			Lang:      strings.TrimSpace(lang),
			IsDefault: i == defaultIdx,
			Enabled:   enabled[i],
		})
	}
	return rows
}

func (h *siteSettingsAdminHandle) LocaleRowsFragment(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.LocalesForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	rows := parseLocaleRows(form)
	switch strings.TrimSpace(form.Action) {
	case "add":
		lang := strings.TrimSpace(form.NewLang)
		rows = append(rows, projectdto.LocaleRowResp{Lang: lang, Enabled: true})
	case "remove":
		if idx, err := strconv.Atoi(strings.TrimSpace(form.RemoveIndex)); err == nil && idx >= 0 && idx < len(rows) {
			removedDefault := rows[idx].IsDefault
			rows = append(rows[:idx:idx], rows[idx+1:]...)
			if removedDefault {
				for i := range rows {
					rows[i].IsDefault = false
				}
				for i := range rows {
					if rows[i].Enabled {
						rows[i].IsDefault = true
						break
					}
				}
			}
		}
	}
	if projectID := strings.TrimSpace(form.ProjectID); projectID != "" && len(rows) > 0 {
		langs := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.Lang != "" {
				langs = append(langs, r.Lang)
			}
		}
		impacts := h.localeImpactsOf(c.Request().Context(), projectID, langs)
		for i := range rows {
			rows[i].ActiveRoutes = impacts[rows[i].Lang]
		}
	}
	pageview.RenderBare(c, LocaleRowsFragmentTemplate, &projectdto.LocaleRowsView{Locales: rows})
}

func (h *siteSettingsAdminHandle) SaveSiteLocales(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.LocalesForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	if projectID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrProjectRequired, "请先选择要操作的站点工程"))
		return
	}

	ctx := c.Request().Context()
	before, beforeErr := h.projects.ListLocales(ctx, projectID)
	if beforeErr != nil {
		logger.Scene("settings").With("project", projectID).Error(beforeErr, "读取语言清单失败，按已变更处理")
	}
	modeRaw := strings.TrimSpace(form.LangURLMode)
	var (
		beforeMode    string
		beforeModeErr error
	)
	if modeRaw != "" {
		beforeMode, beforeModeErr = h.projects.SiteLangURLMode(ctx, projectID)
		if beforeModeErr != nil {
			logger.Scene("settings").With("project", projectID).Error(beforeModeErr, "读取当前语言 URL 方案失败，按已变更处理")
		} else if strings.TrimSpace(beforeMode) == "" {
			beforeMode = string(i18n.DefaultSiteLangURLMode())
		}
	}

	rows := parseLocaleRows(form)
	req := &projectdto.LocalesSaveReq{
		ProjectID:     projectID,
		LangURLMode:   modeRaw,
		ConfirmRetire: form.ConfirmRetire,
		Locales:       make([]projectdto.LocaleItem, 0, len(rows)),
	}
	for _, r := range rows {
		enabled := r.Enabled
		req.Locales = append(req.Locales, projectdto.LocaleItem{
			Lang: r.Lang, IsDefault: r.IsDefault, Enabled: &enabled,
		})
	}

	after, err := h.projects.SaveLocales(ctx, req)
	if err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "保存语言清单失败")
		h.failSaveSiteLocales(c, err)
		return
	}
	modeChanged := modeRaw != "" && (beforeModeErr != nil || strings.TrimSpace(beforeMode) != modeRaw)
	if beforeErr != nil || !localesEqual(before, after) || modeChanged {
		h.markPagesStaleForLocaleChange(ctx, projectID, true)
	}
	projectJump(c, true, localesSavedMsg)
}

func (h *siteSettingsAdminHandle) failSaveSiteLocales(c *web.Ctx, err error) {
	var retireNeeded *projectservice.LocaleRetireNeededError
	if errors.As(err, &retireNeeded) {
		key := projectenums.ErrLocaleRetireNeeded + "|" + strings.Join(retireNeeded.Langs, "、") + "|" + strconv.Itoa(retireNeeded.Total)
		pageview.FailStatus(c, http.StatusConflict, projectErrScene,
			facing.NewMessage(key, "禁用 %s 会让 %s 条已激活路径失去归属，请勾选确认下线后重试"))
		return
	}
	var retireFailed *projectservice.LocaleRetireFailedError
	if errors.As(err, &retireFailed) {
		key := projectenums.ErrLocaleRetireFailed + "|" + strings.Join(retireFailed.Langs, "、")
		pageview.FailStatus(c, http.StatusInternalServerError, projectErrScene,
			facing.NewMessage(key, "语言设置已保存，但 %s 的已激活路径下线失败，请重试或检查发布回执"))
		return
	}
	switch {
	case errors.Is(err, projectservice.ErrLangURLModeInvalid):
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene,
			facing.NewMessage(projectenums.ErrLangURLModeInvalid, "语言 URL 方案取值非法（可选 off / default_plain / all_prefix）"))
	case errors.Is(err, projectservice.ErrLocaleNoTranslations):
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene,
			facing.NewMessage(projectenums.ErrLocaleNoTranslations, "该语言还没有任何界面词条，不能启用：请先在「文案管理」里补齐该语言的词条，再回来启用。"))
	case errors.Is(err, projectservice.ErrLocaleInvalid):
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene,
			facing.NewMessage(projectenums.ErrLocaleInvalid, "语言清单不合法：至少保留一种语言；至多一个默认语言且必须启用；语言码只能包含字母、数字与连字符"))
	case errors.Is(err, projectservice.ErrLocaleStateChanged):
		pageview.FailStatus(c, http.StatusConflict, projectErrScene,
			facing.NewMessage(projectenums.ErrLocaleInvalid, "站点语言配置已并发变更，请刷新后重试"))
	case errors.Is(err, projectservice.ErrProjectNotFound):
		pageview.FailStatus(c, http.StatusNotFound, projectErrScene,
			facing.NewMessage(projectenums.ErrProjectNotFound, "站点工程不存在"))
	default:
		pageview.FailStatus(c, http.StatusInternalServerError, projectErrScene,
			facing.NewMessage(projectenums.ErrProjectInternal, "工程服务内部错误"))
	}
}

func (h *siteSettingsAdminHandle) markPagesStaleForLocaleChange(ctx context.Context, projectID string, changed bool) {
	if !changed || h.pages == nil {
		return
	}
	if err := h.markI18nStaleForProject(ctx, projectID); err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "语言清单变更后标记待重建失败")
	}
}

func localesEqual(a, b []projectdto.LocaleResp) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Lang != b[i].Lang || a[i].IsDefault != b[i].IsDefault || a[i].Enabled != b[i].Enabled {
			return false
		}
	}
	return true
}

var (
	siteSettingsSavedMsg = facing.Msg{Key: projectenums.MsgSiteSettingsSaved, Fallback: "站点设置已保存"}

	localesSavedMsg = facing.Msg{Key: projectenums.SiteLocalesSaved, Fallback: siteLocalesSavedFallback}

	themeSettingsSavedMsg = facing.Msg{Key: projectenums.ThemeSettingsOKSaved, Fallback: themeSettingsSavedTextFallback}
)
