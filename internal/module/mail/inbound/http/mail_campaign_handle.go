package mailhttp

import (
	"net/http"

	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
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
)

// MailCampaignsPage 渲染群发活动列表页。
func (h *Handle) MailCampaignsPage(c *web.Ctx) (web.Result, error) {
	return h.mailCampaignsPage(c, false)
}

// MailCampaignNewPage 渲染邮件活动新建页，账号、模板和可选分群随页交付。
func (h *Handle) MailCampaignNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	accounts, err := h.svc.ListAccounts(ctx, "")
	if err != nil {
		return nil, err
	}
	templates, err := h.svc.ListTemplates(ctx, "")
	if err != nil {
		return nil, err
	}
	segments, err := h.svc.ListSegments(ctx, "")
	if err != nil {
		return nil, err
	}
	return c.View(CampaignFormPageTemplate, &maildto.MailCampaignFormPageResp{
		Accounts: accounts, Templates: templates, Segments: segments,
	}), nil
}

// MyMailCampaignsPage 渲染分配给我的邮件活动。
func (h *Handle) MyMailCampaignsPage(c *web.Ctx) (web.Result, error) {
	return h.mailCampaignsPage(c, true)
}

func (h *Handle) mailCampaignsPage(c *web.Ctx, mineOnly bool) (web.Result, error) {
	q, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	var ids []uint64
	if mineOnly {
		ids, err = mailservice.VisibleCampaignIDs(ctx, h.assignments, builtin.CurrentUserID(c))
		if err != nil {
			return nil, err
		}
	}
	campaigns, err := h.svc.ListCampaigns(ctx, &maildto.CampaignListReq{
		Page: mailservice.ListPageNumber(q.Page), PageSize: mailCampaignsPageSize, IDs: ids,
		Keyword: q.Keyword, Statuses: q.Statuses,
	})
	if err != nil {
		return nil, err
	}
	return c.View(CampaignsPageTemplate, &maildto.CampaignsPageResp{
		MineOnly: mineOnly, Campaigns: campaigns.Items, Pagination: campaigns.Pagination,
		Keyword: q.Keyword, Statuses: campaigns.Statuses,
	}), nil
}

// MailCampaignPage 渲染活动报表页。
func (h *Handle) MailCampaignPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[maildto.CampaignReportQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.NoticeCampaignIDRequired)
	}
	report, err := h.svc.CampaignReport(c.Request().Context(), q.ID, mailservice.ListPageNumber(q.Page), mailCampaignsPageSize)
	if err != nil {
		return nil, err
	}
	return c.View(CampaignPageTemplate, &maildto.CampaignReportPageResp{R: report, Pagination: report.Pagination}), nil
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
		OperatorID: builtin.CurrentUserID(c),
	}
	if _, err := h.svc.SaveCampaign(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignPlanDrawer 渲染「启动 / 定时」抽屉：把定时时间从列表行收进这里。
func (h *Handle) MailCampaignPlanDrawer(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	campaign, err := h.svc.GetCampaign(c.Request().Context(), q.ID)
	if err != nil {
		return nil, err
	}
	if campaign == nil {
		return nil, mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	return c.Fragment(CampaignPlanDrawerTemplate, &maildto.CampaignPlanDrawerResp{
		CampaignID: campaign.ID, CampaignName: campaign.Name,
	}), nil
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
