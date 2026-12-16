package mailhttp

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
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
func (h *Handle) MailTemplatesPage(c *web.Ctx) {
	tq, err := binding.ParseQuery[maildto.MailTemplateQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	view, err := h.templatesPageView(c, tq)
	if err != nil {
		pageview.RenderPage(c, TemplatesPageTemplate, mailTemplatesErrData(c, err))
		return
	}
	pageview.RenderPage(c, TemplatesPageTemplate, view)
}

// templatesPageView 装配模板列表页：筛选 → 取页 → 语言清单 → 分页事实。
func (h *Handle) templatesPageView(c *web.Ctx, tq *maildto.MailTemplateQuery) (*maildto.TemplatesPageResp, error) {
	ctx := c.Request().Context()
	// locale= 出现即按语言过滤（空串 = 只看「通用」模板）：用「参数是否出现」而不是
	// 「是否为空」判定，否则「只看通用」没法表达。
	filter := maildto.TemplateFilter{Keyword: tq.Keyword}
	if c.QueryValue("locale") != "" || strings.Contains(c.Request().URL.RawQuery, "locale=") {
		filter.Locale, filter.HasLocale = tq.Locale, true
	}
	rows, total, page, err := h.svc.ListTemplatesPage(ctx, filter, mailPageNumber(tq.Page), mailListPageSize)
	if err != nil {
		return nil, err
	}
	locales, lerr := h.svc.TemplateLocales(ctx)
	if lerr != nil {
		locales = nil
	}
	view := &maildto.TemplatesPageResp{
		Templates:     utils.AnySlice(rows),
		TemplateTotal: total,
		Keyword:       tq.Keyword,
		Locale:        filter.Locale,
		LocaleOptions: locales,
	}
	view.HasFilter = view.ComputeHasFilter()
	view.Pagination = mailListPaginationFacts(total, page, "page", "/admin/mail/templates")
	view.Pagination.Base = mailTemplateFilterBase(*tq)
	return view, nil
}

// mailTemplateFilterBase 让翻页保住当前筛选（关键词进 URL，语言仅在选中时出现）。
func mailTemplateFilterBase(q maildto.MailTemplateQuery) string {
	base := "/admin/mail/templates"
	params := make([]string, 0, 2)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		params = append(params, "keyword="+url.QueryEscape(kw))
	}
	if q.Locale != "" {
		params = append(params, "locale="+url.QueryEscape(q.Locale))
	}
	if len(params) == 0 {
		return base
	}
	return base + "?" + strings.Join(params, "&")
}

func mailTemplatesErrData(c *web.Ctx, err error) *maildto.TemplatesPageResp {
	return &maildto.TemplatesPageResp{
		Err:       mailErrMsg(c, err),
		Templates: []any{},
	}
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
func (h *Handle) MailTemplateEditor(c *web.Ctx) {
	tq, err := binding.ParseQuery[maildto.MailTemplateQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	item := h.templateForEditor(c.Request().Context(),
		strings.TrimSpace(tq.TemplateKey), strings.TrimSpace(tq.Locale))
	metaJSON, _ := json.Marshal(maildto.TemplateEditorMeta{
		Tree: templateTreeOf(item), CompiledHTML: item.BodyCompiledHTML, CompiledText: item.BodyCompiledText,
		Version: item.Version,
	})
	pageview.RenderPage(c, TemplateEditorPageTemplate, &maildto.TemplateEditorPageResp{
		T:        item,
		MetaJSON: utils.JsonSafe(string(metaJSON)),
		JSVer:    templateEditorJsVer(),
	})
}

func (h *Handle) templateForEditor(ctx context.Context, key, locale string) *maildto.TemplateItem {
	if key == "" {
		return &maildto.TemplateItem{}
	}
	item, err := h.svc.GetTemplate(ctx, key, locale)
	if err != nil {
		return &maildto.TemplateItem{TemplateKey: key, Locale: locale}
	}
	return item
}

func templateTreeOf(item *maildto.TemplateItem) map[string]any {
	if item != nil && len(item.BodyJSON) > 0 {
		var tree map[string]any
		if err := json.Unmarshal(item.BodyJSON, &tree); err == nil && tree != nil {
			return tree
		}
	}
	return map[string]any{
		"schema": 1,
		"root":   map[string]any{"key": "root", "type": "body", "children": []any{}},
	}
}

func templateEditorJsVer() string {
	root := filepath.Join("internal", "templates", "static", "js", "template")
	var latest int64
	_ = filepath.Walk(root, func(_ string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil || fi.IsDir() || !strings.HasSuffix(fi.Name(), ".js") {
			return nil
		}
		if m := fi.ModTime().Unix(); m > latest {
			latest = m
		}
		return nil
	})
	if latest == 0 {
		return "0"
	}
	return strconv.FormatInt(latest, 10)
}
