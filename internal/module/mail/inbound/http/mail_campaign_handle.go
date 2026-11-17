package mailhttp

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const (
	// CampaignsPageTemplate 是群发活动列表页模板。
	CampaignsPageTemplate = "admin/mail/mail_campaigns.html"
	// CampaignPageTemplate 是活动报表页模板。
	CampaignPageTemplate = "admin/mail/mail_campaign.html"

	mailCampaignsPageSize = 50

	mailCampaignsPath = "/admin/mail/campaigns"
)

// CampaignsPageResp 是群发活动列表页的渲染数据。
type CampaignsPageResp struct {
	Title         string
	Campaigns     []any
	CampaignTotal int64
	Accounts      []any
	Templates     []any
	Page          int

	ListQuery string

	Err facing.Msg

	Pagination pagination.Page
}

// CampaignReportPageResp 是活动报表页的渲染数据。
type CampaignReportPageResp struct {
	Title string

	R    any
	Page int

	Pagination pagination.Page
}

func mailCampaignsClampPage(page int, total int64) int {
	if page < 1 {
		return 1
	}
	if total <= 0 {
		return 1
	}
	maxPage := int((total + mailCampaignsPageSize - 1) / mailCampaignsPageSize)
	if maxPage < 1 {
		maxPage = 1
	}
	if page > maxPage {
		return maxPage
	}
	return page
}

// MailCampaignsPage 渲染群发活动列表页。
func (h *mailPageHandle) MailCampaignsPage(c *gin.Context) {
	ctx := c.Request.Context()
	cq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	page := mailPageNumber(cq.Page)

	campaigns, err := h.mail.ListCampaigns(ctx, &maildto.CampaignListReq{Page: page, PageSize: mailCampaignsPageSize})
	if err != nil {
		pageview.RenderPage(c, CampaignsPageTemplate, mailCampaignsErrData(c, err))
		return
	}
	if fixed := mailCampaignsClampPage(page, campaigns.Total); fixed != page {
		page = fixed
		if campaigns, err = h.mail.ListCampaigns(ctx, &maildto.CampaignListReq{Page: page, PageSize: mailCampaignsPageSize}); err != nil {
			pageview.RenderPage(c, CampaignsPageTemplate, mailCampaignsErrData(c, err))
			return
		}
	}

	accounts, _ := h.mail.ListAccounts(ctx, "")
	templates, _ := h.mail.ListTemplates(ctx, "")

	view := &CampaignsPageResp{
		Campaigns:     toAnySlice(campaigns.Items),
		CampaignTotal: campaigns.Total,
		Accounts:      toAnySlice(accounts),
		Templates:     toAnySlice(templates),
		Page:          page,

		ListQuery: mailPageQuery(page),
	}
	view.Pagination = pagination.Page{
		Total: campaigns.Total, Page: page, Limit: mailCampaignsPageSize, Base: "/admin/mail/campaigns",
	}
	pageview.RenderPage(c, CampaignsPageTemplate, view)
}

func mailCampaignsErrData(c *gin.Context, err error) *CampaignsPageResp {
	return &CampaignsPageResp{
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
		response.ParamError(c)
		return
	}
	page := mailPageNumber(crq.Page)
	report, err := h.mail.CampaignReport(ctx, id, page, mailCampaignsPageSize)
	if err != nil {
		mailJump(c, false, mailErrMsg(c, err))
		return
	}

	if report.Total > 0 {
		if maxPage := int((report.Total + mailCampaignsPageSize - 1) / mailCampaignsPageSize); page > maxPage {
			page = maxPage
			if report, err = h.mail.CampaignReport(ctx, id, page, mailCampaignsPageSize); err != nil {
				mailJump(c, false, mailErrMsg(c, err))
				return
			}
		}
	}
	view := &CampaignReportPageResp{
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
		TargetTags: splitTagInput(form.TargetTags),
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
	if _, err := h.mail.StartCampaign(c.Request.Context(), &maildto.StartCampaignReq{
		CampaignID: mailIDOfText(form.ID),
	}); err != nil {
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
