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
	"go_wp/pkg/web"
)

// AccountsPageTemplate 是发信账号页模板。
const AccountsPageTemplate = "admin/mail/mail.html"

// MailAccountFormPageTemplate 是发信账号新建 / 编辑页模板。
const MailAccountFormPageTemplate = "admin/mail/mail_account_form.html"

// MailPage 渲染发信账号页。
func (h *Handle) MailPage(c *web.Ctx) (any, error) {
	aq, err := binding.Query[maildto.MailAccountQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	rows, pg, err := h.svc.ListAccountsPage(ctx, "", mailservice.ListPageNumber(aq.AccountPage), mailListPageSize)
	if err != nil {
		return nil, err
	}
	return &maildto.AccountsPageResp{
		Accounts:        utils.AnySlice(rows),
		Pagination:      pg,
		HasCipherSecret: h.svc.HasCipherSecret(),
	}, nil
}

// MailAccountNewPage 渲染发信账号新建页。
func (h *Handle) MailAccountNewPage(c *web.Ctx) (any, error) {
	return &maildto.MailAccountFormPageResp{HasCipherSecret: h.svc.HasCipherSecret()}, nil
}

// MailAccountEditPage 渲染发信账号编辑页。
func (h *Handle) MailAccountEditPage(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "no-store")
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	account, err := h.svc.GetAccount(ctx, query.ID)
	if err != nil {
		return nil, err
	}
	return &maildto.MailAccountFormPageResp{
		Account:         account,
		HasCipherSecret: h.svc.HasCipherSecret(),
	}, nil
}

// MailAccountSave 保存发信账号。
func (h *Handle) MailAccountSave(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailAccountSaveForm](c)
	if err != nil {
		return mailInvalidParamErr()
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

	ctx := c.Request().Context()
	if req.ID > 0 {
		_, err = h.svc.UpdateAccount(ctx, req)
	} else {
		_, err = h.svc.CreateAccount(ctx, req)
	}
	if err != nil {
		return err
	}

	return nil
}

// MailAccountDelete 删除发信账号。
func (h *Handle) MailAccountDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	err = h.svc.DeleteAccount(ctx, mailIDOfText(form.ID))
	if err != nil {
		return err
	}

	return nil
}

// MailAccountDefault 设为默认发信账号。
func (h *Handle) MailAccountDefault(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	err = h.svc.SetDefaultAccount(ctx, mailIDOfText(form.ID))
	if err != nil {
		return err
	}

	return nil
}

// MailAccountTest 发送测试邮件。
func (h *Handle) MailAccountTest(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailAccountTestForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	res, err := h.svc.TestSend(ctx, &maildto.TestSendReq{
		AccountID: mailIDOfText(form.ID),
		ToEmail:   form.ToEmail,
		Lang:      response.RequestLanguage(c),
	})
	if err != nil {
		return err
	}
	if !res.OK {
		if msg := mailTestSendFailedMsg(c, res.ErrorKind, res.Error); !msg.Empty() {
			return facing.WithStatus(facing.NewMessage(msg.Key, msg.Fallback), http.StatusBadRequest)
		}
		return mailBadReq(mailenums.Err(mailenums.ErrInternal))
	}

	return nil
}

// MailAccountsBulkDelete 批量删除发信账号。
func (h *Handle) MailAccountsBulkDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDsForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ids, err := mailBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	_, err = h.svc.DeleteAccounts(ctx, &maildto.DeleteIDsReq{IDs: ids})
	if err != nil {
		return err
	}

	return nil
}

// MailAccountResume 人工恢复被风控暂停的账号。
func (h *Handle) MailAccountResume(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	rerr := h.svc.ResumeAccount(ctx, mailIDOfText(form.ID))
	if rerr != nil {
		return rerr
	}

	return nil
}
