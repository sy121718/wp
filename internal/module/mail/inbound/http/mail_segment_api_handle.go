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

	ctx := c.Request().Context()
	res, serr := h.svc.ListSegmentsPage(ctx, "", parseInt(query.Page, 1), 200)
	if serr != nil {
		return nil, serr
	}

	return res, nil
}

// SegmentSaveAPI 是分群创建/编辑数据接口（JSON 输入）。
func (h *Handle) SegmentSaveAPI(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SaveSegmentReq](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	res, serr := h.svc.SaveSegment(ctx, req)
	if serr != nil {
		return nil, serr
	}

	return res, nil
}

// SegmentPreviewAPI 是分群人数预览接口。
func (h *Handle) SegmentPreviewAPI(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SegmentPreviewReq](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	res, serr := h.svc.PreviewSegment(ctx, req)
	if serr != nil {
		return nil, serr
	}

	return res, nil
}

// SegmentDeleteAPI 是分群删除数据接口。
func (h *Handle) SegmentDeleteAPI(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	derr := h.svc.DeleteSegment(ctx, mailIDOfText(req.ID))
	if derr != nil {
		return nil, derr
	}

	return map[string]any{"deleted": true}, nil
}

// ListListAPI 是订阅列表数据接口。
func (h *Handle) ListListAPI(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	list, err := h.svc.ListLists(ctx, false)
	if err != nil {
		return nil, err
	}

	return list, nil
}

// ListSaveAPI 是订阅列表保存接口。
func (h *Handle) ListSaveAPI(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SaveListReq](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	res, serr := h.svc.SaveList(ctx, req)
	if serr != nil {
		return nil, serr
	}

	return res, nil
}

// ListDeleteAPI 是订阅列表删除接口。
func (h *Handle) ListDeleteAPI(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	derr := h.svc.DeleteList(ctx, mailIDOfText(req.ID))
	if derr != nil {
		return nil, derr
	}

	return map[string]any{"deleted": true}, nil
}

// ContactExport 导出联系人个人数据（GDPR，JSON 下载）。
func (h *Handle) ContactExport(c *web.Ctx) (web.Result, error) {
	q, perr := binding.Query[maildto.ContactIDQuery](c)
	if perr != nil || q.ID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	payload, serr := h.svc.ExportContactData(c.Request().Context(), q.ID,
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
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	derr := h.svc.EraseContactData(ctx, mailIDOfText(req.ID),
		builtin.CurrentUserIDText(c), builtin.OperatorName(c))
	if derr != nil {
		return nil, derr
	}

	return map[string]any{"erased": true}, nil
}

// TemplatePresetsAPI 返回内置模板预设（body_json 可直接用于新建模板）。
func (h *Handle) TemplatePresetsAPI(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	items, err := h.svc.ListTemplatePresets(ctx)
	if err != nil {
		return nil, err
	}

	return items, nil
}

// TemplateVersionsAPI 列出模板最近 20 个历史版本。
func (h *Handle) TemplateVersionsAPI(c *web.Ctx) (any, error) {
	q, perr := binding.Query[maildto.TemplateVersionQuery](c)
	if perr != nil {
		return nil, perr
	}

	ctx := c.Request().Context()
	items, serr := h.svc.ListTemplateVersions(ctx, q.TemplateID)
	if serr != nil {
		return nil, serr
	}

	return items, nil
}

// TemplateRollbackAPI 把模板回滚到指定历史版本。
func (h *Handle) TemplateRollbackAPI(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.TemplateRollbackForm](c)
	if err != nil {
		return nil, err
	}
	ver, _ := strconv.ParseInt(strings.TrimSpace(req.Version), 10, 64)
	if ver <= 0 {
		return nil, mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	serr := h.svc.RollbackTemplate(ctx, req.TemplateKey, req.Locale, ver)
	if serr != nil {
		return nil, serr
	}

	return map[string]any{"rolledBack": true}, nil
}

// VariableCatalogAPI 返回编辑器「插入变量」目录。
func (h *Handle) VariableCatalogAPI(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	catalog, err := h.svc.VariableCatalog(ctx)
	if err != nil {
		return nil, err
	}

	return catalog, nil
}
