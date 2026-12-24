package mailhttp

import (
	"errors"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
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
func (h *Handle) MailContactsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.ContactListQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	filter, hasFilter := mailservice.ContactListFilter(query)
	contacts, err := h.svc.ListContacts(ctx, filter)
	if err != nil {
		return nil, err
	}
	tags, err := h.svc.ListContactTags(ctx)
	if err != nil {
		return nil, err
	}
	return &maildto.ContactsPageResp{
		Contacts: contacts.Items, Pagination: contacts.Pagination,
		Keyword: filter.Keyword, Statuses: filter.Statuses, Tags: query.Tags,
		TagOptions: tags, HasFilter: hasFilter,
	}, nil
}

// MailContactNewPage 渲染联系人新建页。
func (h *Handle) MailContactNewPage(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	tags, err := h.svc.ListContactTags(ctx)
	if err != nil {
		return nil, err
	}
	return &maildto.ContactFormPageResp{
		TagOptions: tags,
	}, nil
}

// MailContactEditPage 渲染联系人编辑页。
func (h *Handle) MailContactEditPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	contact, err := h.svc.GetContact(ctx, query.ID)
	if err != nil {
		c.SetScene("mail.contactEdit")
		return nil, err
	}
	tags, err := h.svc.ListContactTags(ctx)
	if err != nil {
		return nil, err
	}
	return &maildto.ContactFormPageResp{
		Contact: contact, TagOptions: tags,
	}, nil
}

// MailContactImportPage 渲染联系人导入页。
func (h *Handle) MailContactImportPage(c *web.Ctx) (any, error) {
	return &maildto.ContactFormPageResp{}, nil
}

// MailContactImport 导入联系人。
func (h *Handle) MailContactImport(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailContactImportForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	req := &maildto.ImportContactsReq{
		Content:         []byte(form.Content),
		ConsentDeclared: form.ConsentDeclared == "1" || form.ConsentDeclared == "on" || form.ConsentDeclared == "true",
		ConsentSource:   form.ConsentSource,
		UpdateExisting:  form.UpdateExisting == "1" || form.UpdateExisting == "on" || form.UpdateExisting == "true",
		DefaultTags:     splitTagInput(form.Tags),
	}

	ctx := c.Request().Context()
	_, err = h.svc.ImportContacts(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// MailContactStatus 改单条联系人状态。
func (h *Handle) MailContactStatus(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailContactStatusForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	req := &maildto.UpdateContactStatusReq{
		ID:     mailIDOfText(form.ID),
		Status: form.Status,
		Note:   form.Note,
	}

	ctx := c.Request().Context()
	err = h.svc.UpdateContactStatus(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// MailContactsBulkStatus 批量改联系人状态。
func (h *Handle) MailContactsBulkStatus(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailContactBulkStatusForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	target := strings.TrimSpace(form.Status)
	switch target {
	case "subscribed", "pending", "unsubscribed":
	default:
		return mailBadReq(facing.New(mailenums.NoticeContactStatusBad))
	}

	ids, err := mailBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	// 一次 service 调用：整批同一事务，任一条不存在或写库失败都整批回滚。
	ctx := c.Request().Context()
	err = h.svc.UpdateContactsStatus(ctx, &maildto.UpdateContactsStatusReq{
		IDs: ids, Status: target,
	})
	if err != nil {
		return err
	}

	return nil
}

// MailMarketingRedirect 把历史入口 /admin/mail/marketing 跳到联系人页。
func (h *Handle) MailMarketingRedirect(c *web.Ctx) (web.Result, error) {
	// 查询参数经 DTO 绑定：键名与列表页链接一致，不手工逐个读查询串。
	lq, err := binding.Query[maildto.ContactListQuery](c)
	if err != nil {
		return nil, err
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
	return nil, nil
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

// ContactSave 保存单条联系人。
func (h *Handle) ContactSave(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailContactSaveForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	id, err := mailContactUintOfText(form.ID)
	if err != nil {
		return mailInvalidParamErr()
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

	ctx := c.Request().Context()
	if req.ID > 0 {
		err = h.svc.UpdateContact(ctx, req)
	} else {
		_, err = h.svc.CreateContact(ctx, req)
	}
	if err != nil {
		return err
	}

	return nil
}

// ContactDelete 删除单条或批量联系人。
func (h *Handle) ContactDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailContactDeleteForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	hasIDs := len(form.IDs) > 0
	id := mailIDOfText(form.ID)
	hasID := strings.TrimSpace(form.ID) != ""
	if hasIDs == hasID {
		return mailInvalidParamErr()
	}

	operator := mailContactOperator(c)
	ctx := c.Request().Context()

	if hasID {
		if id == 0 {
			return mailInvalidParamErr()
		}
		deleted, err := h.svc.DeleteContacts(ctx, &maildto.DeleteContactsReq{
			IDs: []uint64{id}, OperatorID: operator,
		})
		if err != nil {
			return err
		}
		if deleted == 0 {
			return mailBadReq(mailenums.Err(mailenums.ErrContactNotFound))
		}
		return nil
	}

	ids, err := mailBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	// 一次 service 调用：整批同一事务，任一条失败整批回滚。
	_, err = h.svc.DeleteContacts(ctx, &maildto.DeleteContactsReq{
		IDs: ids, OperatorID: operator,
	})
	if err != nil {
		return err
	}

	return nil
}

// ContactTag 给联系人批量加/减标签。
func (h *Handle) ContactTag(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailContactTagForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	addTags, removeTags := splitTagInput(form.Add), splitTagInput(form.Remove)
	if len(addTags) == 0 && len(removeTags) == 0 {
		return mailBadReq(mailenums.Err(mailenums.ErrContactTagEmpty))
	}

	ids, err := mailBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	operator := mailContactOperator(c)
	ctx := c.Request().Context()

	// 一次 service 调用：加与减、整批联系人在同一事务里完成。
	_, terr := h.svc.TagContacts(ctx, &maildto.TagContactsReq{
		IDs:        ids,
		Add:        addTags,
		Remove:     removeTags,
		OperatorID: operator,
	})
	if terr != nil {
		return terr
	}

	return nil
}
