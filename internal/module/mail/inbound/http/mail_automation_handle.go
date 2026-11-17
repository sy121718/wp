package mailhttp

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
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

// OptionResp 是页面下拉项：只交值与选中事实，标签由模板取词。
type OptionResp struct {
	Value    string
	Label    string
	Selected bool
}

// AutomationRowResp 是自动化流程列表行。
type AutomationRowResp struct {
	ID          uint64
	Name        string
	Description string
	Status      string
	Version     int
	TriggerType string
}

// AutomationListPageResp 是自动化流程列表页的渲染数据。
type AutomationListPageResp struct {
	Title     string
	Page      int
	ListQuery string

	Err facing.Msg

	Automations []AutomationRowResp
	AutoTotal   int64

	BackPath string

	Pagination pagination.Page
}

// AutomationRunsPageResp 是自动化运行列表页的渲染数据。
type AutomationRunsPageResp struct {
	Title     string
	Page      int
	FilterID  string
	FilterRun string

	RunsQuery string
	Err       facing.Msg

	Runs           []any
	RunTotal       int64
	CountRunning   int64
	CountWaiting   int64
	CountCompleted int64
	CountFailed    int64
	CountStopped   int64

	Pagination pagination.Page
}

// AutomationRunPageResp 是自动化运行详情页的渲染数据。
type AutomationRunPageResp struct {
	Title string
	D     any
}

// AutomationCanvasPageResp 是流程画布页的渲染数据。
type AutomationCanvasPageResp struct {
	Title        string `view:"title"`
	TitleDisplay string `view:"Title"`

	A         any
	NodesJSON string
	MetaJSON  string
	Templates []any

	Triggers  []OptionResp
	NodeTypes []map[string]any

	IsNew bool

	FrequencyEveryTime bool
	FrequencyOnce      bool
	ExitOnReply        bool

	NodeDisabled       bool
	NodeDisabledReason string
	JSVer              string `view:"jsVer"`

	KeyframesCSS string
}

