package projecthttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/pathkit"
)

const (
	SiteSettingsPageTemplate = "admin/project/settings"

	LocaleRowsFragmentTemplate = "admin/partials/locale_rows"
)

const (
	siteSettingsLocalesInval = "MsgSiteLocalesInvalid"

	siteLocalesSavedFallback = "语言清单已保存。"
)

// siteScriptsPermCode 是站点自定义脚本写入的独立高权限码；
// 它不在普通项目更新权限内，避免普通运营写入的脚本在超管预览时执行。
const siteScriptsPermCode = "project:script_update"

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
	data.CanEditScripts = pageview.PageFacts(c).PermSet[siteScriptsPermCode]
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

var errURLPatternConflict = errors.New("url pattern conflict")

// siteURLPatterns 校验并归一站点设置表单里的 URL 规则（urlPattern_<kind>），并检测跨种类冲突。
func siteURLPatterns(values map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for _, kind := range projectcontract.KnownURLKinds {
		raw := strings.TrimSpace(values[kind])
		if raw == "" {
			continue
		}
		if perr := pathkit.ValidatePattern(raw); perr != nil {
			return nil, perr
		}
		out[kind] = pathkit.NormalizeSitePath(raw)
	}
	seen := make(map[string]string, len(projectcontract.KnownURLKinds))
	for _, kind := range projectcontract.KnownURLKinds {
		eff := pathkit.NormalizeSitePath(projectcontract.URLPatternOf(kind, out))
		if prev, ok := seen[eff]; ok {
			return nil, fmt.Errorf("%w: %s vs %s (%s)", errURLPatternConflict, prev, kind, eff)
		}
		seen[eff] = kind
	}
	return out, nil
}

// siteSettingsPatternMsg 把路径模式校验失败转成页面消息，并留一条带真因的日志。
func siteSettingsPatternMsg(projectID string, err error) facing.Msg {
	logger.Scene("site_settings").With("project", projectID).Error(err, "URL 路径模式校验失败")
	return projectMsgOf(urlPatternErrKey(err), "路径模式不合法，请按提示修正后重试")
}

// urlPatternErrKey 把路径模式的哨兵错误映射成业务错误键（界面文案归词条）。
func urlPatternErrKey(err error) string {
	switch {
	case errors.Is(err, errURLPatternConflict):
		return projectenums.ErrURLPatDup
	case errors.Is(err, pathkit.ErrPatternEmpty):
		return projectenums.ErrURLPatEmpty
	case errors.Is(err, pathkit.ErrPatternTooLong):
		return projectenums.ErrURLPatLong
	case errors.Is(err, pathkit.ErrPatternNotAbsolute):
		return projectenums.ErrURLPatAbs
	case errors.Is(err, pathkit.ErrPatternHasQuery):
		return projectenums.ErrURLPatQuery
	case errors.Is(err, pathkit.ErrPatternBadChar):
		return projectenums.ErrURLPatChar
	case errors.Is(err, pathkit.ErrPatternNoPlaceholder):
		return projectenums.ErrURLPatPlace
	default:
		return projectenums.ErrBadURLPattern
	}
}

