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
	// AutomationPageTemplate 是自动化流程列表页模板。
	AutomationPageTemplate = "admin/mail/mail_automation.html"
	// AutomationRunsPageTemplate 是自动化运行列表页模板。
	AutomationRunsPageTemplate = "admin/mail/mail_automation_runs.html"
	// AutomationRunPageTemplate 是自动化运行详情页模板。
	AutomationRunPageTemplate = "admin/mail/mail_automation_run.html"
	// AutomationCanvasTemplate 是流程画布页模板。
	AutomationCanvasTemplate = "admin/mail/mail_automation_canvas.html"

	mailAutomationPageSize     = 50
	mailAutomationRunsPageSize = 50
)

// MailAutomationPage 渲染自动化流程列表页。
func (h *Handle) MailAutomationPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	data, err := h.svc.ListAutomations(ctx, &maildto.AutomationListReq{
		Page: mailservice.ListPageNumber(q.Page), PageSize: mailAutomationPageSize,
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// MailAutomationStatus 切换自动化流程状态。
func (h *Handle) MailAutomationStatus(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailAutomationStatusForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	status := strings.TrimSpace(form.Status)

	ctx := c.Request().Context()
	err = h.svc.SetAutomationStatus(ctx, &maildto.SetAutomationStatusReq{
		ID: mailIDOfText(form.ID), Status: status,
	})
	if err != nil {
		return err
	}

	return nil
}

// MailAutomationDelete 删除自动化流程。
func (h *Handle) MailAutomationDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	err = h.svc.DeleteAutomation(ctx, mailIDOfText(form.ID))
	if err != nil {
		return err
	}

	return nil
}

// MailAutomationsBulkDelete 批量删除自动化流程。
func (h *Handle) MailAutomationsBulkDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDsForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ids, err := mailBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	_, err = h.svc.DeleteAutomations(ctx, &maildto.DeleteIDsReq{IDs: ids})
	if err != nil {
		return err
	}

	return nil
}

// MailAutomationRunDetail 渲染自动化运行详情页。
func (h *Handle) MailAutomationRunDetail(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.NoticeRunIDRequired)
	}
	ctx := c.Request().Context()
	detail, err := h.svc.AutomationRunDetail(ctx, q.ID)
	if err != nil {
		return nil, err
	}
	return &maildto.AutomationRunPageResp{D: detail}, nil
}

// MailAutomationTick 推进一次到期运行。
func (h *Handle) MailAutomationTick(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	_, err := binding.Form[maildto.MailAutomationTickForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	_, err = h.svc.EnqueueDueRuns(ctx, 500)
	if err != nil {
		return err
	}

	return nil
}

// MailAutomationRunsPage 渲染自动化运行列表页。
func (h *Handle) MailAutomationRunsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.AutomationRunQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	runs, err := h.svc.ListAutomationRuns(ctx, &maildto.AutomationRunListReq{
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
	ctx := c.Request().Context()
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
	everyTime, once := h.svc.AutomationFrequencyFacts(item.TriggerFrequency)
	return &maildto.AutomationCanvasPageResp{
		A: item, NodesJSON: string(nodesJSON), MetaJSON: string(metaJSON),
		IsNew: meta.IsNew, HasMarketingAccount: meta.HasMarketingAccount,
		Triggers: mailenums.AutomationTriggers, NodeTypes: mailenums.AutomationNodeTypes,
		FrequencyEveryTime: everyTime, FrequencyOnce: once,
	}, nil
}
