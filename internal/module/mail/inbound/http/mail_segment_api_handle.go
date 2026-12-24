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
func (h *Handle) SegmentList(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	res, serr := h.svc.ListSegmentsPage(c.Request().Context(), "", parseInt(query.Page, 1), 200)
	if serr != nil {
		return nil, serr
	}
	return web.OK(res), nil
}

// SegmentSaveAPI 是分群创建/编辑数据接口（JSON 输入）。
func (h *Handle) SegmentSaveAPI(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.SaveSegmentReq](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	res, serr := h.svc.SaveSegment(c.Request().Context(), req)
	if serr != nil {
		return nil, serr
	}
	return web.OK(res), nil
}

// SegmentPreviewAPI 是分群人数预览接口。
func (h *Handle) SegmentPreviewAPI(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.SegmentPreviewReq](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	res, serr := h.svc.PreviewSegment(c.Request().Context(), req)
	if serr != nil {
		return nil, serr
	}
	return web.OK(res), nil
}

// SegmentDeleteAPI 是分群删除数据接口。
func (h *Handle) SegmentDeleteAPI(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if derr := h.svc.DeleteSegment(c.Request().Context(), mailIDOfText(req.ID)); derr != nil {
		return nil, derr
	}
	return web.OK(map[string]any{"deleted": true}), nil
}

// ListListAPI 是订阅列表数据接口。
func (h *Handle) ListListAPI(c *web.Ctx) (web.Result, error) {
	list, err := h.svc.ListLists(c.Request().Context(), false)
	if err != nil {
		return nil, err
	}
	return web.OK(list), nil
}

// ListSaveAPI 是订阅列表保存接口。
func (h *Handle) ListSaveAPI(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.SaveListReq](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	res, serr := h.svc.SaveList(c.Request().Context(), req)
	if serr != nil {
		return nil, serr
	}
	return web.OK(res), nil
}

// ListDeleteAPI 是订阅列表删除接口。
func (h *Handle) ListDeleteAPI(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if derr := h.svc.DeleteList(c.Request().Context(), mailIDOfText(req.ID)); derr != nil {
		return nil, derr
	}
	return web.OK(map[string]any{"deleted": true}), nil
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
func (h *Handle) ContactErase(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if derr := h.svc.EraseContactData(c.Request().Context(), mailIDOfText(req.ID),
		builtin.CurrentUserIDText(c), builtin.OperatorName(c)); derr != nil {
		return nil, derr
	}
	return web.OK(map[string]any{"erased": true}), nil
}

// TemplatePresetsAPI 返回内置模板预设（body_json 可直接用于新建模板）。
func (h *Handle) TemplatePresetsAPI(c *web.Ctx) (web.Result, error) {
	items, err := h.svc.ListTemplatePresets(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return web.OK(items), nil
}

// TemplateVersionsAPI 列出模板最近 20 个历史版本。
func (h *Handle) TemplateVersionsAPI(c *web.Ctx) (web.Result, error) {
	q, perr := binding.Query[maildto.TemplateVersionQuery](c)
	if perr != nil {
		return nil, perr
	}
	items, serr := h.svc.ListTemplateVersions(c.Request().Context(), q.TemplateID)
	if serr != nil {
		return nil, serr
	}
	return web.OK(items), nil
}

// TemplateRollbackAPI 把模板回滚到指定历史版本。
func (h *Handle) TemplateRollbackAPI(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.TemplateRollbackForm](c)
	if err != nil {
		return nil, err
	}
	ver, _ := strconv.ParseInt(strings.TrimSpace(req.Version), 10, 64)
	if ver <= 0 {
		return nil, mailInvalidParamErr()
	}
	if serr := h.svc.RollbackTemplate(c.Request().Context(), req.TemplateKey, req.Locale, ver); serr != nil {
		return nil, serr
	}
	return web.OK(map[string]any{"rolledBack": true}), nil
}

// VariableCatalogAPI 返回编辑器「插入变量」目录。
func (h *Handle) VariableCatalogAPI(c *web.Ctx) (web.Result, error) {
	catalog, err := h.svc.VariableCatalog(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return web.OK(catalog), nil
}