func (h *siteSettingsAdminHandle) SaveSiteSettings(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteSettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	name := strings.TrimSpace(form.Name)

	if projectID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrProjectRequired, "请先选择要操作的站点工程"))
		return
	}
	if name == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrSiteSettingsNameRequired, "工程与站点名称不能为空"))
		return
	}

	project, err := h.projects.Detail(c.Request().Context(), &projectcontract.DetailReq{ID: projectID})
	if err != nil || project == nil {

		if err != nil {
			logger.Scene("settings").With("project", projectID).Error(err, "读取站点工程失败")
		}

		projectJump(c, false, projectMsgOf(projectenums.ErrProjectNotFound, "站点工程不存在"))
		return
	}

	patterns, patErr := siteURLPatterns(form.URLPatterns())
	if patErr != nil {
		projectJump(c, false, siteSettingsPatternMsg(projectID, patErr))
		return
	}
	ga4ID := ""
	if raw := strings.TrimSpace(form.GA4MeasurementID); raw != "" {
		id, ok := builder.NormalizeGA4MeasurementID(raw)
		if !ok {
			projectJump(c, false, projectMsgOf(projectenums.ErrGA4IDInvalid, "GA4 测量 ID 格式不合法（形如 G-XXXXXXXXXX，只允许字母与数字）"))
			return
		}
		ga4ID = id
	}

	searchConsoleToken := ""
	if raw := strings.TrimSpace(form.SearchConsoleVerification); raw != "" {
		token, ok := builder.NormalizeSearchConsoleVerification(raw)
		if !ok {
			projectJump(c, false, projectMsgOf(projectenums.ErrGSCVerificationInvalid, "Search Console 验证 token 格式不合法（base64url：字母、数字、- 与 _，8~128 位）"))
			return
		}
		searchConsoleToken = token
	}

	baseCents, baseErr := projectdto.ParseYuanToCents(form.ShippingBaseFee)
	if baseErr != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrShippingBaseFeeInvalid, "基础运费金额不合法（负数 / 非数字 / 超上限）"))
		return
	}
	thresholdCents, thresholdErr := projectdto.ParseYuanToCents(form.ShippingFreeThreshold)
	if thresholdErr != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrShippingFreeThresholdInvalid, "满额免运费门槛金额不合法（同上）"))
		return
	}

	if _, nerr := projectdto.NormalizeShippingPolicy(baseCents, thresholdCents); nerr != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrShippingFreeThresholdInvalid, "满额免运费门槛金额不合法（同上）"))
		return
	}

	notFoundHTML := strings.TrimSpace(form.NotFoundHTML)
	if len(notFoundHTML) > maxNotFoundHTMLLen {
		projectJump(c, false, projectMsgOf(projectenums.ErrNotFoundHTMLTooLong, "自定义 404 页内容过长（上限 32 KiB）"))
		return
	}
	settingsJSON, err := mergeSiteSettings(project.Settings, projectcontract.SiteSettings{
		SiteName:         strings.TrimSpace(form.SiteName),
		SiteDesc:         strings.TrimSpace(form.SiteDesc),
		Domain:           strings.TrimSpace(form.Domain),
		ContactEmail:     strings.TrimSpace(form.ContactEmail),
		GA4MeasurementID: ga4ID,

		SearchConsoleVerification: searchConsoleToken,
		IndexNowKey:               strings.TrimSpace(form.IndexNowKey),

		NotFoundHTML: notFoundHTML,
		SitemapMode:  sitemapModeOfForm(form.SitemapMode),
		URLPatterns:  patterns,

		ShippingBaseFee:       baseCents,
		ShippingFreeThreshold: thresholdCents,
	})
	if err != nil {
		projectJump(c, false, projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err))
		return
	}

	settingsChanged := siteSettingsDiffer(project.Settings, settingsJSON)
	if _, err := h.projects.Update(c.Request().Context(), &projectcontract.UpdateReq{
		ID: projectID, Name: name, Settings: settingsJSON,
	}); err != nil {
		projectJump(c, false, projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err))
		return
	}

	h.markPagesStaleForSiteSettingsChange(c.Request().Context(), projectID, settingsChanged)
	projectJump(c, true, siteSettingsSavedMsg)
}

// SaveSiteScripts 保存站点自定义 Head / Body 脚本（独立高权限写端点）。
func (h *siteSettingsAdminHandle) SaveSiteScripts(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.SiteScriptsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	res := h.applySiteScripts(c.Request().Context(), form)
	if res.fail != nil {
		pageview.FailStatus(c, res.status, projectErrScene, res.fail)
		return
	}
	projectJump(c, res.ok, res.msg)
}

type siteScriptsSaveResult struct {
	ok     bool
	msg    facing.Msg
	status int
	fail   error
}

