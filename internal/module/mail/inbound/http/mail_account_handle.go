package mailhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

// AccountsPageTemplate 是发信账号页模板。
const AccountsPageTemplate = "admin/mail/mail.html"

// MailAccountFormPageTemplate 是发信账号新建 / 编辑页模板。
const MailAccountFormPageTemplate = "admin/mail/mail_account_form.html"

// MailPage 渲染发信账号页。
func (h *mailPageHandle) MailPage(c *gin.Context) {
	ctx := c.Request.Context()

	aq, err := binding.ParseQuery[maildto.MailAccountQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	accountRows, accountTotal, accountPage, err := h.mail.ListAccountsPage(ctx, "", mailPageNumber(aq.AccountPage), mailListPageSize)
	if err != nil {
		pageview.RenderPage(c, AccountsPageTemplate, mailPageErrData(c, err))
		return
	}

	view := &maildto.AccountsPageResp{
		Accounts: utils.AnySlice(accountRows),
	}

	view.Pagination = mailListPaginationFacts(accountTotal, accountPage, "account_page", "/admin/mail")
	pageview.RenderPage(c, AccountsPageTemplate, view)
}

func mailPageErrData(c *gin.Context, err error) *maildto.AccountsPageResp {
	return &maildto.AccountsPageResp{
		Err:      mailErrMsg(c, err),
		Accounts: []any{},
	}
}

// MailAccountNewPage 渲染发信账号新建页。
func (h *mailPageHandle) MailAccountNewPage(c *gin.Context) {
	h.renderMailAccountForm(c, false)
}

// MailAccountEditPage 渲染发信账号编辑页。
func (h *mailPageHandle) MailAccountEditPage(c *gin.Context) {
	h.renderMailAccountForm(c, true)
}

// renderMailAccountForm 交付新建 / 编辑页的账号事实。
func (h *mailPageHandle) renderMailAccountForm(c *gin.Context, edit bool) {
	data := &maildto.MailAccountFormPageResp{CancelHref: "/admin/mail"}
	if edit {
		c.Header("Cache-Control", "no-store")
		query, err := binding.ParseQuery[maildto.MailIDForm](c)
		if err != nil {
			pageview.FailParam(c, "mail")
			return
		}
		id := mailIDOfText(query.ID)
		if id == 0 {
			pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
			return
		}
		list, lerr := h.mail.ListAccounts(c.Request.Context(), "")
		if lerr != nil {
			pageview.FailScene(c, mailErrScene, lerr)
			return
		}
		for _, item := range list {
			if item != nil && item.ID == id {
				data.Account = item
				break
			}
		}
		if data.Account == nil {
			pageview.FailScene(c, mailErrScene, mailenums.Err(mailenums.ErrAccountNotFound))
			return
		}
	}
	pageview.RenderPage(c, MailAccountFormPageTemplate, data)
}

// MailAccountSave 保存发信账号（HTML 片段出口）。
func (h *mailPageHandle) MailAccountSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailAccountSaveForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	req := &maildto.SaveAccountReq{
		ID:             mailIDOfText(form.ID),
		Name:           form.Name,
		Purpose:        form.Purpose,
		FromName:       form.FromName,
		FromEmail:      form.FromEmail,
		ReplyTo:        form.ReplyTo,
		Provider:       form.Provider,
		Host:           form.Host,
		Port:           int(mailIDOfText(form.Port)),
		Username:       form.Username,
		Password:       form.Password,
		Encryption:     form.Encryption,
		RatePerHour:    int(mailIDOfText(form.RatePerHour)),
		DailyLimit:     int(mailIDOfText(form.DailyLimit)),
		BounceBreakPct: int(mailIDOfText(form.BounceBreakPct)),
		DomainGapSec:   int(mailIDOfText(form.DomainGapSec)),
		SESRegion:      form.SESRegion,
		SESAccessKey:   form.SESAccessKey,
		SESSecretKey:   form.SESSecretKey,
		SESEndpointURL: form.SESEndpointURL,
		WebhookKey:     form.WebhookKey,
	}
	if req.ID > 0 {
		_, err = h.mail.UpdateAccount(c.Request.Context(), req)
	} else {
		_, err = h.mail.CreateAccount(c.Request.Context(), req)
	}
	if err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountDelete 删除发信账号（HTML 片段出口）。
func (h *mailPageHandle) MailAccountDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.mail.DeleteAccount(c.Request.Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountDefault 设为默认发信账号（HTML 片段出口）。
func (h *mailPageHandle) MailAccountDefault(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.mail.SetDefaultAccount(c.Request.Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountTest 发送测试邮件（HTML 片段出口）。
func (h *mailPageHandle) MailAccountTest(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailAccountTestForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, err := h.mail.TestSend(c.Request.Context(), &maildto.TestSendReq{
		AccountID: mailIDOfText(form.ID),
		ToEmail:   form.ToEmail,
		Lang:      response.RequestLanguage(c),
	})
	if err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	if !res.OK {
		if msg := mailTestSendFailedMsg(c, res.ErrorKind, res.Error); !msg.Empty() {
			pageview.FailStatus(c, http.StatusBadRequest, mailErrScene,
				facing.WithStatus(facing.NewMessage(msg.Key, msg.Fallback), http.StatusBadRequest))
		} else {
			pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInternal))
		}
		return
	}
	pageview.Success(c)
}

// MailAccountsBulkDelete 批量删除发信账号（HTML 片段出口）。
func (h *mailPageHandle) MailAccountsBulkDelete(c *gin.Context) {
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
	if _, err := h.mail.DeleteAccounts(c.Request.Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountResume 人工恢复被风控暂停的账号（HTML 片段出口）。
func (h *mailPageHandle) MailAccountResume(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if rerr := h.mail.ResumeAccount(c.Request.Context(), mailIDOfText(form.ID)); rerr != nil {
		pageview.FailScene(c, mailErrScene, rerr)
		return
	}
	pageview.Success(c)
}
