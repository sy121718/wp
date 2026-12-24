package mailhttp

import (
	"errors"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"

	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"

	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	// ContactsPageTemplate 是联系人列表页模板。
	ContactsPageTemplate = "admin/mail/mail_contacts.html"
	// ContactNewPageTemplate 是联系人新建页模板。
	ContactNewPageTemplate = "admin/mail/mail_contact_new.html"
	// ContactEditPageTemplate 是联系人编辑页模板。
	ContactEditPageTemplate = "admin/mail/mail_contact_edit.html"
	// ContactImportPageTemplate 是联系人导入页模板。
	ContactImportPageTemplate = "admin/mail/mail_contact_import.html"

	mailContactsPath = "/admin/mail/contacts"
)

// MailContactsPage 渲染联系人列表页。
func (h *Handle) MailContactsPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.ContactListQuery](c)
	if err != nil {
		return nil, err
	}
	filter, hasFilter := mailservice.ContactListFilter(query)
	contacts, err := h.svc.ListContacts(c.Request().Context(), filter)
	if err != nil {
		return nil, err
	}
	tags, err := h.svc.ListContactTags(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return c.View(ContactsPageTemplate, &maildto.ContactsPageResp{
		Contacts: contacts.Items, Pagination: contacts.Pagination,
		Keyword: filter.Keyword, Statuses: filter.Statuses, Tags: query.Tags,
		TagOptions: tags, HasFilter: hasFilter,
	}), nil
}

