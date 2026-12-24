package fxhttp

import (
	"context"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	fxcontract "go_wp/internal/module/fx/contract"
	fxdto "go_wp/internal/module/fx/dto"
	fxenums "go_wp/internal/module/fx/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// PageService 是设置页需要的服务能力：服务聚合整页数据，控制器只渲染。
type PageService interface {
	fxcontract.Service
	SettingsPageData(ctx context.Context, q *fxdto.SettingsQuery) (*fxdto.SettingsPageResp, error)
	RateFormData(ctx context.Context, projectID, base, quote string) (*fxdto.RateFormResp, error)
}

type fxSettingsHandle struct {
	svc PageService
}

func NewFxSettingsHandle(svc PageService) *fxSettingsHandle {
	return &fxSettingsHandle{svc: svc}
}

// FxSettingsPage 渲染「币种与汇率」设置页。
func (h *fxSettingsHandle) FxSettingsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[fxdto.SettingsQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.SettingsPageData(c.Request().Context(), q))
}

// FxRateForm 渲染手工新增汇率抽屉。
func (h *fxSettingsHandle) FxRateForm(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[fxdto.SettingsQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.RateFormData(c.Request().Context(), q.Project, q.Base, q.Quote))
}

// SaveSettings 保存卡片 1（同步参数）。
func (h *fxSettingsHandle) SaveSettings(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[fxdto.SaveSettingsForm](c)
	if err != nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	_, err = h.svc.SaveSettings(c.Request().Context(), saveSettingsReq(c, form))
	return web.Done(err)
}

// AddRate 手工追加一条汇率（卡片 2 抽屉）。
func (h *fxSettingsHandle) AddRate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[fxdto.AddRateForm](c)
	if err != nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	_, err = h.svc.AddManualRate(c.Request().Context(), &fxcontract.AddManualRateReq{
		ProjectID: strings.TrimSpace(form.ProjectID), Base: form.BaseCode, Quote: form.QuoteCode,
		Rate: strings.TrimSpace(form.Rate), EffectiveAt: strings.TrimSpace(form.EffectiveAt),
		OperatorID: operatorIDOf(c), OperatorName: builtin.OperatorName(c),
	})
	return web.Done(err)
}

// ResolvePending 确认 / 忽略一条待确认汇率（卡片 3）。
func (h *fxSettingsHandle) ResolvePending(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[fxdto.ResolvePendingForm](c)
	if err != nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	return web.Done(h.svc.ResolvePending(c.Request().Context(), &fxcontract.ResolvePendingReq{
		ProjectID: strings.TrimSpace(form.ProjectID), LogID: strings.TrimSpace(form.LogID),
		Approve: form.Approve == "1", OperatorID: operatorIDOf(c), OperatorName: builtin.OperatorName(c),
	}))
}

func saveSettingsReq(c *web.Ctx, form *fxdto.SaveSettingsForm) *fxcontract.SaveSettingsReq {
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

func operatorIDOf(c *web.Ctx) string {
	return strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
}

func atoiOr(raw string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return v
	}
	return fallback
}