func (h *siteSettingsAdminHandle) applySiteScripts(ctx context.Context, form *projectdto.SiteScriptsForm) siteScriptsSaveResult {
	projectID := strings.TrimSpace(form.ProjectID)
	if projectID == "" {
		return siteScriptsSaveResult{msg: projectMsgOf(projectenums.ErrProjectRequired, "请先选择要操作的站点工程")}
	}
	project, err := h.projects.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil || project == nil {
		if err != nil {
			logger.Scene("settings").With("project", projectID).Error(err, "读取站点工程失败")
		}
		return siteScriptsSaveResult{msg: projectMsgOf(projectenums.ErrProjectNotFound, "站点工程不存在")}
	}

	rawHead := strings.TrimSpace(form.HeadScripts)
	rawBody := strings.TrimSpace(form.BodyScripts)
	headScripts, headOK := builder.NormalizeHeadScripts(rawHead)
	bodyScripts, bodyOK := builder.NormalizeBodyScripts(rawBody)
	if rawHead != "" && !headOK {
		return siteScriptsSaveResult{status: http.StatusBadRequest,
			fail: facing.NewMessage(projectenums.SiteSettingsHeadScriptsInvalid,
				"自定义 Head 代码不合法：不能包含 DOCTYPE / html / head / body 这类结构性标签，且不超过 16 KiB")}
	}
	if rawBody != "" && !bodyOK {
		return siteScriptsSaveResult{status: http.StatusBadRequest,
			fail: facing.NewMessage(projectenums.SiteSettingsBodyScriptsInvalid,
				"自定义 Body 代码不合法：不能包含 DOCTYPE / html / head / body 这类结构性标签，且不超过 16 KiB")}
	}

	settingsJSON, serr := mergeSiteScripts(project.Settings, headScripts, bodyScripts)
	if serr != nil {
		logger.Scene("settings").With("project", projectID).Error(serr, "合并站点脚本设置失败")
		return siteScriptsSaveResult{msg: facing.Msg{Key: projectenums.ErrProjectInternal, Fallback: projectenums.ErrProjectInternal}}
	}
	settingsChanged := siteSettingsDiffer(project.Settings, settingsJSON)
	if _, uerr := h.projects.Update(ctx, &projectcontract.UpdateReq{
		ID: projectID, Name: project.Name, Settings: settingsJSON,
	}); uerr != nil {
		logger.Scene("settings").With("project", projectID).Error(uerr, "保存站点脚本设置失败")
		return siteScriptsSaveResult{msg: facing.Msg{Key: projectenums.ErrProjectInternal, Fallback: projectenums.ErrProjectInternal}}
	}
	h.markPagesStaleForSiteSettingsChange(ctx, projectID, settingsChanged)
	return siteScriptsSaveResult{ok: true, msg: siteSettingsSavedMsg}
}

func siteSettingsDiffer(before, after json.RawMessage) bool {
	var b, a map[string]any
	if err := json.Unmarshal(before, &b); err != nil {
		return true
	}
	if err := json.Unmarshal(after, &a); err != nil {
		return true
	}
	return !reflect.DeepEqual(b, a)
}

func (h *siteSettingsAdminHandle) markPagesStaleForSiteSettingsChange(ctx context.Context, projectID string, changed bool) {
	if !changed || h.pages == nil {
		return
	}
	if err := h.pages.MarkStaleForI18n(ctx); err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "站点设置变更后标记全站待重建失败")
	}
}

const maxNotFoundHTMLLen = 32 * 1024

func sitemapModeOfForm(raw string) string {
	if strings.TrimSpace(raw) == "split" {
		return "split"
	}
	return ""
}

func mergeSiteSettings(raw json.RawMessage, fields projectcontract.SiteSettings) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
	}
	setMap := func(key string, value map[string]string) error {
		if len(value) == 0 {
			delete(obj, key)
			return nil
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		obj[key] = encoded
		return nil
	}
	setString := func(key, value string) error {
		if value == "" {
			delete(obj, key)
			return nil
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		obj[key] = encoded
		return nil
	}

	setInt64 := func(key string, value int64) error {
		if value == 0 {
			delete(obj, key)
			return nil
		}
		obj[key] = json.RawMessage(strconv.FormatInt(value, 10))
		return nil
	}

	if err := setInt64("shippingBaseFee", fields.ShippingBaseFee); err != nil {
		return nil, err
	}
	if err := setInt64("shippingFreeThreshold", fields.ShippingFreeThreshold); err != nil {
		return nil, err
	}
	if err := setString("siteName", fields.SiteName); err != nil {
		return nil, err
	}
	if err := setString("siteDesc", fields.SiteDesc); err != nil {
		return nil, err
	}
	if err := setString("domain", fields.Domain); err != nil {
		return nil, err
	}
	if err := setMap("urlPatterns", fields.URLPatterns); err != nil {
		return nil, err
	}
	if err := setString("contactEmail", fields.ContactEmail); err != nil {
		return nil, err
	}
	if err := setString("ga4MeasurementId", fields.GA4MeasurementID); err != nil {
		return nil, err
	}
	if err := setString("searchConsoleVerification", fields.SearchConsoleVerification); err != nil {
		return nil, err
	}
	if err := setString("indexNowKey", fields.IndexNowKey); err != nil {
		return nil, err
	}

	if err := setString("notFoundHtml", fields.NotFoundHTML); err != nil {
		return nil, err
	}
	if err := setString("sitemapMode", fields.SitemapMode); err != nil {
		return nil, err
	}
	return json.Marshal(obj)
}

// mergeSiteScripts 只更新站点自定义脚本两个键，其他设置原样保留；
// 空值删除对应键（清空 = 停止注入）。
func mergeSiteScripts(raw json.RawMessage, headScripts, bodyScripts string) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
	}
	setString := func(key, value string) error {
		if value == "" {
			delete(obj, key)
			return nil
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		obj[key] = encoded
		return nil
	}
	if err := setString("headScripts", headScripts); err != nil {
		return nil, err
	}
	if err := setString("bodyScripts", bodyScripts); err != nil {
		return nil, err
	}
	return json.Marshal(obj)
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
	out := make([]projectdto.LocaleRowResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, projectdto.LocaleRowResp{Lang: r.Lang, IsDefault: r.IsDefault, Enabled: r.Enabled})
	}
	return out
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
	pageview.RenderBare(c, LocaleRowsFragmentTemplate, &projectdto.LocaleRowsView{Locales: rows})
}

