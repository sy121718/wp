package mailhttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	// MailCampaignAssignFormTemplate 是邮件活动分配抽屉：模块表单外壳 + 公共字段片段。
	MailCampaignAssignFormTemplate = "admin/mail/drawers/mail_campaign_assign_form.html"
)

// MailCampaignAssignForm 渲染邮件活动分配抽屉。
func (h *Handle) MailCampaignAssignForm(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[maildto.MailCampaignAssignQueryReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	if _, err := h.svc.GetCampaign(ctx, q.RecordID); err != nil {
		return nil, err
	}
	recordID := strconv.FormatUint(q.RecordID, 10)
	admins, roles, err := mailservice.CampaignAssignmentOptions(ctx, h.assignments, h.assignables, recordID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(MailCampaignAssignFormTemplate, &assignment.FormView{RecordID: recordID, Admins: admins, Roles: roles}), nil
}

// MailCampaignAssignSave 整体替换邮件活动的分配。
func (h *Handle) MailCampaignAssignSave(c *web.Ctx) {
	form, err := binding.ParseForm[maildto.MailCampaignAssignFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	recordID := strings.TrimSpace(form.RecordID)
	campaignID, perr := strconv.ParseUint(recordID, 10, 64)
	if recordID == "" || perr != nil || campaignID == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if _, gerr := h.svc.GetCampaign(c.Request().Context(), campaignID); gerr != nil {
		pageview.FailScene(c, "mail", gerr)
		return
	}
	if err := h.assignments.Replace(c.Request().Context(), mailservice.CampaignAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c)); err != nil {
		pageview.FailScene(c, "mail", err)
		return
	}
	pageview.Success(c)
}
