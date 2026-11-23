package mailhttp

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	pageview "go_wp/pkg/view"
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
	// ContactWriteResultTemplate 是联系人保存 / 导入的成功结论片段。
	ContactWriteResultTemplate = "admin/mail/mail_contact_write_result.html"

	mailContactsPageSize = 50

	mailContactsPath      = "/admin/mail/contacts"
	mailContactNewPath    = "/admin/mail/contacts/new"
	mailContactEditPath   = "/admin/mail/contacts/edit"
	mailContactImportPath = "/admin/mail/contacts/import"
	mailContactCancelHref = "/admin/mail/contacts"
)

func mailContactsClampPage(page int, total int64) int {
	if page < 1 {
		return 1
	}
	if total <= 0 {
		return 1
	}
	maxPage := int((total + mailContactsPageSize - 1) / mailContactsPageSize)
	if maxPage < 1 {
		maxPage = 1
	}
	if page > maxPage {
		return maxPage
	}
	return page
}

// MailContactsPage 渲染联系人列表页。
func (h *mailPageHandle) MailContactsPage(c *gin.Context) {
	ctx := c.Request.Context()
	lq, err := binding.ParseQuery[maildto.ContactListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	page := mailPageNumber(lq.Page)
	keyword, status, tags := lq.Keyword, lq.Status, lq.Tags
	tagList := splitTagInput(tags)

	filter := func() (*maildto.ContactListResp, error) {
		return h.mail.ListContacts(ctx, &maildto.ContactFilterReq{
			Keyword:  keyword,
			Status:   status,
			Tags:     tagList,
			Page:     page,
			PageSize: mailContactsPageSize,
		})
	}
	contacts, err := filter()
	if err != nil {
		pageview.RenderPage(c, ContactsPageTemplate, mailContactsErrData(c, err))
		return
	}

	if fixed := mailContactsClampPage(page, contacts.Total); fixed != page {
		page = fixed
		if contacts, err = filter(); err != nil {
			pageview.RenderPage(c, ContactsPageTemplate, mailContactsErrData(c, err))
			return
		}
	}

	tagOptions, tagErr := h.mail.ListContactTags(ctx)
	if tagErr != nil {
		tagOptions = nil
	}

	view := &maildto.ContactsPageResp{
		Contacts:     toAnyRows(contacts.Items),
		ContactTotal: contacts.Total,
		Page:         page,
		Keyword:      keyword,
		Status:       status,
		Tags:         tags,
		TagOptions:   toAnyRows(tagOptions),

		ListQuery: mailContactsListQuery(keyword, status, tags, page),
	}

	view.Pagination = mailContactsPagination(contacts.Total, page, keyword, status, tags)
	pageview.RenderPage(c, ContactsPageTemplate, view)
}

// MailContactNewPage 渲染联系人新建页：单实体表单，不读列表。
func (h *mailPageHandle) MailContactNewPage(c *gin.Context) {
	pageview.RenderPage(c, ContactNewPageTemplate, &maildto.ContactFormPageResp{
		TagOptions: h.contactTagOptions(c),
		CancelHref: mailContactCancelHref,
	})
}

// MailContactEditPage 渲染联系人编辑页：联系人事实由 service 读取。
func (h *mailPageHandle) MailContactEditPage(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	id := mailIDOfText(query.ID)
	if id == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	contact, err := h.mail.GetContact(c.Request.Context(), id)
	if err != nil {
		pageview.FailScene(c, "mail.contactEdit", err)
		return
	}
	pageview.RenderPage(c, ContactEditPageTemplate, &maildto.ContactFormPageResp{
		Contact:    contact,
		TagOptions: h.contactTagOptions(c),
		CancelHref: mailContactCancelHref,
	})
}

// MailContactImportPage 渲染联系人导入页：单任务表单。
func (h *mailPageHandle) MailContactImportPage(c *gin.Context) {
	pageview.RenderPage(c, ContactImportPageTemplate, &maildto.ContactFormPageResp{
		CancelHref: mailContactCancelHref,
	})
}

// contactTagOptions 读取标签候选；读失败按空候选处理（只做输入提示，不阻断表单）。
func (h *mailPageHandle) contactTagOptions(c *gin.Context) []string {
	tags, err := h.mail.ListContactTags(c.Request.Context())
	if err != nil {
		return nil
	}
	return tags
}

// contactWriteOK 渲染联系人保存 / 导入的成功结论片段；回列表的链接由发起表单认领。
func contactWriteOK(c *gin.Context) {
	pageview.RenderFragment(c, ContactWriteResultTemplate, nil)
}

func mailContactsPagination(total int64, page int, keyword, status, tags string) pagination.Page {
	return pagination.Page{
		Total: total, Page: page, Limit: mailContactsPageSize,
		Base: reqparams.FilterBaseURL(mailContactsPath, map[string]string{
			"keyword": keyword, "status": status, "tags": tags,
		}),
	}
}

func mailContactsListQuery(keyword, status, tags string, page int) string {
	params := map[string]string{"keyword": keyword, "status": status, "tags": tags}
	if page > 1 {
		params["page"] = strconv.Itoa(page)
	}
	return mailListQuery(params)
}

func mailContactsErrData(c *gin.Context, err error) *maildto.ContactsPageResp {
	return &maildto.ContactsPageResp{
		Err:        mailErrMsg(c, err),
		Contacts:   []any{},
		Page:       1,
		TagOptions: []any{},

		ListQuery: "",
	}
}

// MailContactImport 导入联系人（HTML 片段出口）。
func (h *mailPageHandle) MailContactImport(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if _, err := h.mail.ImportContacts(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	contactWriteOK(c)
}

// MailContactStatus 改单条联系人状态（HTML 片段出口）。
func (h *mailPageHandle) MailContactStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if err := h.mail.UpdateContactStatus(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailContactsBulkStatus 批量改联系人状态（HTML 片段出口）。
func (h *mailPageHandle) MailContactsBulkStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if err := h.mail.UpdateContactsStatus(c.Request.Context(), &maildto.UpdateContactsStatusReq{
		IDs: ids, Status: target,
	}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailMarketingRedirect 把历史入口 /admin/mail/marketing 跳到联系人页。
func (h *mailPageHandle) MailMarketingRedirect(c *gin.Context) {
	// 查询参数经 DTO 绑定：键名与列表页链接一致，不手工逐个读查询串。
	lq, err := binding.ParseQuery[maildto.ContactListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	query := url.Values{}
	for key, value := range map[string]string{
		"keyword": lq.Keyword, "status": lq.Status, "page": lq.Page,
	} {
		if v := strings.TrimSpace(value); v != "" {
			query.Set(key, v)
		}
	}
	target := mailContactsPath
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}
	c.Redirect(http.StatusFound, target)
}

// ------------------------------------------------------ 联系人 HTML 写端点

func mailContactOperator(c *gin.Context) uint64 {
	if id := builtin.GetUserID(c); id > 0 {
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
func (h *Handle) ContactSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
		if err := h.svc.UpdateContact(c.Request.Context(), req); err != nil {
			pageview.FailScene(c, mailErrScene, err)
			return
		}
	} else if _, err := h.svc.CreateContact(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	contactWriteOK(c)
}

// ContactDelete 删除单条或批量联系人（HTML 片段出口）。
func (h *Handle) ContactDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
		deleted, err := h.svc.DeleteContacts(c.Request.Context(), &maildto.DeleteContactsReq{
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
	if _, err := h.svc.DeleteContacts(c.Request.Context(), &maildto.DeleteContactsReq{
		IDs: ids, OperatorID: operator,
	}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// ContactTag 给联系人批量加/减标签（HTML 片段出口）。
func (h *Handle) ContactTag(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	if _, terr := h.svc.TagContacts(c.Request.Context(), &maildto.TagContactsReq{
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
