package fxhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	fxcontract "go_wp/internal/module/fx/contract"
	fxdto "go_wp/internal/module/fx/dto"
	fxenums "go_wp/internal/module/fx/enums"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// FxSettingsPageTemplate 是「币种与汇率」设置页模板。
const FxSettingsPageTemplate = "admin/system/fx_settings.html"

// FxRateFormTemplate 是「手工新增汇率」抽屉片段。
const FxRateFormTemplate = "admin/system/drawers/fx_rate_form.html"

// PageService 是设置页需要的服务能力：服务聚合整页数据，控制器只渲染。
type PageService interface {
	fxcontract.Service
	SettingsPageData(ctx context.Context, q *fxdto.SettingsQuery) (*fxdto.SettingsPageResp, error)
	RateFormData(ctx context.Context, projectID, quote string) (*fxdto.RateFormResp, error)
}

type fxSettingsHandle struct {
	svc PageService
}

func NewFxSettingsHandle(svc PageService) *fxSettingsHandle {
	return &fxSettingsHandle{svc: svc}
}

// FxSettingsPage 渲染「币种与汇率」设置页。
func (h *fxSettingsHandle) FxSettingsPage(c *gin.Context) {
	q, err := binding.ParseQuery[fxdto.SettingsQuery](c)
	if err != nil {
		pageview.FailParam(c, "fx")
		return
	}
	data, serr := h.svc.SettingsPageData(c.Request.Context(), q)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "fx", serr)
		return
	}
	pageview.RenderPage(c, FxSettingsPageTemplate, data)
}

// FxRateForm 渲染手工新增汇率抽屉。
func (h *fxSettingsHandle) FxRateForm(c *gin.Context) {
	q, err := binding.ParseQuery[fxdto.SettingsQuery](c)
	if err != nil {
		pageview.FailParam(c, "fx")
		return
	}
	data, serr := h.svc.RateFormData(c.Request.Context(), q.Project, q.Quote)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "fx", serr)
		return
	}
	pageview.RenderFragment(c, FxRateFormTemplate, data)
}

// SaveSettings 保存卡片 1（同步参数）。
func (h *fxSettingsHandle) SaveSettings(c *gin.Context) {
	form, err := binding.ParseForm[fxdto.SaveSettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "fx", fxenums.Err(fxenums.ErrCodeInvalid))
		return
	}
	_, serr := h.svc.SaveSettings(c.Request.Context(), saveSettingsReq(c, form))
	if serr != nil {
		pageview.FailScene(c, "fx", serr)
		return
	}
	pageview.Success(c)
}

// AddRate 手工追加一条汇率（卡片 2 抽屉）。
func (h *fxSettingsHandle) AddRate(c *gin.Context) {
	form, err := binding.ParseForm[fxdto.AddRateForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "fx", fxenums.Err(fxenums.ErrCodeInvalid))
		return
	}
	_, serr := h.svc.AddManualRate(c.Request.Context(), &fxcontract.AddManualRateReq{
		ProjectID: strings.TrimSpace(form.ProjectID), Base: form.BaseCode, Quote: form.QuoteCode,
		Rate: strings.TrimSpace(form.Rate), EffectiveAt: strings.TrimSpace(form.EffectiveAt),
		OperatorID: operatorIDOf(c), OperatorName: builtin.OperatorName(c),
	})
	if serr != nil {
		pageview.FailScene(c, "fx", serr)
		return
	}
	pageview.Success(c)
}

// ResolvePending 确认 / 忽略一条待确认汇率（卡片 3）。
func (h *fxSettingsHandle) ResolvePending(c *gin.Context) {
	form, err := binding.ParseForm[fxdto.ResolvePendingForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "fx", fxenums.Err(fxenums.ErrCodeInvalid))
		return
	}
	serr := h.svc.ResolvePending(c.Request.Context(), &fxcontract.ResolvePendingReq{
		ProjectID: strings.TrimSpace(form.ProjectID), LogID: strings.TrimSpace(form.LogID),
		Approve: form.Approve == "1", OperatorID: operatorIDOf(c), OperatorName: builtin.OperatorName(c),
	})
	if serr != nil {
		pageview.FailScene(c, "fx", serr)
		return
	}
	pageview.Success(c)
}

func saveSettingsReq(c *gin.Context, form *fxdto.SaveSettingsForm) *fxcontract.SaveSettingsReq {
	return &fxcontract.SaveSettingsReq{
		ProjectID:             strings.TrimSpace(form.ProjectID),
		AutoSyncEnabled:       form.AutoSyncEnabled == "1",
		Provider:              strings.TrimSpace(form.Provider),
		DeviationThresholdPct: atoiOr(form.DeviationThresholdPct, 20),
		StaleAlertDays:        atoiOr(form.StaleAlertDays, 3),
		BlockOnStale:          form.BlockOnStale == "1",
		OperatorID:            operatorIDOf(c), OperatorName: builtin.OperatorName(c),
	}
}

func operatorIDOf(c *gin.Context) string {
	return strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
}

func atoiOr(raw string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return v
	}
	return fallback
}
