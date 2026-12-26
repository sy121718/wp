package mailhttp

import (
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

const (
	mailAutomationPageSize     = 50
	mailAutomationRunsPageSize = 50
)

// MailAutomationPage 渲染自动化流程列表页。
func (h *Handle) MailAutomationPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListAutomations(c.Context(), &maildto.AutomationListReq{
		Page: mailservice.ListPageNumber(q.Page), PageSize: mailAutomationPageSize,
	})
}

// MailAutomationStatus 切换自动化流程状态。
func (h *Handle) MailAutomationStatus(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailAutomationStatusForm](c)
	if err != nil {
		return err
	}

	status := strings.TrimSpace(form.Status)

	return h.svc.SetAutomationStatus(c.Context(), &maildto.SetAutomationStatusReq{
		ID: mailIDOfText(form.ID), Status: status,
	})
}

// MailAutomationDelete 删除自动化流程。
func (h *Handle) MailAutomationDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return err
	}

	return h.svc.DeleteAutomation(c.Context(), mailIDOfText(form.ID))
}

// MailAutomationsBulkDelete 批量删除自动化流程。
func (h *Handle) MailAutomationsBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDsForm](c)
	if err != nil {
		return err
	}

	ids, err := mailservice.NormalizeBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	_, err = h.svc.DeleteAutomations(c.Context(), &maildto.DeleteIDsReq{IDs: ids})
	return err
}

// MailAutomationRunDetail 渲染自动化运行详情页。
func (h *Handle) MailAutomationRunDetail(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.AutomationRunDetail(c.Context(), q.ID)
	if err != nil {
		return nil, err
	}
	return &maildto.AutomationRunPageResp{D: detail}, nil
}

// MailAutomationTick 推进一次到期运行。
func (h *Handle) MailAutomationTick(c *web.Ctx) error {
	_, err := binding.Form[maildto.MailAutomationTickForm](c)
	if err != nil {
		return err
	}

	_, err = h.svc.EnqueueDueRuns(c.Context(), 500)
	return err
}

// MailAutomationRunsPage 渲染自动化运行列表页。
func (h *Handle) MailAutomationRunsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.AutomationRunQuery](c)
	if err != nil {
		return nil, err
	}
	runs, err := h.svc.ListAutomationRuns(c.Context(), &maildto.AutomationRunListReq{
		AutomationID: q.ID, Statuses: q.RunStatuses,
		Page: mailservice.ListPageNumber(q.Page), PageSize: mailAutomationRunsPageSize,
	})
	if err != nil {
		return nil, err
	}
	runs.FilterID = q.AutomationID
	return runs, nil
}

// MailAutomationCanvas 按请求选择新草稿或已保存流程，并加载画布所需的元数据。
func (h *Handle) MailAutomationCanvas(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.AutomationCanvasQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	var item *maildto.AutomationItem
	if q.ID == nil {
		item = h.svc.NewAutomationDraft()
	} else {
		item, err = h.svc.GetAutomation(ctx, *q.ID)
		if err != nil {
			return nil, err
		}
	}
	meta, err := h.svc.AutomationCanvasMeta(ctx, item)
	if err != nil {
		return nil, err
	}
	// 先编码数据岛，避免将模板请求作用域注入节点参数或触发器的 map。
	nodesJSON, err := jsonx.Marshal(item.Nodes)
	if err != nil {
		return nil, err
	}
	metaJSON, err := jsonx.Marshal(meta)
	if err != nil {
		return nil, err
	}
	return &maildto.AutomationCanvasPageResp{
		A: item, NodesJSON: string(nodesJSON), MetaJSON: string(metaJSON),
		IsNew: meta.IsNew, HasMarketingAccount: meta.HasMarketingAccount,
		Triggers: mailenums.AutomationTriggers, NodeTypes: mailenums.AutomationNodeTypes,
	}, nil
}
