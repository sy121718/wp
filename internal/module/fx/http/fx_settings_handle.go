package fxhttp

import (
	"context"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	fxcontract "go_wp/internal/module/fx/contract"
	fxdto "go_wp/internal/module/fx/dto"
	fxservice "go_wp/internal/module/fx/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type fxSettingsHandle struct {
	svc              *fxservice.Service
	settingsPageData func(ctx context.Context, q *fxdto.SettingsQuery) (*fxdto.SettingsPageResp, error)
	saveSettings     func(ctx context.Context, req *fxcontract.SaveSettingsReq) (*fxcontract.Settings, error)
	addManualRate    func(ctx context.Context, req *fxcontract.AddManualRateReq) (*fxcontract.Rate, error)
	resolvePending   func(ctx context.Context, req *fxcontract.ResolvePendingReq) error
}

func NewFxSettingsHandle(svc *fxservice.Service) *fxSettingsHandle {
	return &fxSettingsHandle{
		svc:              svc,
		settingsPageData: svc.SettingsPageData,
		saveSettings:     svc.SaveSettings,
		addManualRate:    svc.AddManualRate,
		resolvePending:   svc.ResolvePending,
	}
}

// FxSettingsPage 渲染「币种与汇率」设置页。
func (h *fxSettingsHandle) FxSettingsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[fxdto.SettingsQuery](c)
	if err != nil {
		return nil, err
	}

	return h.settingsPageData(c.Context(), q)
}

// FxRateForm 渲染手工新增汇率抽屉。
func (h *fxSettingsHandle) FxRateForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[fxdto.SettingsQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.RateFormData(c.Context(), q.Project, q.Base, q.Quote)
}

// SaveSettings 保存卡片 1（同步参数）。
func (h *fxSettingsHandle) SaveSettings(c *web.Ctx) error {
	form, err := binding.Form[fxdto.SaveSettingsForm](c)
	if err != nil {
		return err
	}

	req := saveSettingsReq(c, form)

	_, err = h.saveSettings(c.Context(), req)
	return err
}

// AddRate 手工追加一条汇率（卡片 2 抽屉）。
func (h *fxSettingsHandle) AddRate(c *web.Ctx) error {
	form, err := binding.Form[fxdto.AddRateForm](c)
	if err != nil {
		return err
	}

	req := &fxcontract.AddManualRateReq{
		ProjectID: strings.TrimSpace(form.ProjectID), Base: form.BaseCode, Quote: form.QuoteCode,
		Rate: strings.TrimSpace(form.Rate), EffectiveAt: strings.TrimSpace(form.EffectiveAt),
		OperatorID: builtin.CurrentUserIDText(c), OperatorName: builtin.OperatorName(c),
	}

	_, err = h.addManualRate(c.Context(), req)
	return err
}

// ResolvePending 确认 / 忽略一条待确认汇率（卡片 3）。
func (h *fxSettingsHandle) ResolvePending(c *web.Ctx) error {
	form, err := binding.Form[fxdto.ResolvePendingForm](c)
	if err != nil {
		return err
	}

	req := &fxcontract.ResolvePendingReq{
		ProjectID: strings.TrimSpace(form.ProjectID), LogID: strings.TrimSpace(form.LogID),
		Approve: form.Approve == "1", OperatorID: builtin.CurrentUserIDText(c), OperatorName: builtin.OperatorName(c),
	}

	return h.resolvePending(c.Context(), req)
}

func saveSettingsReq(c *web.Ctx, form *fxdto.SaveSettingsForm) *fxcontract.SaveSettingsReq {
	return &fxcontract.SaveSettingsReq{
		ProjectID:             strings.TrimSpace(form.ProjectID),
		AutoSyncEnabled:       form.AutoSyncEnabled == "1",
		Provider:              strings.TrimSpace(form.Provider),
		DeviationThresholdPct: atoiOr(form.DeviationThresholdPct, 20),
		StaleAlertDays:        atoiOr(form.StaleAlertDays, 3),
		BlockOnStale:          form.BlockOnStale == "1",
		OperatorID:            builtin.CurrentUserIDText(c), OperatorName: builtin.OperatorName(c),
	}
}

func atoiOr(raw string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return v
	}
	return fallback
}
