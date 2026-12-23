package mailhttp

import (
	mailservice "go_wp/internal/module/mail/service"

	"os"
	"path/filepath"
	"strconv"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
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
func (h *Handle) MailAutomationPage(c *web.Ctx) {
	ctx := c.Request().Context()
	pq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	page := mailservice.ListPageNumber(pq.Page)
	automations, err := h.svc.ListAutomations(ctx, &maildto.AutomationListReq{Page: page, PageSize: mailAutomationPageSize})
	view := &maildto.AutomationListPageResp{}
	if err != nil {
		view.Err = mailErrMsg(c, err)
	} else {
		view.Automations = automations.Items
		view.Pagination = automations.Pagination
	}
	pageview.RenderPage(c, AutomationPageTemplate, view)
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
func (h *Handle) MailAutomationRunDetail(c *web.Ctx) {
	id, hasID := mailQueryID(c)
	if !hasID {
		pageview.FailMessage(c, mailErrScene, mailRunIDRequiredMsg.Key, mailRunIDRequiredMsg.Fallback)
		return
	}
	detail, err := h.svc.AutomationRunDetail(c.Request().Context(), id)
	if err != nil {
		msg := mailErrMsg(c, err)
		pageview.FailMessage(c, mailErrScene, msg.Key, msg.Fallback, msg.Args...)
		return
	}

	pageview.RenderPage(c, AutomationRunPageTemplate, &maildto.AutomationRunPageResp{
		D: detail,
	})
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
func (h *Handle) MailAutomationRunsPage(c *web.Ctx) {
	ctx := c.Request().Context()

	rq, err := binding.ParseQuery[maildto.AutomationRunQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	page := mailservice.ListPageNumber(rq.Page)
	automationID := rq.AutomationID
	runStatuses := utils.MergeTrimmed(rq.RunStatus, rq.RunStatuses)
	runStatusSingle := singleMailQueryString(runStatuses)

	runs, err := h.svc.ListAutomationRuns(ctx, &maildto.AutomationRunListReq{
		AutomationID: reqparams.ParseUint(automationID),
		Status:       runStatusSingle,
		Statuses:     runStatuses,
		Page:         page,
		PageSize:     mailAutomationRunsPageSize,
	})
	view := &maildto.AutomationRunsPageResp{
		Page:       page,
		FilterID:   automationID,
		FilterRun:  runStatusSingle,
		FilterRuns: runStatuses,
		HasFilter:  automationID != "" || len(runStatuses) > 0 || runStatusSingle != "",

		Runs: []any{},
	}
	if err != nil {
		view.Err = mailErrMsg(c, err)
		pageview.RenderPage(c, AutomationRunsPageTemplate, view)
		return
	}

	fillAutomationRunsPageView(view, runs)
	pageview.RenderPage(c, AutomationRunsPageTemplate, view)
}

func singleMailQueryString(vals []string) string {
	if len(vals) == 1 {
		return vals[0]
	}
	return ""
}

func fillAutomationRunsPageView(view *maildto.AutomationRunsPageResp, runs *maildto.AutomationRunListResp) {
	view.Runs = utils.AnySlice(runs.Items)
	view.RunTotal = runs.Total
	view.CountRunning = runs.Counts["running"]
	view.CountWaiting = runs.Counts["waiting"]
	view.CountCompleted = runs.Counts["completed"]
	view.CountFailed = runs.Counts["failed"]
	view.CountStopped = runs.Counts["stopped"]

	view.Pagination = runs.Pagination
	view.Page = runs.Pagination.Page
}

// MailAutomationCanvas 渲染流程画布页。
func (h *Handle) MailAutomationCanvas(c *web.Ctx) {
	item, ok := h.automationForCanvas(c)
	if !ok {
		return
	}
	meta, err := h.svc.AutomationCanvasMeta(c.Request().Context(), item)
	if err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.RenderPage(c, AutomationCanvasTemplate, h.automationCanvasView(meta, item))
}

func automationJsVer() string {
	root := filepath.Join("internal", "templates", "static", "js", "automation")
	var latest int64
	_ = filepath.Walk(root, func(_ string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil || fi.IsDir() || !strings.HasSuffix(fi.Name(), ".js") {
			return nil
		}
		if m := fi.ModTime().Unix(); m > latest {
			latest = m
		}
		return nil
	})
	if latest == 0 {
		return "0"
	}
	return strconv.FormatInt(latest, 10)
}

// triggerOptions 只交值与选中事实；标签由模板按请求语言取词。
func triggerOptions(selected string) []maildto.OptionResp {
	if selected == "" {
		selected = "manual"
	}
	opts := make([]maildto.OptionResp, 0, len(mailenums.AutomationTriggers))
	for _, o := range mailenums.AutomationTriggers {
		opts = append(opts, maildto.OptionResp{Value: o.Value, Selected: o.Value == selected})
	}
	return opts
}

func (h *Handle) automationCanvasView(meta maildto.AutomationCanvasMeta, item *maildto.AutomationItem) *maildto.AutomationCanvasPageResp {
	nodesJSON, merr := json.Marshal(item.Nodes)
	if merr != nil {
		nodesJSON = []byte("[]")
	}

	metaJSON, _ := json.Marshal(meta)
	everyTime, once := h.svc.AutomationFrequencyFacts(item.TriggerFrequency)
	return &maildto.AutomationCanvasPageResp{
		A:                   item,
		NodesJSON:           utils.JsonSafe(string(nodesJSON)),
		MetaJSON:            utils.JsonSafe(string(metaJSON)),
		JSVer:               automationJsVer(),
		Triggers:            triggerOptions(item.TriggerType),
		NodeTypes:           mailenums.AutomationNodeTypes,
		HasMarketingAccount: meta.HasMarketingAccount,
		IsNew:               item.ID == 0,

		FrequencyEveryTime: everyTime,
		FrequencyOnce:      once,
	}
}

func (h *Handle) automationForCanvas(c *web.Ctx) (*maildto.AutomationItem, bool) {
	id, hasID := mailQueryID(c)
	if !hasID {
		return h.svc.NewAutomationDraft(), true
	}
	item, err := h.svc.GetAutomation(c.Request().Context(), id)
	if err != nil {
		if msg := mailErrMsg(c, err); !msg.Empty() {
			pageview.FailMessage(c, mailErrScene, msg.Key, msg.Fallback, msg.Args...)
		}
		return nil, false
	}
	return item, true
}
