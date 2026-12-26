package mailhttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/web"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
)

// SegmentList 是分群数据接口（/api/mail/segment/list）。
func (h *Handle) SegmentList(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ListSegmentsPage(c.Context(), "", parseInt(query.Page, 1), 200)
}

// SegmentSaveAPI 是分群创建/编辑数据接口（JSON 输入）。
func (h *Handle) SegmentSaveAPI(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SaveSegmentReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.SaveSegment(c.Context(), req)
}

// SegmentPreviewAPI 是分群人数预览接口。
func (h *Handle) SegmentPreviewAPI(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SegmentPreviewReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.PreviewSegment(c.Context(), req)
}

// SegmentDeleteAPI 是分群删除数据接口。
func (h *Handle) SegmentDeleteAPI(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, err
	}

	derr := h.svc.DeleteSegment(c.Context(), mailIDOfText(req.ID))
	if derr != nil {
		return nil, derr
	}

	return map[string]any{"deleted": true}, nil
}

// ListListAPI 是订阅列表数据接口。
func (h *Handle) ListListAPI(c *web.Ctx) (any, error) {
	return h.svc.ListLists(c.Context(), false)
}

// ListSaveAPI 是订阅列表保存接口。
func (h *Handle) ListSaveAPI(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SaveListReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.SaveList(c.Context(), req)
}

// ListDeleteAPI 是订阅列表删除接口。
func (h *Handle) ListDeleteAPI(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, err
	}

	derr := h.svc.DeleteList(c.Context(), mailIDOfText(req.ID))
	if derr != nil {
		return nil, derr
	}

	return map[string]any{"deleted": true}, nil
}

// ContactExport 导出联系人个人数据（GDPR，JSON 下载）。
func (h *Handle) ContactExport(c *web.Ctx) (web.Result, error) {
	q, perr := binding.Query[maildto.ContactIDQuery](c)
	if perr != nil {
		return nil, perr
	}
	if q.ID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	payload, serr := h.svc.ExportContactData(c.Context(), q.ID,
		builtin.CurrentUserIDText(c), builtin.OperatorName(c))
	if serr != nil {
		return nil, serr
	}
	c.SetHeader("Content-Disposition", `attachment; filename="contact-`+strconv.FormatUint(q.ID, 10)+`.json"`)
	c.Bytes(http.StatusOK, "application/json; charset=utf-8", payload)
	return nil, nil
}

// ContactErase 彻底删除联系人（GDPR，保留哈希邮箱的抑制记录）。
func (h *Handle) ContactErase(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, err
	}

	derr := h.svc.EraseContactData(c.Context(), mailIDOfText(req.ID),
		builtin.CurrentUserIDText(c), builtin.OperatorName(c))
	if derr != nil {
		return nil, derr
	}

	return map[string]any{"erased": true}, nil
}

// TemplatePresetsAPI 返回内置模板预设（body_json 可直接用于新建模板）。
func (h *Handle) TemplatePresetsAPI(c *web.Ctx) (any, error) {
	return h.svc.ListTemplatePresets(c.Context())
}

// TemplateVersionsAPI 列出模板最近 20 个历史版本。
func (h *Handle) TemplateVersionsAPI(c *web.Ctx) (any, error) {
	q, perr := binding.Query[maildto.TemplateVersionQuery](c)
	if perr != nil {
		return nil, perr
	}

	return h.svc.ListTemplateVersions(c.Context(), q.TemplateID)
}

// TemplateRollbackAPI 把模板回滚到指定历史版本。
func (h *Handle) TemplateRollbackAPI(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.TemplateRollbackForm](c)
	if err != nil {
		return nil, err
	}
	ver, _ := strconv.ParseInt(strings.TrimSpace(req.Version), 10, 64)
	if ver <= 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	serr := h.svc.RollbackTemplate(c.Context(), req.TemplateKey, req.Locale, ver)
	if serr != nil {
		return nil, serr
	}

	return map[string]any{"rolledBack": true}, nil
}

// VariableCatalogAPI 返回编辑器「插入变量」目录。
func (h *Handle) VariableCatalogAPI(c *web.Ctx) (any, error) {
	return h.svc.VariableCatalog(c.Context())
}
