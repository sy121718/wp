package mailhttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/casbin"
	pageview "go_wp/pkg/view"
)

const (
	mailCampaignAssignModule = "mail_campaign"
	// MailCampaignAssignFormTemplate 是邮件活动分配抽屉：模块表单外壳 + 公共字段片段。
	MailCampaignAssignFormTemplate = "admin/mail/drawers/mail_campaign_assign_form.html"
)

func mailCampaignListPath(mineOnly bool) string {
	if mineOnly {
		return "/admin/my/mail-campaigns"
	}
	return "/admin/mail/campaigns"
}

// myMailCampaignIDs 返回分配给我或我的角色的邮件活动 id。
func (h *mailPageHandle) myMailCampaignIDs(c *gin.Context) ([]uint64, error) {
	if h.assignments == nil {
		return []uint64{}, nil
	}
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return []uint64{}, nil
	}
	roles, err := casbin.GetRoleCodesByUserID(strconv.FormatUint(uid, 10))
	if err != nil {
		return nil, err
	}
	keys, err := h.assignments.VisibleRecordIDs(c.Request.Context(), mailCampaignAssignModule, uid, roles)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(keys))
	for _, key := range keys {
		if id, perr := strconv.ParseUint(key, 10, 64); perr == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// MailCampaignAssignForm 渲染邮件活动分配抽屉。
func (h *mailPageHandle) MailCampaignAssignForm(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailCampaignAssignQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	recordID := strings.TrimSpace(query.RecordID)
	campaignID, perr := strconv.ParseUint(recordID, 10, 64)
	if recordID == "" || perr != nil || campaignID == 0 {
		pageview.FailParam(c, "mail")
		return
	}
	if _, gerr := h.mail.GetCampaign(c.Request.Context(), campaignID); gerr != nil {
		pageview.FailScene(c, "mail", gerr)
		return
	}
	view := &assignment.FormView{
		Action:   "/admin/mail-campaigns/assign",
		CSRF:     pageview.CSRF(c),
		RecordID: recordID,
	}
	subjects, serr := h.assignments.Subjects(c.Request.Context(), mailCampaignAssignModule, recordID)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	checked := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		checked[sub.Type+"\x00"+sub.Key] = true
	}
	catalog, cerr := h.assignables.AssignableSubjects(c.Request.Context())
	if cerr != nil {
		pageview.FailScene(c, "mail", cerr)
		return
	}
	for _, item := range catalog {
		opt := assignment.Option{Type: item.Type, Key: item.Key, Label: item.Label}
		opt.Checked = checked[item.Type+"\x00"+item.Key]
		switch item.Type {
		case assignment.SubjectAdmin:
			view.Admins = append(view.Admins, opt)
		case assignment.SubjectRole:
			view.Roles = append(view.Roles, opt)
		}
	}
	pageview.RenderFragment(c, MailCampaignAssignFormTemplate, view)
}

// MailCampaignAssignSave 整体替换邮件活动的分配。
func (h *mailPageHandle) MailCampaignAssignSave(c *gin.Context) {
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
	if _, gerr := h.mail.GetCampaign(c.Request.Context(), campaignID); gerr != nil {
		pageview.FailScene(c, "mail", gerr)
		return
	}
	if err := h.assignments.Replace(c.Request.Context(), mailCampaignAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c)); err != nil {
		pageview.FailScene(c, "mail", err)
		return
	}
	pageview.Success(c)
}
