package l10nhttp

import (
	"strings"

	l10ndto "go_wp/internal/module/l10n/dto"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// RolePreview 读取已保存的一个字段，生成市场文案候选。
func (h *Handle) RolePreview(c *web.Ctx) (any, error) {
	req, err := binding.Form[l10ndto.RolePreviewReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewRole(c.Context(), *req)
}

// TranslationsAI 是 AI 预译动作入口：enqueue（单条/批量）、approve、cancel。
func (h *Handle) TranslationsAI(c *web.Ctx) (any, error) {
	req, err := binding.Form[l10ndto.AIReq](c)
	if err != nil {
		return nil, err
	}
	return h.runAI(c, *req)
}

// runAI 把动作分派到同一份 l10n 服务，控制器只做协议适配。
func (h *Handle) runAI(c *web.Ctx, req l10ndto.AIReq) (l10ndto.OpResult, error) {
	ctx := c.Context()
	syncParam := strings.Join(mergeL10nSyncValues(req.Sync, req.Syncs), ",")
	switch strings.TrimSpace(req.Action) {
	case "approve":
		n, err := h.svc.ApproveBatch(ctx, req.ProjectID, req.EntityType, req.Lang, req.Keyword, syncParam, req.Draft, 0)
		if err != nil {
			return l10ndto.OpResult{}, err
		}
		return l10ndto.OpResult{Count: n, Message: "l10nOpApproved"}, nil
	case "cancel":
		n, err := h.svc.CancelEntity(ctx, req.ProjectID, req.EntityType, req.EntityID)
		if err != nil {
			return l10ndto.OpResult{}, err
		}
		return l10ndto.OpResult{Count: int(n), Message: "l10nOpCanceled"}, nil
	default:
		return h.enqueueAI(c, req)
	}
}

// enqueueAI 单条或按筛选批量派发。
func (h *Handle) enqueueAI(c *web.Ctx, req l10ndto.AIReq) (l10ndto.OpResult, error) {
	ctx := c.Context()
	syncParam := strings.Join(mergeL10nSyncValues(req.Sync, req.Syncs), ",")
	if req.Mode == "batch" {
		n, err := h.svc.EnqueueBatch(ctx, req.ProjectID, req.EntityType, req.Lang, req.Keyword, syncParam, req.Draft, 0)
		if err != nil {
			return l10ndto.OpResult{}, err
		}
		return l10ndto.OpResult{Count: n, Message: "l10nOpQueued"}, nil
	}
	opts := l10nservice.EnqueueOptions{SlotPath: req.SlotPath}
	if strings.TrimSpace(req.Lang) != "" {
		opts.Langs = []string{req.Lang}
	}
	n, err := h.svc.EnqueueEntity(ctx, req.ProjectID, req.EntityType, req.EntityID, opts)
	if err != nil {
		return l10ndto.OpResult{}, err
	}
	return l10ndto.OpResult{Count: n, Message: "l10nOpQueued"}, nil
}

// TranslationsSettings 保存工程级 AI 预译开关与限额，回刷设置片段。
func (h *Handle) TranslationsSettings(c *web.Ctx) (any, error) {
	req, err := binding.Form[l10ndto.SettingsReq](c)
	if err != nil {
		return nil, err
	}
	setting, err := h.svc.SaveSettings(c.Context(), l10nservice.SettingsInput{
		ProjectID: req.ProjectID, AutoTranslate: req.AutoTranslate == 1,
		ProviderKey: req.ProviderKey, Model: req.Model,
		MaxConcurrency: req.MaxConcurrency, BatchLimit: req.BatchLimit,
		ExpectedVersion: req.ExpectedVersion,
	})
	if err != nil {
		return nil, err
	}
	return l10ndto.SettingView{
		ProjectID: setting.ProjectID, AutoTranslate: setting.AutoTranslate,
		ProviderKey: setting.ProviderKey, Model: setting.Model,
		MaxConcurrency: setting.MaxConcurrency, BatchLimit: setting.BatchLimit, Version: setting.Version,
	}, nil
}
