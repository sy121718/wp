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
	mailCampaignsPageSize = 50
)

// MailCampaignsPage 渲染群发活动列表页。
func (h *Handle) MailCampaignsPage(c *web.Ctx) (any, error) {
	return h.mailCampaignsPage(c, false)
}

// MailCampaignNewPage 渲染邮件活动新建页，账号、模板和可选分群随页交付。
func (h *Handle) MailCampaignNewPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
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
	ctx := c.Context()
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
		HasDeletable: campaigns.HasDeletable,
		MineOnly:     mineOnly, Campaigns: campaigns.Items, Pagination: campaigns.Pagination,
		Keyword: q.Keyword, Statuses: campaigns.Statuses,
	}, nil
}

// MailCampaignPage 渲染活动报表页。
func (h *Handle) MailCampaignPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.CampaignReportQuery](c)
	if err != nil {
		return nil, err
	}
	report, err := h.svc.CampaignReport(c.Context(), q.ID, mailservice.ListPageNumber(q.Page), mailCampaignsPageSize)
	if err != nil {
		return nil, err
	}
	return &maildto.CampaignReportPageResp{R: report, Pagination: report.Pagination}, nil
}

// MailCampaignSave 保存群发活动。
func (h *Handle) MailCampaignSave(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailCampaignSaveForm](c)
	if err != nil {
		return err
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

	_, err = h.svc.SaveCampaign(c.Context(), req)
	return err
}

// MailCampaignPlanDrawer 渲染「启动 / 定时」抽屉：把定时时间从列表行收进这里。
func (h *Handle) MailCampaignPlanDrawer(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	campaign, err := h.svc.GetCampaign(c.Context(), q.ID)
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
	form, err := binding.Form[maildto.MailCampaignStartForm](c)
	if err != nil {
		return err
	}

	return h.svc.StartOrScheduleCampaign(c.Context(), mailIDOfText(form.ID), form.ScheduleAt)
}

// MailCampaignCancelSchedule 把定时活动退回草稿。
func (h *Handle) MailCampaignCancelSchedule(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return err
	}

	return h.svc.CancelSchedule(c.Context(), mailIDOfText(form.ID))
}

// MailCampaignDelete 删除群发活动。
func (h *Handle) MailCampaignDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return err
	}

	return h.svc.DeleteCampaign(c.Context(), mailIDOfText(form.ID))
}

// MailCampaignsBulkDelete 批量删除群发活动。
func (h *Handle) MailCampaignsBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDsForm](c)
	if err != nil {
		return err
	}

	ids, err := mailservice.NormalizeBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	_, err = h.svc.DeleteCampaigns(c.Context(), &maildto.DeleteIDsReq{IDs: ids})
	return err
}
