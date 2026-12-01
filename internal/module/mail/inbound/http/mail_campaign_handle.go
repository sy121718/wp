package mailhttp

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/sitetz"
	pageview "go_wp/pkg/view"
)

const (
	// CampaignsPageTemplate 是群发活动列表页模板。
	CampaignsPageTemplate = "admin/mail/mail_campaigns.html"
	// CampaignPageTemplate 是活动报表页模板。
	CampaignPageTemplate = "admin/mail/mail_campaign.html"
	// CampaignFormPageTemplate 是邮件活动新建页模板。
	CampaignFormPageTemplate = "admin/mail/mail_campaign_form.html"

	mailCampaignsPageSize = 50

	mailCampaignsPath = "/admin/mail/campaigns"
)

// MailCampaignsPage 渲染群发活动列表页。
func (h *mailPageHandle) MailCampaignsPage(c *gin.Context) {
	h.mailCampaignsPage(c, false)
}

// MailCampaignNewPage 渲染邮件活动新建页：账号与模板候选随页交付。
func (h *mailPageHandle) MailCampaignNewPage(c *gin.Context) {
	ctx := c.Request.Context()
	accounts, err := h.mail.ListAccounts(ctx, "")
	if err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	templates, err := h.mail.ListTemplates(ctx, "")
	if err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	segments, _ := h.mail.ListSegments(ctx, "")
	pageview.RenderPage(c, CampaignFormPageTemplate, &maildto.MailCampaignFormPageResp{
		Accounts:   accounts,
		Templates:  templates,
		Segments:   segments,
		CancelHref: mailCampaignsPath,
	})
}

// MyMailCampaignsPage 渲染分配给我的邮件活动。
func (h *mailPageHandle) MyMailCampaignsPage(c *gin.Context) {
	h.mailCampaignsPage(c, true)
}

func (h *mailPageHandle) mailCampaignsPage(c *gin.Context, mineOnly bool) {
	ctx := c.Request.Context()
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
	campaigns, err := h.mail.ListCampaigns(ctx, &maildto.CampaignListReq{Page: page, PageSize: mailCampaignsPageSize, IDs: ids})
	if err != nil {
		pageview.RenderPage(c, CampaignsPageTemplate, mailCampaignsErrData(c, err))
		return
	}
	page = campaigns.Page

	accounts, _ := h.mail.ListAccounts(ctx, "")
	templates, _ := h.mail.ListTemplates(ctx, "")

	view := &maildto.CampaignsPageResp{
		MineOnly:      mineOnly,
		BasePath:      mailCampaignListPath(mineOnly),
		Campaigns:     toAnySlice(campaigns.Items),
		CampaignTotal: campaigns.Total,
		Accounts:      toAnySlice(accounts),
		Templates:     toAnySlice(templates),
		Page:          page,

		ListQuery: mailPageQuery(page),
	}
	view.Pagination = pagination.Page{
		Total: campaigns.Total, Page: page, Limit: mailCampaignsPageSize, Base: mailCampaignListPath(mineOnly),
	}
	pageview.RenderPage(c, CampaignsPageTemplate, view)
}

func mailCampaignsErrData(c *gin.Context, err error) *maildto.CampaignsPageResp {
	return &maildto.CampaignsPageResp{
		Err:       mailErrMsg(c, err),
		Campaigns: []any{},
		Accounts:  []any{},
		Templates: []any{},
		Page:      1,
	}
}

// MailCampaignPage 渲染活动报表页。
func (h *mailPageHandle) MailCampaignPage(c *gin.Context) {
	ctx := c.Request.Context()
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
	page := mailPageNumber(crq.Page)
	report, err := h.mail.CampaignReport(ctx, id, page, mailCampaignsPageSize)
	if err != nil {
		mailJump(c, false, mailErrMsg(c, err))
		return
	}
	page = report.Page
	view := &maildto.CampaignReportPageResp{
		R:    report,
		Page: page,
	}

	view.Pagination = pagination.Page{
		Total: report.Total, Page: page, Limit: mailCampaignsPageSize,
		Base: fmt.Sprintf("/admin/mail/campaign?id=%d", id),
	}
	pageview.RenderPage(c, CampaignPageTemplate, view)
}

// MailCampaignSave 保存群发活动（HTML 片段出口）。
func (h *mailPageHandle) MailCampaignSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if _, err := h.mail.SaveCampaign(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignStart 启动群发活动（HTML 片段出口）。
func (h *mailPageHandle) MailCampaignStart(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailCampaignStartForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	campaignID := mailIDOfText(form.ID)
	if strings.TrimSpace(form.ScheduleAt) != "" {
		at, perr := time.ParseInLocation("2006-01-02T15:04", strings.TrimSpace(form.ScheduleAt), sitetz.Location())
		if perr != nil {
			pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
			return
		}
		if err := h.mail.ScheduleCampaign(c.Request.Context(), campaignID, at); err != nil {
			pageview.FailScene(c, mailErrScene, err)
			return
		}
		pageview.Success(c)
		return
	}
	if _, err := h.mail.StartCampaign(c.Request.Context(), &maildto.StartCampaignReq{
		CampaignID: campaignID,
	}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignCancelSchedule 把定时活动退回草稿（HTML 片段出口）。
func (h *mailPageHandle) MailCampaignCancelSchedule(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.mail.CancelSchedule(c.Request.Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignDelete 删除群发活动（HTML 片段出口）。
func (h *mailPageHandle) MailCampaignDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.mail.DeleteCampaign(c.Request.Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailCampaignsBulkDelete 批量删除群发活动（HTML 片段出口）。
func (h *mailPageHandle) MailCampaignsBulkDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	if _, err := h.mail.DeleteCampaigns(c.Request.Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}
