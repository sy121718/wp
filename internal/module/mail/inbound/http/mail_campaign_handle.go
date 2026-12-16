package mailhttp

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"go_wp/pkg/web"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web/reqparams"
)

const (
	// CampaignsPageTemplate 是群发活动列表页模板。
	CampaignsPageTemplate = "admin/mail/mail_campaigns.html"
	// CampaignPageTemplate 是活动报表页模板。
	CampaignPageTemplate = "admin/mail/mail_campaign.html"
	// CampaignFormPageTemplate 是邮件活动新建页模板。
	CampaignFormPageTemplate = "admin/mail/mail_campaign_form.html"
	// CampaignPlanDrawerTemplate 是启动 / 定时抽屉片段。
	CampaignPlanDrawerTemplate = "admin/mail/drawers/mail_campaign_plan.html"

	mailCampaignsPageSize = 50

	mailCampaignsPath = "/admin/mail/campaigns"
)

// MailCampaignsPage 渲染群发活动列表页。
func (h *Handle) MailCampaignsPage(c *web.Ctx) {
	h.mailCampaignsPage(c, false)
}

// MailCampaignNewPage 渲染邮件活动新建页：账号与模板候选随页交付。
func (h *Handle) MailCampaignNewPage(c *web.Ctx) {
	view, err := h.campaignFormView(c)
	if err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.RenderPage(c, CampaignFormPageTemplate, view)
}

// campaignFormView 装配活动新建页的候选数据（账号 / 模板 / 分群）。
func (h *Handle) campaignFormView(c *web.Ctx) (*maildto.MailCampaignFormPageResp, error) {
	ctx := c.Request().Context()
	accounts, err := h.svc.ListAccounts(ctx, "")
	if err != nil {
		return nil, err
	}
	templates, err := h.svc.ListTemplates(ctx, "")
	if err != nil {
		return nil, err
	}
	segments, _ := h.svc.ListSegments(ctx, "")
	return &maildto.MailCampaignFormPageResp{
		Accounts: accounts, Templates: templates, Segments: segments,
	}, nil
}

// mailCampaignFilterBase 让翻页保住当前筛选（关键词与状态都进 URL）。
func mailCampaignFilterBase(base, keyword string, statuses []string) string {
	q := url.Values{}
	if kw := strings.TrimSpace(keyword); kw != "" {
		q.Set("keyword", kw)
	}
	for _, st := range statuses {
		if v := strings.TrimSpace(st); v != "" {
			q.Add("status", v)
		}
	}
	return reqparams.FilterBaseURLValues(base, q)
}

