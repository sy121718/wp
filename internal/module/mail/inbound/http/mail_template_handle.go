package mailhttp

import (
	"net/http"

	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	// TemplatesPageTemplate 是邮件模板列表页模板。
	TemplatesPageTemplate = "admin/mail/mail_templates.html"
	// TemplateEditorPageTemplate 是模板编辑器页模板。
	TemplateEditorPageTemplate = "admin/mail/mail_template_editor.html"
)

// MailTemplatesPage 渲染邮件模板列表页。
func (h *Handle) MailTemplatesPage(c *web.Ctx) (web.Result, error) {
	tq, err := binding.Query[maildto.MailTemplateQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	filter := mailservice.TemplateListFilter(tq)
	rows, pg, err := h.svc.ListTemplatesPage(ctx, filter, mailservice.ListPageNumber(tq.Page), mailListPageSize)
	if err != nil {
		return nil, err
	}
	locales, err := h.svc.TemplateLocales(ctx)
	if err != nil {
		return nil, err
	}
	return c.View(TemplatesPageTemplate, &maildto.TemplatesPageResp{
		Templates:     utils.AnySlice(rows),
		TemplateTotal: pg.Total,
		Keyword:       filter.Keyword,
		Locale:        filter.Locale,
		HasLocale:     filter.HasLocale,
		HasFilter:     filter.HasFilter,
		LocaleOptions: locales,
		Pagination:    pg,
	}), nil
}

// MailTemplateSave 保存邮件模板（HTML 片段出口）。
func (h *Handle) MailTemplateSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailTemplateSaveForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	req := &maildto.SaveTemplateReq{
		TemplateKey: form.TemplateKey,
		Locale:      form.Locale,
		Name:        form.Name,
		Subject:     form.Subject,
		Variables:   splitTagInput(form.Variables),
		BodyHTML:    form.BodyHTML,
		BodyText:    form.BodyText,
		OperatorID:  builtin.CurrentUserID(c),
		BaseVersion: int64(int(mailIDOfText(form.BaseVersion))),
	}
	if _, err := h.svc.UpsertTemplate(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailTemplateDelete 删除邮件模板（HTML 片段出口）。
func (h *Handle) MailTemplateDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailTemplateDeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.DeleteTemplate(c.Request().Context(), form.TemplateKey, form.Locale); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailTemplatesBulkDelete 批量删除邮件模板（HTML 片段出口）。
func (h *Handle) MailTemplatesBulkDelete(c *web.Ctx) {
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
	if _, err := h.svc.DeleteTemplates(c.Request().Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailTemplateEditor 渲染模板编辑器。
func (h *Handle) MailTemplateEditor(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailTemplateKeyQuery](c)
	if err != nil {
		return nil, err
	}
	item, meta, err := h.svc.TemplateForEditor(c.Request().Context(), query.TemplateKey, query.Locale)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	return c.View(TemplateEditorPageTemplate, &maildto.TemplateEditorPageResp{T: item, MetaJSON: string(raw)}), nil
}
