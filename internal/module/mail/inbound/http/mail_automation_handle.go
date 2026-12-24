package mailhttp

import (
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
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
func (h *Handle) MailAutomationPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ListAutomations(c.Request().Context(), &maildto.AutomationListReq{
		Page: mailservice.ListPageNumber(q.Page), PageSize: mailAutomationPageSize,
	})
	if err != nil {
		return nil, err
	}
	return c.View(AutomationPageTemplate, data), nil
}

// MailAutomationStatus 切换自动化流程状态（HTML 片段出口）。
func (h *Handle) MailAutomationStatus(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailAutomationStatusForm](c)
	if err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	status := strings.TrimSpace(form.Status)
	if err := h.svc.SetAutomationStatus(c.Request().Context(), &maildto.SetAutomationStatusReq{
		ID: mailIDOfText(form.ID), Status: status,
	}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationDelete 删除自动化流程（HTML 片段出口）。
func (h *Handle) MailAutomationDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.DeleteAutomation(c.Request().Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationsBulkDelete 批量删除自动化流程（HTML 片段出口）。
func (h *Handle) MailAutomationsBulkDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDsForm](c)
	if err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	if _, err := h.svc.DeleteAutomations(c.Request().Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationRunDetail 渲染自动化运行详情页。
func (h *Handle) MailAutomationRunDetail(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.NoticeRunIDRequired)
	}
	detail, err := h.svc.AutomationRunDetail(c.Request().Context(), q.ID)
	if err != nil {
		return nil, err
	}
	return c.View(AutomationRunPageTemplate, &maildto.AutomationRunPageResp{D: detail}), nil
}

// MailAutomationTick 推进一次到期运行（HTML 片段出口）。
func (h *Handle) MailAutomationTick(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	if _, err := binding.ParseForm[maildto.MailAutomationTickForm](c); err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.EnqueueDueRuns(c.Request().Context(), 500); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationRunsPage 渲染自动化运行列表页。
func (h *Handle) MailAutomationRunsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[maildto.AutomationRunQuery](c)
	if err != nil {
		return nil, err
	}
	runs, err := h.svc.ListAutomationRuns(c.Request().Context(), &maildto.AutomationRunListReq{
		AutomationID: q.ID, Statuses: q.RunStatuses,
		Page: mailservice.ListPageNumber(q.Page), PageSize: mailAutomationRunsPageSize,
	})
	if err != nil {
		return nil, err
	}
	runs.FilterID = q.AutomationID
	return c.View(AutomationRunsPageTemplate, runs), nil
}

// MailAutomationCanvas 按请求选择新草稿或已保存流程，并加载画布所需的元数据。
func (h *Handle) MailAutomationCanvas(c *web.Ctx) (web.Result, error) {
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
	return c.View(AutomationCanvasTemplate, &maildto.AutomationCanvasPageResp{
		A: item, NodesJSON: string(nodesJSON), MetaJSON: string(metaJSON),
		IsNew: meta.IsNew, HasMarketingAccount: meta.HasMarketingAccount,
		Triggers: mailenums.AutomationTriggers, NodeTypes: mailenums.AutomationNodeTypes,
		FrequencyEveryTime: everyTime, FrequencyOnce: once,
	}), nil
}
