package projecthttp

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	pagecontract "go_wp/internal/module/page/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/internal/siteurl"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pathkit"
	pageview "go_wp/pkg/view"
)

const (
	SiteSettingsPageTemplate = "admin/project/settings"

	LocaleRowsFragmentTemplate = "admin/partials/locale_rows"
)

const (
	siteSettingsMsgTitle = "MsgSiteSettingsTitle"

	siteSettingsLocalesInval = "MsgSiteLocalesInvalid"

	siteLocalesSavedFallback = "语言清单已保存。"
)

type urlPatternRow struct {
	Kind    string
	Label   string
	Value   string
	Default string
	// Field 是该种类在表单里的**静态**控件名（urlPattern_<kind>）。
	// 模板直接读它，不拼字符串；这样字段门禁能静态对账，也不需要运行时拼键。
	Field string
}

func buildURLPatternRows(configured map[string]string) []urlPatternRow {
	rows := make([]urlPatternRow, 0, len(siteurl.KnownKinds))
	for _, k := range siteurl.KnownKinds {
		rows = append(rows, urlPatternRow{
			Kind:    k.Kind,
			Label:   k.Label,
			Value:   strings.TrimSpace(configured[k.Kind]),
			Default: siteurl.PatternOf(k.Kind, nil),
			Field:   "urlPattern_" + k.Kind,
		})
	}
	return rows
}

type siteSettingsData struct {
	Title        string
	Menu         string
	Projects     []projectcontract.ProjectResp
	Selected     string
	Name         string
	SiteName     string
	SiteDesc     string
	ContactEmail string

	GA4MeasurementID string

	SearchConsoleVerification string

	HeadScripts string

	BodyScripts string

	HeadScriptsError string
	BodyScriptsError string

	NotFoundHTML string

	ShippingBaseFeeYuan       string
	ShippingFreeThresholdYuan string

	URLPatterns []urlPatternRow

	Locales []localeRow

	LocaleError string

	IndexNowKey string

	LangURLOffWarning bool

	LangURLMode string

	Err projectMsg

	LangOptions []sysconfigcontract.DictOption
}

type siteSettingsAdminHandle struct {
	projects projectcontract.ProjectService
	pages    pagecontract.PageService

	dict sysconfigcontract.DictReader
}

func NewSiteSettingsAdminHandle(projects projectcontract.ProjectService, pages pagecontract.PageService, dict sysconfigcontract.DictReader) *siteSettingsAdminHandle {
	return &siteSettingsAdminHandle{projects: projects, pages: pages, dict: dict}
}

func (h *siteSettingsAdminHandle) SiteSettings(c *gin.Context) {
	query, err := binding.ParseQuery[projectdto.SiteSettingsQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, projectErrScene, err)
		return
	}
	data := h.buildSiteSettingsData(c, strings.TrimSpace(query.Project))
	pageview.RenderPage(c, SiteSettingsPageTemplate, data)
}

func (h *siteSettingsAdminHandle) buildSiteSettingsData(c *gin.Context, selected string) *siteSettingsData {
	data := &siteSettingsData{Title: siteSettingsMsgTitle, Menu: "settings"}
	projects, err := h.projects.List(c.Request.Context())
	if err != nil {

		data.Err = projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err)
		return data
	}
	data.Projects = projects
	data.Selected = selected
	if data.Selected == "" && len(projects) > 0 {
		data.Selected = projects[0].ID
	}

	if h.dict != nil {
		if opts, derr := h.dict.ListDictOptions(c.Request.Context(), "language"); derr == nil {
			data.LangOptions = opts
		}
	}
	if data.Selected != "" {
		h.fillProjectSettings(c, data)
	}
	return data
}