// MailAutomationPage 渲染自动化流程列表页。
func (h *mailPageHandle) MailAutomationPage(c *gin.Context) {
	ctx := c.Request.Context()
	pq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	page := mailPageNumber(pq.Page)
	automations, err := h.mail.ListAutomations(ctx, &maildto.AutomationListReq{Page: page, PageSize: mailAutomationPageSize})
	view := &AutomationListPageResp{
		Page:        page,
		ListQuery:   mailPageQuery(page),
		Automations: []AutomationRowResp{},
		BackPath:    c.Request.URL.RequestURI(),
	}
	if err != nil {
		view.Err = mailErrMsg(c, err)
		pageview.RenderPage(c, AutomationPageTemplate, view)
		return
	}

	autoRows := make([]AutomationRowResp, 0, len(automations.Items))
	for _, a := range automations.Items {
		autoRows = append(autoRows, AutomationRowResp{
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
func (h *mailPageHandle) MailAutomationStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailAutomationStatusForm](c)
	if err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	status := strings.TrimSpace(form.Status)
	if err := h.mail.SetAutomationStatus(c.Request.Context(), &maildto.SetAutomationStatusReq{
		ID: mailIDOfText(form.ID), Status: status,
	}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationDelete 删除自动化流程（HTML 片段出口）。
func (h *mailPageHandle) MailAutomationDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.mail.DeleteAutomation(c.Request.Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationsBulkDelete 批量删除自动化流程（HTML 片段出口）。
func (h *mailPageHandle) MailAutomationsBulkDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDsForm](c)
	if err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	if _, err := h.mail.DeleteAutomations(c.Request.Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationRunDetail 渲染自动化运行详情页。
func (h *mailPageHandle) MailAutomationRunDetail(c *gin.Context) {
	id, hasID := mailQueryID(c)
	if !hasID {
		pageview.FailMessage(c, mailErrScene, mailRunIDRequiredMsg.Key, mailRunIDRequiredMsg.Fallback)
		return
	}
	detail, err := h.mail.AutomationRunDetail(c.Request.Context(), id)
	if err != nil {
		msg := mailErrMsg(c, err)
		pageview.FailMessage(c, mailErrScene, msg.Key, msg.Fallback, msg.Args...)
		return
	}

	mailRunDetailTexts(mailTranslate(c), detail)
	pageview.RenderPage(c, AutomationRunPageTemplate, &AutomationRunPageResp{
		D: detail,
	})
}

// MailAutomationTick 推进一次到期运行（HTML 片段出口）。
func (h *mailPageHandle) MailAutomationTick(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if _, err := binding.ParseForm[maildto.MailAutomationTickForm](c); err != nil {
		pageview.FailStatus(c, 400, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if _, err := h.mail.EnqueueDueRuns(c.Request.Context(), 500); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAutomationRunsPage 渲染自动化运行列表页。
func (h *mailPageHandle) MailAutomationRunsPage(c *gin.Context) {
	ctx := c.Request.Context()
	tr := mailTranslate(c)
	rq, err := binding.ParseQuery[maildto.AutomationRunQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	page := mailPageNumber(rq.Page)
	automationID, runStatus := rq.AutomationID, rq.RunStatus

	runs, err := h.mail.ListAutomationRuns(ctx, &maildto.AutomationRunListReq{
		AutomationID: reqparams.ParseUint(automationID),
		Status:       runStatus,
		Page:         page,
		PageSize:     mailAutomationRunsPageSize,
	})
	view := &AutomationRunsPageResp{
		Page:      page,
		FilterID:  automationID,
		FilterRun: runStatus,

		RunsQuery: mailAutomationRunsListQuery(automationID, runStatus, page),

		Runs: []any{},
	}
	if err != nil {
		view.Err = mailErrMsg(c, err)
		pageview.RenderPage(c, AutomationRunsPageTemplate, view)
		return
	}

	mailRunTexts(tr, runs.Items)
	view.Runs = toAnyRows(runs.Items)
	view.RunTotal = runs.Total
	view.CountRunning = runs.Counts["running"]
	view.CountWaiting = runs.Counts["waiting"]
	view.CountCompleted = runs.Counts["completed"]
	view.CountFailed = runs.Counts["failed"]
	view.CountStopped = runs.Counts["stopped"]

	base := reqparams.FilterBaseURL(mailAutomationRunsPath, map[string]string{
		"automationId": automationID,
		"runStatus":    runStatus,
	})

	view.Pagination = pagination.Page{
		Total: runs.Total, Page: page, Limit: mailAutomationRunsPageSize, Base: base,
	}
	pageview.RenderPage(c, AutomationRunsPageTemplate, view)
}

func mailAutomationRunsListQuery(automationID, runStatus string, page int) string {
	params := map[string]string{"automationId": automationID, "runStatus": runStatus}
	if page > 1 {
		params["page"] = strconv.Itoa(page)
	}
	return mailListQuery(params)
}

// MailAutomationCanvas 渲染流程画布页。
func (h *mailPageHandle) MailAutomationCanvas(c *gin.Context) {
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
func triggerOptions(selected string) []OptionResp {
	if selected == "" {
		selected = "manual"
	}
	opts := make([]OptionResp, 0, len(mailenums.AutomationTriggers))
	for _, o := range mailenums.AutomationTriggers {
		opts = append(opts, OptionResp{Value: o.Value, Selected: o.Value == selected})
	}
	return opts
}

func (h *mailPageHandle) automationCanvasView(c *gin.Context, item *maildto.AutomationItem) *AutomationCanvasPageResp {
	nodesJSON, merr := json.Marshal(item.Nodes)
	if merr != nil {
		nodesJSON = []byte("[]")
	}
	metaJSON, _ := json.Marshal(h.automationCanvasMeta(c, item))
	return &AutomationCanvasPageResp{
		A:            item,
		NodesJSON:    utils.JsonSafe(string(nodesJSON)),
		MetaJSON:     utils.JsonSafe(string(metaJSON)),
		JSVer:        automationJsVer(),
		KeyframesCSS: core.KeyframeCSS([]string{"sky-fade-in-up"}),
		Triggers:     triggerOptions(item.TriggerType),
		NodeTypes:    mapListOf(paletteFromMeta(h.automationCanvasMeta(c, item)["nodeTypes"])),
		IsNew:        item.ID == 0,

		FrequencyEveryTime: item.TriggerFrequency != mailmodel.TriggerFrequencyOnce,
		FrequencyOnce:      item.TriggerFrequency == mailmodel.TriggerFrequencyOnce,
		ExitOnReply:        item.ExitOnReply,
	}
}

func (h *mailPageHandle) automationForCanvas(c *gin.Context) (*maildto.AutomationItem, bool) {
	id, hasID := mailQueryID(c)
	if !hasID {
		return newAutomationDraft(), true
	}
	item, err := h.mail.GetAutomation(c.Request.Context(), id)
	if err != nil {
		if msg := mailErrMsg(c, err); !msg.Empty() {
			pageview.FailMessage(c, mailErrScene, msg.Key, msg.Fallback, msg.Args...)
		}
		return nil, false
	}
	return item, true
}

func newAutomationDraft() *maildto.AutomationItem {
	return &maildto.AutomationItem{
		Name:        "",
		TriggerType: mailmodel.TriggerManual,
		Status:      mailmodel.AutomationStatusDraft,
		Version:     0,
		Entry:       automationEntryKeyDefault,
		Nodes: []maildto.AutomationNodeItem{
			{Key: automationEntryKeyDefault, Type: "trigger"},
		},
	}
}

func (h *mailPageHandle) automationCanvasMeta(c *gin.Context, item *maildto.AutomationItem) map[string]any {
	tr := mailTranslate(c)

	emailDisabled, emailReason := h.emailNodeDisabled(c)
	nodeTypes := make([]gin.H, 0, len(mailenums.AutomationNodeTypes))
	for _, o := range mailenums.AutomationNodeTypes {
		entry := gin.H{
			"value":   o.Value,
			"label":   mailLabel(tr, o.Label),
			"hint":    mailLabel(tr, o.Hint),
			"outlets": mailenums.AutomationNodeTypeOutlets(o.Value),
		}
		if o.Value == "email" && emailDisabled {
			entry["disabled"] = true
			entry["disabledReason"] = emailReason
		}
		nodeTypes = append(nodeTypes, entry)
	}
	return map[string]any{
		"automationId":     item.ID,
		"name":             item.Name,
		"description":      item.Description,
		"triggerType":      item.TriggerType,
		"triggerParams":    item.TriggerParams,
		"triggerFrequency": item.TriggerFrequency,
		"exitOnReply":      item.ExitOnReply,
		"entry":            item.Entry,
		"status":           item.Status,
		"version":          item.Version,
		"isNew":            item.ID == 0,

		"structureEditable": item.Status != mailmodel.AutomationStatusActive,
		"nodeTypes":         nodeTypes,
	}
}

func paletteFromMeta(raw any) []gin.H {
	list, _ := raw.([]gin.H)
	out := make([]gin.H, 0, len(list))
	for _, t := range list {
		out = append(out, gin.H{
			"Value":          t["value"],
			"Hint":           t["hint"],
			"Label":          t["label"],
			"Disabled":       t["disabled"] == true,
			"DisabledReason": t["disabledReason"],
		})
	}
	return out
}

func (h *mailPageHandle) emailNodeDisabled(c *gin.Context) (bool, string) {
	accounts, err := h.mail.ListAccounts(c.Request.Context(), "marketing")
	if err != nil || len(accounts) > 0 {
		return false, ""
	}
	return true, mailLabel(mailTranslate(c), mailenums.AutomationCanvasEmailDisabled)
}

func mapListOf(in []gin.H) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, h := range in {
		out = append(out, map[string]any(h))
	}
	return out
}