func mergeMailQueryStrings(single string, list []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(list)+1)
	if v := strings.TrimSpace(single); v != "" {
		seen[v] = struct{}{}
		out = append(out, v)
	}
	for _, raw := range list {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// MyMailCampaignsPage 渲染分配给我的邮件活动。
func (h *Handle) MyMailCampaignsPage(c *web.Ctx) {
	h.mailCampaignsPage(c, true)
}

func (h *Handle) mailCampaignsPage(c *web.Ctx, mineOnly bool) {
	ctx := c.Request().Context()
	cq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	page := mailPageNumber(cq.Page)

	var ids []uint64
	if mineOnly {
		var idsErr error
		ids, idsErr = h.myMailCampaignIDs(c)
		if idsErr != nil {
			pageview.RenderPage(c, CampaignsPageTemplate, mailCampaignsErrData(c, idsErr))
			return
		}
	}
	statuses := mergeMailQueryStrings(cq.Status, cq.Statuses)
	statusSingle := ""
	if len(statuses) == 1 {
		statusSingle = statuses[0]
	}
	campaigns, err := h.svc.ListCampaigns(ctx, &maildto.CampaignListReq{
		Page: page, PageSize: mailCampaignsPageSize, IDs: ids,
		Keyword: cq.Keyword, Status: statusSingle, Statuses: statuses,
	})
	if err != nil {
		pageview.RenderPage(c, CampaignsPageTemplate, mailCampaignsErrData(c, err))
		return
	}
	page = campaigns.Page

	accounts, _ := h.svc.ListAccounts(ctx, "")
	templates, _ := h.svc.ListTemplates(ctx, "")

	view := &maildto.CampaignsPageResp{
		MineOnly:      mineOnly,
		BasePath:      mailCampaignListPath(mineOnly),
		Campaigns:     utils.AnySlice(campaigns.Items),
		CampaignTotal: campaigns.Total,
		Accounts:      utils.AnySlice(accounts),
		Templates:     utils.AnySlice(templates),
		Page:          page,

		ListQuery: mailPageQuery(page),
		Keyword:   cq.Keyword,
		Status:    statusSingle,
		Statuses:  statuses,
	}
	view.HasFilter = view.ComputeHasFilter()
	view.Pagination = pagination.Page{
		Total: campaigns.Total, Page: page, Limit: mailCampaignsPageSize,
		Base: mailCampaignFilterBase(mailCampaignListPath(mineOnly), cq.Keyword, statuses),
	}
	pageview.RenderPage(c, CampaignsPageTemplate, view)
}

func mailCampaignsErrData(c *web.Ctx, err error) *maildto.CampaignsPageResp {
	return &maildto.CampaignsPageResp{
		Err:       mailErrMsg(c, err),
		Campaigns: []any{},
		Accounts:  []any{},
		Templates: []any{},
		Page:      1,
	}
}

// MailCampaignPage 渲染活动报表页。
func (h *Handle) MailCampaignPage(c *web.Ctx) {
	id, hasID := mailQueryID(c)
	if !hasID {
		mailJump(c, false, mailCampaignIDRequiredMsg)
		return
	}
	crq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	report, rerr := h.svc.CampaignReport(c.Request().Context(), id, mailPageNumber(crq.Page), mailCampaignsPageSize)
	if rerr != nil {
		mailJump(c, false, mailErrMsg(c, rerr))
		return
	}
	pageview.RenderPage(c, CampaignPageTemplate, campaignReportView(report, id))
}

// campaignReportView 把报表事实与分页事实装进页面数据。
func campaignReportView(report *maildto.CampaignReport, id uint64) *maildto.CampaignReportPageResp {
	view := &maildto.CampaignReportPageResp{R: report, Page: report.Page}
	view.Pagination = pagination.Page{
		Total: report.Total, Page: report.Page, Limit: mailCampaignsPageSize,
		Base: fmt.Sprintf("/admin/mail/campaign?id=%d", id),
	}
	return view
}

// MailCampaignSave 保存群发活动（HTML 片段出口）。
func (h *Handle) MailCampaignSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailCampaignSaveForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	req := &maildto.SaveCampaignReq{
		ID:         mailIDOfText(form.ID),
		Name:       form.Name,
		AccountID:  mailIDOfText(form.AccountID),
		TemplateID: mailIDOfText(form.TemplateID),
		Subject:    form.Subject,
		SegmentID:  mailIDOfText(form.SegmentID),
	}
	if _, err := h.svc.SaveCampaign(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignPlanDrawer 渲染「启动 / 定时」抽屉：把定时时间从列表行收进这里。
func (h *Handle) MailCampaignPlanDrawer(c *web.Ctx) {
	id := mailIDOfText(c.QueryValue("id"))
	if id == 0 {
		pageview.FailParam(c, "mail")
		return
	}
	campaign, err := h.svc.GetCampaign(c.Request().Context(), id)
	if err != nil || campaign == nil {
		pageview.FailScene(c, mailErrScene, mailenums.Err(mailenums.ErrCampaignNotFound))
		return
	}
	pageview.RenderFragment(c, CampaignPlanDrawerTemplate, &maildto.CampaignPlanDrawerResp{
		CampaignID: campaign.ID, CampaignName: campaign.Name,
	})
}

// MailCampaignStart 启动群发活动（HTML 片段出口）。
func (h *Handle) MailCampaignStart(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailCampaignStartForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if serr := h.svc.StartOrScheduleCampaign(c.Request().Context(), mailIDOfText(form.ID), form.ScheduleAt); serr != nil {
		pageview.FailScene(c, mailErrScene, serr)
		return
	}
	pageview.Success(c)
}

// MailCampaignCancelSchedule 把定时活动退回草稿（HTML 片段出口）。
func (h *Handle) MailCampaignCancelSchedule(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.CancelSchedule(c.Request().Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignDelete 删除群发活动（HTML 片段出口）。
func (h *Handle) MailCampaignDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.DeleteCampaign(c.Request().Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignsBulkDelete 批量删除群发活动（HTML 片段出口）。
func (h *Handle) MailCampaignsBulkDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	if _, err := h.svc.DeleteCampaigns(c.Request().Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}