func (h *siteSettingsAdminHandle) fillProjectSettings(c *gin.Context, data *siteSettingsData) {
	project, err := h.projects.Detail(c.Request.Context(), &projectcontract.DetailReq{ID: data.Selected})
	if err != nil || project == nil {
		logger.Scene("settings").With("project", data.Selected).Error(err, "读取站点工程失败")
		return
	}
	data.Name = project.Name

	fields := projectcontract.ParseSiteSettings(project.Settings)
	data.SiteName = fields.SiteName
	data.SiteDesc = fields.SiteDesc
	data.ContactEmail = fields.ContactEmail
	data.GA4MeasurementID = fields.GA4MeasurementID
	data.SearchConsoleVerification = fields.SearchConsoleVerification

	data.HeadScripts = fields.HeadScripts
	data.BodyScripts = fields.BodyScripts
	data.IndexNowKey = fields.IndexNowKey
	data.NotFoundHTML = fields.NotFoundHTML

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

func langURLOffWarning(mode string, rows []localeRow) bool {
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

// siteURLPatterns 校验并归一站点设置表单里的 URL 规则（urlPattern_<kind>）。
//
// 字段表由 DTO 显式声明（种类是编译期常量），这里只做校验与归一；
// 校验走 siteurl 的正式入口，不在控制器里重写规则。
func siteURLPatterns(values map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for _, k := range siteurl.KnownKinds {
		raw := strings.TrimSpace(values[k.Kind])
		if raw == "" {
			continue
		}
		if perr := siteurl.ValidatePattern(raw); perr != nil {
			return nil, perr
		}
		out[k.Kind] = pathkit.NormalizeSitePath(raw)
	}
	return out, nil
}

func (h *siteSettingsAdminHandle) SaveSiteSettings(c *gin.Context) {
	form, err := binding.ParseForm[projectdto.SiteSettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	name := strings.TrimSpace(form.Name)

	if projectID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrProjectRequired, "请先选择要操作的站点工程"),
			backpath.FromRequest(c.Request.URL.Query(), "/admin/settings", "/admin", "project"), siteSettingsBackMsg)
		return
	}
	back := siteSettingsBack(c)
	if name == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrSiteSettingsNameRequired, "工程与站点名称不能为空"),
			back, siteSettingsBackMsg)
		return
	}

	project, err := h.projects.Detail(c.Request.Context(), &projectcontract.DetailReq{ID: projectID})
	if err != nil || project == nil {

		if err != nil {
			logger.Scene("settings").With("project", projectID).Error(err, "读取站点工程失败")
		}

		projectJump(c, false, projectMsgOf(projectenums.ErrProjectNotFound, "站点工程不存在"),
			backpath.FromRequest(c.Request.URL.Query(), "/admin/settings", "/admin", "project"), siteSettingsBackMsg)
		return
	}

	patterns, patErr := siteURLPatterns(form.URLPatterns())
	if patErr != nil {
		projectJump(c, false, projectErrMsg(c, "site_settings", projectenums.ErrProjectInternal, patErr),
			back, siteSettingsBackMsg)
		return
	}
	ga4ID := ""
	if raw := strings.TrimSpace(form.GA4MeasurementID); raw != "" {
		id, ok := builder.NormalizeGA4MeasurementID(raw)
		if !ok {
			projectJump(c, false, projectMsgOf(projectenums.ErrGA4IDInvalid, "GA4 测量 ID 格式不合法（形如 G-XXXXXXXXXX，只允许字母与数字）"),
				back, siteSettingsBackMsg)
			return
		}
		ga4ID = id
	}

	searchConsoleToken := ""
	if raw := strings.TrimSpace(form.SearchConsoleVerification); raw != "" {
		token, ok := builder.NormalizeSearchConsoleVerification(raw)
		if !ok {
			projectJump(c, false, projectMsgOf(projectenums.ErrGSCVerificationInvalid, "Search Console 验证 token 格式不合法（base64url：字母、数字、- 与 _，8~128 位）"),
				back, siteSettingsBackMsg)
			return
		}
		searchConsoleToken = token
	}

	rawHead := strings.TrimSpace(form.HeadScripts)
	rawBody := strings.TrimSpace(form.BodyScripts)
	headScripts, headOK := builder.NormalizeHeadScripts(rawHead)
	bodyScripts, bodyOK := builder.NormalizeBodyScripts(rawBody)
	if (rawHead != "" && !headOK) || (rawBody != "" && !bodyOK) {
		data := h.buildSiteSettingsData(c, projectID)
		data.HeadScripts = rawHead
		data.BodyScripts = rawBody
		if rawHead != "" && !headOK {
			data.HeadScriptsError = projectenums.SiteSettingsHeadScriptsInvalid
		}
		if rawBody != "" && !bodyOK {
			data.BodyScriptsError = projectenums.SiteSettingsBodyScriptsInvalid
		}
		pageview.RenderPage(c, SiteSettingsPageTemplate, data)
		return
	}

	baseCents, baseErr := projectdto.ParseYuanToCents(form.ShippingBaseFee)
	if baseErr != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrShippingBaseFeeInvalid, "基础运费金额不合法（负数 / 非数字 / 超上限）"),
			back, siteSettingsBackMsg)
		return
	}
	thresholdCents, thresholdErr := projectdto.ParseYuanToCents(form.ShippingFreeThreshold)
	if thresholdErr != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrShippingFreeThresholdInvalid, "满额免运费门槛金额不合法（同上）"),
			back, siteSettingsBackMsg)
		return
	}

	if _, nerr := projectdto.NormalizeShippingPolicy(baseCents, thresholdCents); nerr != nil {
		projectJump(c, false, projectMsgOf(projectenums.ErrShippingFreeThresholdInvalid, "满额免运费门槛金额不合法（同上）"),
			back, siteSettingsBackMsg)
		return
	}

	notFoundHTML := strings.TrimSpace(form.NotFoundHTML)
	if len(notFoundHTML) > maxNotFoundHTMLLen {
		projectJump(c, false, projectMsgOf(projectenums.ErrNotFoundHTMLTooLong, "自定义 404 页内容过长（上限 32 KiB）"),
			back, siteSettingsBackMsg)
		return
	}
	settingsJSON, err := mergeSiteSettings(project.Settings, projectcontract.SiteSettings{
		SiteName:         strings.TrimSpace(form.SiteName),
		SiteDesc:         strings.TrimSpace(form.SiteDesc),
		ContactEmail:     strings.TrimSpace(form.ContactEmail),
		GA4MeasurementID: ga4ID,

		SearchConsoleVerification: searchConsoleToken,
		IndexNowKey:               strings.TrimSpace(form.IndexNowKey),

		HeadScripts:  headScripts,
		BodyScripts:  bodyScripts,
		NotFoundHTML: notFoundHTML,
		URLPatterns:  patterns,

		ShippingBaseFee:       baseCents,
		ShippingFreeThreshold: thresholdCents,
	})
	if err != nil {
		projectJump(c, false, projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err),
			back, siteSettingsBackMsg)
		return
	}

	settingsChanged := siteSettingsDiffer(project.Settings, settingsJSON)
	if _, err := h.projects.Update(c.Request.Context(), &projectcontract.UpdateReq{
		ID: projectID, Name: name, Settings: settingsJSON,
	}); err != nil {
		projectJump(c, false, projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err),
			back, siteSettingsBackMsg)
		return
	}

	h.markPagesStaleForSiteSettingsChange(c.Request.Context(), projectID, settingsChanged)
	projectJump(c, true, siteSettingsSavedMsg, back, siteSettingsBackMsg)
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

	if err := setString("headScripts", fields.HeadScripts); err != nil {
		return nil, err
	}
	if err := setString("bodyScripts", fields.BodyScripts); err != nil {
		return nil, err
	}
	if err := setString("notFoundHtml", fields.NotFoundHTML); err != nil {
		return nil, err
	}
	return json.Marshal(obj)
}