// MailContactNewPage 渲染联系人新建页。
func (h *Handle) MailContactNewPage(c *web.Ctx) (web.Result, error) {
	tags, err := h.svc.ListContactTags(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return c.View(ContactNewPageTemplate, &maildto.ContactFormPageResp{
		TagOptions: tags,
	}), nil
}

// MailContactEditPage 渲染联系人编辑页。
func (h *Handle) MailContactEditPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	contact, err := h.svc.GetContact(c.Request().Context(), query.ID)
	if err != nil {
		c.SetScene("mail.contactEdit")
		return nil, err
	}
	tags, err := h.svc.ListContactTags(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return c.View(ContactEditPageTemplate, &maildto.ContactFormPageResp{
		Contact: contact, TagOptions: tags,
	}), nil
}

// MailContactImportPage 渲染联系人导入页。
func (h *Handle) MailContactImportPage(c *web.Ctx) (web.Result, error) {
	return c.View(ContactImportPageTemplate, &maildto.ContactFormPageResp{}), nil
}

// MailContactImport 导入联系人（HTML 片段出口）。
func (h *Handle) MailContactImport(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailContactImportForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	req := &maildto.ImportContactsReq{
		Content:         []byte(form.Content),
		ConsentDeclared: form.ConsentDeclared == "1" || form.ConsentDeclared == "on" || form.ConsentDeclared == "true",
		ConsentSource:   form.ConsentSource,
		UpdateExisting:  form.UpdateExisting == "1" || form.UpdateExisting == "on" || form.UpdateExisting == "true",
		DefaultTags:     splitTagInput(form.Tags),
	}
	if _, err := h.svc.ImportContacts(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailContactStatus 改单条联系人状态（HTML 片段出口）。
func (h *Handle) MailContactStatus(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailContactStatusForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	req := &maildto.UpdateContactStatusReq{
		ID:     mailIDOfText(form.ID),
		Status: form.Status,
		Note:   form.Note,
	}
	if err := h.svc.UpdateContactStatus(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailContactsBulkStatus 批量改联系人状态（HTML 片段出口）。
func (h *Handle) MailContactsBulkStatus(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailContactBulkStatusForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	target := strings.TrimSpace(form.Status)
	switch target {
	case "subscribed", "pending", "unsubscribed":
	default:
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, facing.New(mailenums.NoticeContactStatusBad))
		return
	}

	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	// 一次 service 调用：整批同一事务，任一条不存在或写库失败都整批回滚。
	if err := h.svc.UpdateContactsStatus(c.Request().Context(), &maildto.UpdateContactsStatusReq{
		IDs: ids, Status: target,
	}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailMarketingRedirect 把历史入口 /admin/mail/marketing 跳到联系人页。
func (h *Handle) MailMarketingRedirect(c *web.Ctx) {
	// 查询参数经 DTO 绑定：键名与列表页链接一致，不手工逐个读查询串。
	lq, err := binding.ParseQuery[maildto.ContactListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	query := url.Values{}
	for key, value := range map[string]string{
		"keyword": lq.Keyword, "page": lq.Page,
	} {
		if v := strings.TrimSpace(value); v != "" {
			query.Set(key, v)
		}
	}
	for _, s := range lq.Statuses {
		if v := strings.TrimSpace(s); v != "" {
			query.Add("status", v)
		}
	}
	target := mailContactsPath
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}
	c.Redirect(http.StatusFound, target)
}

// ------------------------------------------------------ 联系人 HTML 写端点

func mailContactOperator(c *web.Ctx) uint64 {
	if id := mw.GetUserID(c); id > 0 {
		return uint64(id)
	}
	return 0
}

func mailContactUintOfText(text string) (uint64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	if text[0] < '0' || text[0] > '9' {
		return 0, errors.New("id 不是非负整数")
	}
	return strconv.ParseUint(text, 10, 64)
}

// ContactSave 保存单条联系人（HTML 片段出口）。
func (h *Handle) ContactSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailContactSaveForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	id, err := mailContactUintOfText(form.ID)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	req := &maildto.SaveContactReq{
		ID:            id,
		Email:         form.Email,
		Name:          form.Name,
		Tags:          splitTagInput(form.Tags),
		Source:        form.Source,
		ConsentSource: form.ConsentSource,
		Status:        form.Status,
		OperatorID:    mailContactOperator(c),
	}
	if req.ID > 0 {
		if err := h.svc.UpdateContact(c.Request().Context(), req); err != nil {
			pageview.FailScene(c, mailErrScene, err)
			return
		}
	} else if _, err := h.svc.CreateContact(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// ContactDelete 删除单条或批量联系人（HTML 片段出口）。
func (h *Handle) ContactDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailContactDeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	hasIDs := len(form.IDs) > 0
	id := mailIDOfText(form.ID)
	hasID := strings.TrimSpace(form.ID) != ""
	if hasIDs == hasID {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	operator := mailContactOperator(c)

	if hasID {
		if id == 0 {
			pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
			return
		}
		deleted, err := h.svc.DeleteContacts(c.Request().Context(), &maildto.DeleteContactsReq{
			IDs: []uint64{id}, OperatorID: operator,
		})
		if err != nil {
			pageview.FailScene(c, mailErrScene, err)
			return
		}
		if deleted == 0 {
			pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrContactNotFound))
			return
		}
		pageview.Success(c)
		return
	}

	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	// 一次 service 调用：整批同一事务，任一条失败整批回滚。
	if _, err := h.svc.DeleteContacts(c.Request().Context(), &maildto.DeleteContactsReq{
		IDs: ids, OperatorID: operator,
	}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// ContactTag 给联系人批量加/减标签（HTML 片段出口）。
func (h *Handle) ContactTag(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailContactTagForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	addTags, removeTags := splitTagInput(form.Add), splitTagInput(form.Remove)
	if len(addTags) == 0 && len(removeTags) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrContactTagEmpty))
		return
	}
	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	operator := mailContactOperator(c)
	// 一次 service 调用：加与减、整批联系人在同一事务里完成。
	if _, terr := h.svc.TagContacts(c.Request().Context(), &maildto.TagContactsReq{
		IDs:        ids,
		Add:        addTags,
		Remove:     removeTags,
		OperatorID: operator,
	}); terr != nil {
		pageview.FailScene(c, mailErrScene, terr)
		return
	}
	pageview.Success(c)
}
