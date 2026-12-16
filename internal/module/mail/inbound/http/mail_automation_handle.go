package mailhttp

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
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
	mailAutomationRunsPath     = "/admin/mail/automation/runs"
	automationEntryKeyDefault  = "n1"
)

// MailAutomationPage 渲染自动化流程列表页。
func (h *Handle) MailAutomationPage(c *web.Ctx) {
	ctx := c.Request().Context()
	pq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	page := mailPageNumber(pq.Page)
	automations, err := h.svc.ListAutomations(ctx, &maildto.AutomationListReq{Page: page, PageSize: mailAutomationPageSize})
	view := &maildto.AutomationListPageResp{
		Page:        page,
		ListQuery:   mailPageQuery(page),
		Automations: []maildto.AutomationRowResp{},
		BackPath:    c.Request().URL.RequestURI(),
	}
	if err != nil {
		view.Err = mailErrMsg(c, err)
		pageview.RenderPage(c, AutomationPageTemplate, view)
		return
	}

	autoRows := make([]maildto.AutomationRowResp, 0, len(automations.Items))
	for _, a := range automations.Items {
		autoRows = append(autoRows, maildto.AutomationRowResp{
			ID: a.ID, Name: a.Name, Description: a.Description,
			Status: a.Status, Version: a.Version,
			TriggerType: a.TriggerType,
		})
	}
	view.Automations = autoRows
	view.AutoTotal = automations.Total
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

	mailRunDetailTexts(mailTranslate(c), detail)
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
	tr := mailTranslate(c)
	rq, err := binding.ParseQuery[maildto.AutomationRunQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	page := mailPageNumber(rq.Page)
	automationID := rq.AutomationID
	runStatuses := mergeMailQueryStrings(rq.RunStatus, rq.RunStatuses)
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

		RunsQuery: mailAutomationRunsListQuery(automationID, runStatuses, page),

		Runs: []any{},
	}
	if err != nil {
		view.Err = mailErrMsg(c, err)
		pageview.RenderPage(c, AutomationRunsPageTemplate, view)
		return
	}

	mailRunTexts(tr, runs.Items)
	fillAutomationRunsPageView(view, runs, automationID, runStatuses, page)
	pageview.RenderPage(c, AutomationRunsPageTemplate, view)
}

func singleMailQueryString(vals []string) string {
	if len(vals) == 1 {
		return vals[0]
	}
	return ""
}

func fillAutomationRunsPageView(view *maildto.AutomationRunsPageResp, runs *maildto.AutomationRunListResp, automationID string, runStatuses []string, page int) {
	view.Runs = utils.AnySlice(runs.Items)
	view.RunTotal = runs.Total
	view.CountRunning = runs.Counts["running"]
	view.CountWaiting = runs.Counts["waiting"]
	view.CountCompleted = runs.Counts["completed"]
	view.CountFailed = runs.Counts["failed"]
	view.CountStopped = runs.Counts["stopped"]
	base := reqparams.FilterBaseURLValues(mailAutomationRunsPath, mailAutomationRunsQueryValues(automationID, runStatuses, 0))
	view.Pagination = pagination.Page{
		Total: runs.Total, Page: page, Limit: mailAutomationRunsPageSize, Base: base,
	}
}

func mailAutomationRunsListQuery(automationID string, runStatuses []string, page int) string {
	return mailAutomationRunsQueryValues(automationID, runStatuses, page).Encode()
}