type localeRow struct {
	Lang      string
	IsDefault bool
	Enabled   bool
}

func (h *siteSettingsAdminHandle) localeRowsOf(c *gin.Context, projectID string) []localeRow {
	if h.projects == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	rows, err := h.projects.ListLocales(c.Request.Context(), projectID)
	if err != nil {
		logger.Scene("settings").With("project", projectID).Error(err, "读取语言清单失败")
		return nil
	}
	out := make([]localeRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, localeRow{Lang: r.Lang, IsDefault: r.IsDefault, Enabled: r.Enabled})
	}
	return out
}

func parseLocaleRows(form *projectdto.LocalesForm) []localeRow {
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
	rows := make([]localeRow, 0, len(form.Langs))
	for i, lang := range form.Langs {
		rows = append(rows, localeRow{
			Lang:      strings.TrimSpace(lang),
			IsDefault: i == defaultIdx,
			Enabled:   enabled[i],
		})
	}
	return rows
}

func (h *siteSettingsAdminHandle) LocaleRowsFragment(c *gin.Context) {
	form, err := binding.ParseForm[projectdto.LocalesForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	rows := parseLocaleRows(form)
	switch strings.TrimSpace(form.Action) {
	case "add":
		lang := strings.TrimSpace(form.NewLang)
		rows = append(rows, localeRow{Lang: lang, Enabled: true})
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

func (h *siteSettingsAdminHandle) SaveSiteLocales(c *gin.Context) {
	form, err := binding.ParseForm[projectdto.LocalesForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	if projectID == "" {
		projectJump(c, false, projectMsgOf(projectenums.ErrProjectRequired, "请先选择要操作的站点工程"),
			backpath.FromRequest(c.Request.URL.Query(), "/admin/settings", "/admin", "project"), siteSettingsBackMsg)
		return
	}
	back := siteSettingsBack(c)

	before, err := h.projects.ListLocales(c.Request.Context(), projectID)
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

			projectJump(c, false, projectMsgOf(projectenums.ErrLangURLModeInvalid, "语言 URL 方案取值非法（可选 off / default_plain / all_prefix）"),
				back, siteSettingsBackMsg)
			return
		}

		current, cerr := h.projects.SiteLangURLMode(c.Request.Context(), projectID)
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
		if err := h.saveLangURLMode(c.Request.Context(), projectID, mode); err != nil {
			projectJump(c, false, projectErrMsg(c, "settings", projectenums.ErrProjectInternal, err),
				back, siteSettingsBackMsg)
			return
		}
	}
	after, err := h.projects.SaveLocales(c.Request.Context(), req)
	if err != nil {

		logger.Scene("settings").With("project", projectID).Error(err, "保存语言清单失败")
		data := h.buildSiteSettingsData(c, projectID)
		data.Locales = rows
		data.LocaleError = siteSettingsLocalesInval
		pageview.RenderPage(c, SiteSettingsPageTemplate, data)
		return
	}
	h.markPagesStaleForLocaleChange(c.Request.Context(), projectID, before, after)
	if modeChanged {

		if h.pages != nil {
			if serr := h.pages.MarkStaleForI18n(c.Request.Context()); serr != nil {
				logger.Scene("settings").With("project", projectID).Error(serr, "语言 URL 方案变更后标记全站待重建失败")
			}
		}
	}
	projectJump(c, true, localesSavedMsg, back, siteSettingsBackMsg)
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

func siteSettingsBack(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), "/admin/settings", "/admin", "project", siteSettingsBackKeys...)
}

var siteSettingsBackKeys = []string{"project"}

var siteSettingsBackMsg = projectMsg{Key: siteSettingsMsgTitle, Fallback: "站点设置"}

var (
	siteSettingsSavedMsg = projectMsg{Key: projectenums.MsgSiteSettingsSaved, Fallback: "站点设置已保存"}

	localesSavedMsg = projectMsg{Key: projectenums.SiteLocalesSaved, Fallback: siteLocalesSavedFallback}

	themeSettingsSavedMsg = projectMsg{Key: projectenums.ThemeSettingsOKSaved, Fallback: themeSettingsSavedTextFallback}
)
