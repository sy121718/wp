package mailhttp

import (
	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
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
func (h *Handle) MailCampaignsPage(c *web.Ctx) (any, error) {
	return h.mailCampaignsPage(c, false)
}

// MailCampaignNewPage 渲染邮件活动新建页，账号、模板和可选分群随页交付。
func (h *Handle) MailCampaignNewPage(c *web.Ctx) (any, error) {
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
	return &maildto.MailCampaignFormPageResp{
		Accounts: accounts, Templates: templates, Segments: segments,
	}, nil
}

// MyMailCampaignsPage 渲染分配给我的邮件活动。
func (h *Handle) MyMailCampaignsPage(c *web.Ctx) (any, error) {
	return h.mailCampaignsPage(c, true)
}

func (h *Handle) mailCampaignsPage(c *web.Ctx, mineOnly bool) (*maildto.CampaignsPageResp, error) {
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
	return &maildto.CampaignsPageResp{
		MineOnly: mineOnly, Campaigns: campaigns.Items, Pagination: campaigns.Pagination,
		Keyword: q.Keyword, Statuses: campaigns.Statuses,
	}, nil
}

// MailCampaignPage 渲染活动报表页。
func (h *Handle) MailCampaignPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.CampaignReportQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.NoticeCampaignIDRequired)
	}
	ctx := c.Request().Context()
	report, err := h.svc.CampaignReport(ctx, q.ID, mailservice.ListPageNumber(q.Page), mailCampaignsPageSize)
	if err != nil {
		return nil, err
	}
	return &maildto.CampaignReportPageResp{R: report, Pagination: report.Pagination}, nil
}

// MailCampaignSave 保存群发活动。
func (h *Handle) MailCampaignSave(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailCampaignSaveForm](c)
	if err != nil {
		return mailInvalidParamErr()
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

	ctx := c.Request().Context()
	_, err = h.svc.SaveCampaign(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// MailCampaignPlanDrawer 渲染「启动 / 定时」抽屉：把定时时间从列表行收进这里。
func (h *Handle) MailCampaignPlanDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	campaign, err := h.svc.GetCampaign(ctx, q.ID)
	if err != nil {
		return nil, err
	}
	if campaign == nil {
		return nil, mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	return &maildto.CampaignPlanDrawerResp{
		CampaignID: campaign.ID, CampaignName: campaign.Name,
	}, nil
}

// MailCampaignStart 启动群发活动。
func (h *Handle) MailCampaignStart(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailCampaignStartForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	serr := h.svc.StartOrScheduleCampaign(ctx, mailIDOfText(form.ID), form.ScheduleAt)
	if serr != nil {
		return serr
	}

	return nil
}

// MailCampaignCancelSchedule 把定时活动退回草稿。
func (h *Handle) MailCampaignCancelSchedule(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	err = h.svc.CancelSchedule(ctx, mailIDOfText(form.ID))
	if err != nil {
		return err
	}

	return nil
}

// MailCampaignDelete 删除群发活动。
func (h *Handle) MailCampaignDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	err = h.svc.DeleteCampaign(ctx, mailIDOfText(form.ID))
	if err != nil {
		return err
	}

	return nil
}

// MailCampaignsBulkDelete 批量删除群发活动。
func (h *Handle) MailCampaignsBulkDelete(c *web.Ctx) error {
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
	_, err = h.svc.DeleteCampaigns(ctx, &maildto.DeleteIDsReq{IDs: ids})
	if err != nil {
		return err
	}

	return nil
}
