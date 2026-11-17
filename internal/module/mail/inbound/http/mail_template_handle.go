package mailhttp

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

const (
	// TemplatesPageTemplate 是邮件模板列表页模板。
	TemplatesPageTemplate = "admin/mail/mail_templates.html"
	// TemplateEditorPageTemplate 是模板编辑器页模板。
	TemplateEditorPageTemplate = "admin/mail/mail_template_editor.html"
)

// TemplatesPageResp 是邮件模板列表页的渲染数据。
type TemplatesPageResp struct {
	Title         string
	Templates     []any
	TemplateTotal int64
	Err           facing.Msg

	Pagination pagination.Page
}

// TemplateEditorPageResp 是模板编辑器页的渲染数据。
type TemplateEditorPageResp struct {
	Title    string `view:"title"`
	T        any
	MetaJSON string
	JSVer    string `view:"jsVer"`
}

// MailTemplatesPage 渲染邮件模板列表页。
func (h *mailPageHandle) MailTemplatesPage(c *gin.Context) {
	ctx := c.Request.Context()
	tq, err := binding.ParseQuery[maildto.MailTemplateQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	rows, total, page, err := h.mail.ListTemplatesPage(ctx, "", mailPageNumber(tq.Page), mailListPageSize)
	if err != nil {
		pageview.RenderPage(c, TemplatesPageTemplate, mailTemplatesErrData(c, err))
		return
	}
	view := &TemplatesPageResp{
		Templates:     toAnyRows(rows),
		TemplateTotal: total,
	}

	view.Pagination = mailListPaginationFacts(total, page, "page", "/admin/mail/templates")
	pageview.RenderPage(c, TemplatesPageTemplate, view)
}

func mailTemplatesErrData(c *gin.Context, err error) *TemplatesPageResp {
	return &TemplatesPageResp{
		Err:       mailErrMsg(c, err),
		Templates: []any{},
	}
}

// MailTemplateSave 保存邮件模板（HTML 片段出口）。
func (h *mailPageHandle) MailTemplateSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	}
	if _, err := h.mail.UpsertTemplate(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailTemplateDelete 删除邮件模板（HTML 片段出口）。
func (h *mailPageHandle) MailTemplateDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailTemplateDeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if err := h.mail.DeleteTemplate(c.Request.Context(), form.TemplateKey, form.Locale); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailTemplatesBulkDelete 批量删除邮件模板（HTML 片段出口）。
func (h *mailPageHandle) MailTemplatesBulkDelete(c *gin.Context) {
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
	if _, err := h.mail.DeleteTemplates(c.Request.Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}

// MailTemplateEditor 渲染模板编辑器。
func (h *mailPageHandle) MailTemplateEditor(c *gin.Context) {
	tq, err := binding.ParseQuery[maildto.MailTemplateQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	item := h.templateForEditor(c.Request.Context(),
		strings.TrimSpace(tq.TemplateKey), strings.TrimSpace(tq.Locale))
	metaJSON, _ := json.Marshal(map[string]any{
		"tree":         templateTreeOf(item),
		"compiledHtml": item.BodyCompiledHTML,
		"compiledText": item.BodyCompiledText,
	})
	pageview.RenderPage(c, TemplateEditorPageTemplate, &TemplateEditorPageResp{
		T:        item,
		MetaJSON: utils.JsonSafe(string(metaJSON)),
		JSVer:    templateEditorJsVer(),
	})
}

func (h *mailPageHandle) templateForEditor(ctx context.Context, key, locale string) *maildto.TemplateItem {
	if key == "" {
		return &maildto.TemplateItem{}
	}
	item, err := h.mail.GetTemplate(ctx, key, locale)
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
