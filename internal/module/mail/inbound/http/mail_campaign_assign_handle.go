package mailhttp

import (
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

const (
	// MailCampaignAssignFormTemplate 是邮件活动分配抽屉：模块表单外壳 + 公共字段片段。
	MailCampaignAssignFormTemplate = "admin/mail/drawers/mail_campaign_assign_form.html"
)

// MailCampaignAssignForm 渲染邮件活动分配抽屉。
func (h *Handle) MailCampaignAssignForm(c *web.Ctx) (any, error) {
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
	return &assignment.FormView{RecordID: recordID, Admins: admins, Roles: roles}, nil
}

// MailCampaignAssignSave 整体替换邮件活动的分配。
func (h *Handle) MailCampaignAssignSave(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailCampaignAssignFormReq](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	recordID := strings.TrimSpace(form.RecordID)
	campaignID, perr := strconv.ParseUint(recordID, 10, 64)
	if recordID == "" || perr != nil || campaignID == 0 {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	_, gerr := h.svc.GetCampaign(ctx, campaignID)
	if gerr != nil {
		return gerr
	}

	err = h.assignments.Replace(ctx, mailservice.CampaignAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c))
	if err != nil {
		return err
	}

	return nil
}