func mailAutomationRunsQueryValues(automationID string, runStatuses []string, page int) url.Values {
	q := url.Values{}
	if aid := strings.TrimSpace(automationID); aid != "" {
		q.Set("automationId", aid)
	}
	for _, st := range runStatuses {
		if v := strings.TrimSpace(st); v != "" {
			q.Add("runStatus", v)
		}
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	return q
}

// MailAutomationCanvas 渲染流程画布页。
func (h *Handle) MailAutomationCanvas(c *web.Ctx) {
	item, ok := h.automationForCanvas(c)
	if !ok {
		return
	}
	pageview.RenderPage(c, AutomationCanvasTemplate, h.automationCanvasView(c, item))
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

func (h *Handle) automationCanvasView(c *web.Ctx, item *maildto.AutomationItem) *maildto.AutomationCanvasPageResp {
	nodesJSON, merr := json.Marshal(item.Nodes)
	if merr != nil {
		nodesJSON = []byte("[]")
	}
	meta := h.automationCanvasMeta(c, item)
	metaJSON, _ := json.Marshal(meta)
	everyTime, once := h.svc.AutomationFrequencyFacts(item.TriggerFrequency)
	return &maildto.AutomationCanvasPageResp{
		A:            item,
		NodesJSON:    utils.JsonSafe(string(nodesJSON)),
		MetaJSON:     utils.JsonSafe(string(metaJSON)),
		JSVer:        automationJsVer(),
		KeyframesCSS: core.KeyframeCSS([]string{"sky-fade-in-up"}),
		Triggers:     triggerOptions(item.TriggerType),
		NodeTypes:    paletteFromMeta(meta.NodeTypes),
		IsNew:        item.ID == 0,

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

func (h *Handle) automationCanvasMeta(c *web.Ctx, item *maildto.AutomationItem) maildto.AutomationCanvasMeta {
	tr := mailTranslate(c)
	emailDisabled, emailReason := h.emailNodeDisabled(c)
	nodeTypes := make([]maildto.AutomationNodeType, 0, len(mailenums.AutomationNodeTypes))
	for _, o := range mailenums.AutomationNodeTypes {
		entry := maildto.AutomationNodeType{
			Value: o.Value, Label: mailLabel(tr, o.Label), Hint: mailLabel(tr, o.Hint),
			Outlets: mailenums.AutomationNodeTypeOutlets(o.Value),
		}
		if o.Value == "email" && emailDisabled {
			entry.Disabled, entry.DisabledReason = true, &emailReason
		}
		nodeTypes = append(nodeTypes, entry)
	}
	ctx := c.Request().Context()
	var tplOpts []maildto.AutomationTemplateOption
	if tpls, err := h.svc.ListTemplates(ctx, ""); err == nil {
		seen := make(map[string]struct{}, len(tpls))
		for _, t := range tpls {
			if t == nil || t.TemplateKey == "" {
				continue
			}
			if _, ok := seen[t.TemplateKey]; ok {
				continue
			}
			seen[t.TemplateKey] = struct{}{}
			name := strings.TrimSpace(t.Name)
			if name == "" {
				name = t.TemplateKey
			}
			tplOpts = append(tplOpts, maildto.AutomationTemplateOption{Key: t.TemplateKey, Name: name})
		}
	}
	knownTags, _ := h.svc.ListContactTags(ctx)
	return maildto.AutomationCanvasMeta{
		AutomationID: item.ID, Name: item.Name, Description: item.Description,
		TriggerType: item.TriggerType, TriggerParams: item.TriggerParams, TriggerFrequency: item.TriggerFrequency,
		Entry: item.Entry, Status: item.Status, Version: item.Version, IsNew: item.ID == 0,
		StructureEditable: h.svc.AutomationStructureEditable(item.Status), NodeTypes: nodeTypes,
		Templates: tplOpts, KnownTags: knownTags,
	}
}

func paletteFromMeta(list []maildto.AutomationNodeType) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, t := range list {
		entry := map[string]any{"Value": t.Value, "Hint": t.Hint, "Label": t.Label, "Disabled": t.Disabled, "DisabledReason": nil}
		if t.DisabledReason != nil {
			entry["DisabledReason"] = *t.DisabledReason
		}
		out = append(out, entry)
	}
	return out
}

func (h *Handle) emailNodeDisabled(c *web.Ctx) (bool, string) {
	accounts, err := h.svc.ListAccounts(c.Request().Context(), "marketing")
	if err != nil || len(accounts) > 0 {
		return false, ""
	}
	return true, mailLabel(mailTranslate(c), mailenums.AutomationCanvasEmailDisabled)
}
