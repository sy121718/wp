package mailhttp

import (
	"errors"
	"strings"

	"go_wp/internal/middleware/builtin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

// MailPage 渲染发信账号页。
func (h *Handle) MailPage(c *web.Ctx) (any, error) {
	aq, err := binding.Query[maildto.MailAccountQuery](c)
	if err != nil {
		return nil, err
	}
	rows, pg, err := h.svc.ListAccountsPage(c.Context(), "", mailservice.ListPageNumber(aq.AccountPage), mailListPageSize)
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
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	account, err := h.svc.GetAccount(c.Context(), query.ID)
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
	form, err := binding.Form[maildto.MailAccountSaveForm](c)
	if err != nil {
		return err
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

	ctx := c.Context()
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
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return err
	}

	return h.svc.DeleteAccount(c.Context(), mailIDOfText(form.ID))
}

// MailAccountDefault 设为默认发信账号。
func (h *Handle) MailAccountDefault(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return err
	}

	return h.svc.SetDefaultAccount(c.Context(), mailIDOfText(form.ID))
}

// MailAccountTestForm 仅在打开抽屉时核实账号，模板只提交该账号的 ID 和收件人。
func (h *Handle) MailAccountTestForm(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	if _, err = h.svc.GetAccount(c.Context(), query.ID); err != nil {
		return nil, err
	}
	return query, nil
}

// MailAccountTest 发送测试邮件。
func (h *Handle) MailAccountTest(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailAccountTestForm](c)
	if err != nil {
		return err
	}

	res, err := h.svc.TestSend(c.Context(), &maildto.TestSendReq{
		AccountID: mailIDOfText(form.ID),
		ToEmail:   form.ToEmail,
		Lang:      response.RequestLanguage(c),
	})
	if err != nil {
		return err
	}
	if !res.OK {
		if strings.TrimSpace(res.Error) != "" {
			logger.Scene(mailErrScene).
				With("user_id", builtin.CurrentUserID(c)).
				With("path", c.Request().URL.Path).
				With("kind", res.ErrorKind).
				Error(errors.New(res.Error), "测试邮件发送失败")
		}
		return mailenums.TestSendFailure(res.ErrorKind)
	}

	return nil
}

// MailAccountsBulkDelete 批量删除发信账号。
func (h *Handle) MailAccountsBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDsForm](c)
	if err != nil {
		return err
	}

	ids, err := mailservice.NormalizeBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	_, err = h.svc.DeleteAccounts(c.Context(), &maildto.DeleteIDsReq{IDs: ids})
	return err
}

// MailAccountResume 人工恢复被风控暂停的账号。
func (h *Handle) MailAccountResume(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return err
	}

	return h.svc.ResumeAccount(c.Context(), mailIDOfText(form.ID))
}