func (h *siteSettingsAdminHandle) SaveSiteLocales(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.LocalesForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	if projectID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrProjectRequired, "请先选择要操作的站点工程"))
		return
	}

	before, err := h.projects.ListLocales(c.Request().Context(), projectID)
	if err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "读取语言清单失败，按已变更处理")
	}
	rows := parseLocaleRows(form)
	req := &projectdto.LocalesSaveReq{ProjectID: projectID, Locales: make([]projectdto.LocaleItem, 0, len(rows))}
	for _, r := range rows {
		enabled := r.Enabled
		req.Locales = append(req.Locales, projectdto.LocaleItem{
			Lang: r.Lang, IsDefault: r.IsDefault, Enabled: &enabled,
		})
	}

	modeRaw := strings.TrimSpace(form.LangURLMode)
	modeChanged := false
	if modeRaw != "" {
		mode, merr := i18n.ParseSiteLangURLMode(modeRaw)
		if merr != nil {

			projectJump(c, false, projectMsgOf(projectenums.ErrLangURLModeInvalid, "语言 URL 方案取值非法（可选 off / default_plain / all_prefix）"))
			return
		}

		current, cerr := h.projects.SiteLangURLMode(c.Request().Context(), projectID)
		if cerr != nil {

			logger.Scene("settings").With("project", projectID).
				Error(cerr, "读取当前语言 URL 方案失败，本次保存按已变更处理")
			current = ""
		}
		if strings.TrimSpace(current) == "" {
			current = string(i18n.DefaultSiteLangURLMode())
		}
		if mode != i18n.SiteLangURLMode(strings.TrimSpace(current)) {
			modeChanged = true
		}
		if err := h.saveLangURLMode(c.Request().Context(), projectID, mode); err != nil {
			projectJump(c, false, projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err))
			return
		}
	}
	after, err := h.projects.SaveLocales(c.Request().Context(), req)
	if err != nil {

		logger.Scene("settings").With("project", projectID).Error(err, "保存语言清单失败")
		data := h.buildSiteSettingsData(c, projectID)
		data.Locales = rows
		data.LocaleError = siteSettingsLocalesInval
		pageview.RenderPage(c, SiteSettingsPageTemplate, data)
		return
	}
	h.markPagesStaleForLocaleChange(c.Request().Context(), projectID, before, after)
	if modeChanged {

		if h.pages != nil {
			if serr := h.pages.MarkStaleForI18n(c.Request().Context()); serr != nil {
				logger.Scene("settings").With("project", projectID).Error(serr, "语言 URL 方案变更后标记全站待重建失败")
			}
		}
	}
	projectJump(c, true, localesSavedMsg)
}

func (h *siteSettingsAdminHandle) saveLangURLMode(ctx context.Context, projectID string, mode i18n.SiteLangURLMode) error {
	project, err := h.projects.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil || project == nil {
		if err == nil {
			err = fmt.Errorf("站点工程不存在: %s", projectID)
		}
		return err
	}

	obj := map[string]json.RawMessage{}
	if len(project.Settings) > 0 {
		if err := json.Unmarshal(project.Settings, &obj); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(string(mode))
	if err != nil {
		return err
	}
	obj["langURLMode"] = encoded
	settingsJSON, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	if _, err := h.projects.Update(ctx, &projectcontract.UpdateReq{ID: projectID, Name: project.Name, Settings: settingsJSON}); err != nil {
		return err
	}
	return nil
}

func (h *siteSettingsAdminHandle) markPagesStaleForLocaleChange(ctx context.Context, projectID string, before, after []projectdto.LocaleResp) {
	if localesEqual(before, after) {
		return
	}
	if h.pages == nil {
		return
	}
	if err := h.pages.MarkStaleForI18n(ctx); err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "语言清单变更后标记全站待重建失败")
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
