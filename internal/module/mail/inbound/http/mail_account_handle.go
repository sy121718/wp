package mailhttp

import (
	"net/http"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// AccountsPageTemplate 是发信账号页模板。
const AccountsPageTemplate = "admin/mail/mail.html"

// MailAccountFormPageTemplate 是发信账号新建 / 编辑页模板。
const MailAccountFormPageTemplate = "admin/mail/mail_account_form.html"

// MailPage 渲染发信账号页。
func (h *Handle) MailPage(c *web.Ctx) (web.Result, error) {
	aq, err := binding.Query[maildto.MailAccountQuery](c)
	if err != nil {
		return nil, err
	}
	rows, pg, err := h.svc.ListAccountsPage(c.Request().Context(), "", mailservice.ListPageNumber(aq.AccountPage), mailListPageSize)
	if err != nil {
		return nil, err
	}
	return c.View(AccountsPageTemplate, &maildto.AccountsPageResp{
		Accounts:        utils.AnySlice(rows),
		Pagination:      pg,
		HasCipherSecret: h.svc.HasCipherSecret(),
	}), nil
}

// MailAccountNewPage 渲染发信账号新建页。
func (h *Handle) MailAccountNewPage(c *web.Ctx) (web.Result, error) {
	return c.View(MailAccountFormPageTemplate, &maildto.MailAccountFormPageResp{HasCipherSecret: h.svc.HasCipherSecret()}), nil
}

// MailAccountEditPage 渲染发信账号编辑页。
func (h *Handle) MailAccountEditPage(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	account, err := h.svc.GetAccount(c.Request().Context(), query.ID)
	if err != nil {
		return nil, err
	}
	return c.View(MailAccountFormPageTemplate, &maildto.MailAccountFormPageResp{
		Account:         account,
		HasCipherSecret: h.svc.HasCipherSecret(),
	}), nil
}

// MailAccountSave 保存发信账号（HTML 片段出口）。
func (h *Handle) MailAccountSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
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
		SNSTopicARN:    form.SNSTopicARN,
	}
	if req.ID > 0 {
		_, err = h.svc.UpdateAccount(c.Request().Context(), req)
	} else {
		_, err = h.svc.CreateAccount(c.Request().Context(), req)
	}
	if err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountDelete 删除发信账号（HTML 片段出口）。
func (h *Handle) MailAccountDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.DeleteAccount(c.Request().Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountDefault 设为默认发信账号（HTML 片段出口）。
func (h *Handle) MailAccountDefault(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.SetDefaultAccount(c.Request().Context(), mailIDOfText(form.ID)); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountTest 发送测试邮件（HTML 片段出口）。
func (h *Handle) MailAccountTest(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailAccountTestForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.TestSend(c.Request().Context(), &maildto.TestSendReq{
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
func (h *Handle) MailAccountsBulkDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	if _, err := h.svc.DeleteAccounts(c.Request().Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailAccountResume 人工恢复被风控暂停的账号（HTML 片段出口）。
func (h *Handle) MailAccountResume(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if rerr := h.svc.ResumeAccount(c.Request().Context(), mailIDOfText(form.ID)); rerr != nil {
		pageview.FailScene(c, mailErrScene, rerr)
		return
	}
	pageview.Success(c)
}
