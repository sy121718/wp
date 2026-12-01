package fxhttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	fxcontract "go_wp/internal/module/fx/contract"
	fxenums "go_wp/internal/module/fx/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// FxSettingsPageTemplate 是「币种与汇率」设置页模板。
const FxSettingsPageTemplate = "admin/system/fx_settings.html"

// FxRateFormTemplate 是「手工新增汇率」抽屉片段。
const FxRateFormTemplate = "admin/system/fx_rate_form.html"

// FxRateForm 渲染手工新增汇率抽屉。
func (h *fxSettingsHandle) FxRateForm(c *gin.Context) {
	q, err := binding.ParseQuery[settingsQuery](c)
	if err != nil {
		pageview.FailParam(c, "fx")
		return
	}
	base, _ := h.svc.BaseCurrency(c.Request.Context(), strings.TrimSpace(q.Project))
	quote := strings.ToUpper(strings.TrimSpace(q.Quote))
	if quote == "" {
		quote = "USD"
	}
	pageview.RenderFragment(c, FxRateFormTemplate, gin.H{
		"Project": strings.TrimSpace(q.Project),
		"Base":    base,
		"Quote":   quote,
	})
}

const fxSettingsPath = "/admin/system/fx"

// settingsQuery 是设置页查询参数。
type settingsQuery struct {
	Project string `form:"project"`
	Base    string `form:"base"`
	Quote   string `form:"quote"`
}

// saveSettingsForm 是卡片 1 的保存表单。
type saveSettingsForm struct {
	ProjectID             string `form:"projectId"`
	AutoSyncEnabled       string `form:"autoSyncEnabled"`
	Provider              string `form:"provider"`
	DeviationThresholdPct string `form:"deviationThresholdPct"`
	StaleAlertDays        string `form:"staleAlertDays"`
	BlockOnStale          string `form:"blockOnStale"`
}

// addRateForm 是卡片 2 的「手工新增汇率」抽屉表单。
type addRateForm struct {
	ProjectID   string `form:"projectId"`
	BaseCode    string `form:"baseCode"`
	QuoteCode   string `form:"quoteCode"`
	Rate        string `form:"rate"`
	EffectiveAt string `form:"effectiveAt"`
}

// resolvePendingForm 是卡片 3 的确认 / 忽略表单。
type resolvePendingForm struct {
	ProjectID string `form:"projectId"`
	LogID     string `form:"logId"`
	Approve   string `form:"approve"`
}

type fxSettingsHandle struct {
	svc      fxcontract.Service
	projects projectcontract.ProjectLister
}

func NewFxSettingsHandle(svc fxcontract.Service, projects projectcontract.ProjectLister) *fxSettingsHandle {
	return &fxSettingsHandle{svc: svc, projects: projects}
}

func (h *fxSettingsHandle) projectsOf(c *gin.Context, projectID string) (
	list []projectcontract.ProjectResp, selected string, err error) {
	list, err = h.projects.List(c.Request.Context())
	if err != nil {
		return nil, "", err
	}
	return list, projectcontract.PickSelected(projectID, list), nil
}

// FxSettingsPage 渲染「币种与汇率」设置页。
func (h *fxSettingsHandle) FxSettingsPage(c *gin.Context) {
	q, err := binding.ParseQuery[settingsQuery](c)
	if err != nil {
		pageview.FailParam(c, "fx")
		return
	}
	list, selected, err := h.projectsOf(c, q.Project)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "fx", err)
		return
	}
	base, _ := h.svc.BaseCurrency(c.Request.Context(), selected)
	quote := strings.ToUpper(strings.TrimSpace(q.Quote))
	if quote == "" {
		quote = "USD"
		if base == "USD" {
			quote = "EUR"
		}
	}
	settings, serr := h.svc.GetSettings(c.Request.Context(), selected)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "fx", serr)
		return
	}
	rates, _ := h.svc.ListRates(c.Request.Context(), &fxcontract.ListRatesReq{
		ProjectID: selected, Base: base, Quote: quote, Limit: 100,
	})
	logs, _ := h.svc.ListSyncLogs(c.Request.Context(), &fxcontract.ListSyncLogsReq{
		ProjectID: selected, Limit: 50,
	})
	audits, _ := h.svc.ListSettingAudits(c.Request.Context(), "", 20)

	pageview.RenderPage(c, FxSettingsPageTemplate, gin.H{
		"Projects":        list,
		"SelectedProject": selected,
		"BaseCurrency":    base,
		"QuoteCurrency":   quote,
		"Settings":        settings,
		"Rates":           rates,
		"SyncLogs":        logs,
		"Audits":          audits,
	})
}

// SaveSettings 保存卡片 1（同步参数）。
func (h *fxSettingsHandle) SaveSettings(c *gin.Context) {
	form, err := binding.ParseForm[saveSettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "fx", fxenums.Err(fxenums.ErrCodeInvalid))
		return
	}
	if _, serr := h.svc.SaveSettings(c.Request.Context(), &fxcontract.SaveSettingsReq{
		ProjectID:             strings.TrimSpace(form.ProjectID),
		AutoSyncEnabled:       form.AutoSyncEnabled == "1",
		Provider:              strings.TrimSpace(form.Provider),
		DeviationThresholdPct: atoiOr(form.DeviationThresholdPct, 20),
		StaleAlertDays:        atoiOr(form.StaleAlertDays, 3),
		BlockOnStale:          form.BlockOnStale == "1",
		OperatorID:            strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10),
		OperatorName:          builtin.OperatorName(c),
	}); serr != nil {
		pageview.FailScene(c, "fx", serr)
		return
	}
	pageview.Success(c)
}

// AddRate 手工追加一条汇率（卡片 2 抽屉）。
func (h *fxSettingsHandle) AddRate(c *gin.Context) {
	form, err := binding.ParseForm[addRateForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "fx", fxenums.Err(fxenums.ErrCodeInvalid))
		return
	}
	if _, serr := h.svc.AddManualRate(c.Request.Context(), &fxcontract.AddManualRateReq{
		ProjectID:    strings.TrimSpace(form.ProjectID),
		Base:         form.BaseCode,
		Quote:        form.QuoteCode,
		Rate:         strings.TrimSpace(form.Rate),
		EffectiveAt:  strings.TrimSpace(form.EffectiveAt),
		OperatorID:   strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10),
		OperatorName: builtin.OperatorName(c),
	}); serr != nil {
		pageview.FailScene(c, "fx", serr)
		return
	}
	pageview.Success(c)
}

// ResolvePending 确认 / 忽略一条待确认汇率（卡片 3）。
func (h *fxSettingsHandle) ResolvePending(c *gin.Context) {
	form, err := binding.ParseForm[resolvePendingForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "fx", fxenums.Err(fxenums.ErrCodeInvalid))
		return
	}
	if serr := h.svc.ResolvePending(c.Request.Context(), &fxcontract.ResolvePendingReq{
		ProjectID:    strings.TrimSpace(form.ProjectID),
		LogID:        strings.TrimSpace(form.LogID),
		Approve:      form.Approve == "1",
		OperatorID:   strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10),
		OperatorName: builtin.OperatorName(c),
	}); serr != nil {
		pageview.FailScene(c, "fx", serr)
		return
	}
	pageview.Success(c)
}

func atoiOr(raw string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return v
	}
	return fallback
}
