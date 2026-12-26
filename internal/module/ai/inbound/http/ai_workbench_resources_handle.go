package aihttp

import (
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *aiWorkbenchHandle) PublicSearch(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "private, no-store")
	req, err := binding.Form[aidto.WorkbenchPublicSearchReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PublicSources(c.Request().Context(), req.Query)
}

func (h *aiWorkbenchHandle) ImportFile(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "private, no-store")
	req, err := binding.Form[aidto.WorkbenchFileImportReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ImportFile(c.Request().Context(), req)
}

func (h *aiWorkbenchHandle) ExportFile(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[aidto.WorkbenchFileExportReq](c)
	if err != nil {
		return nil, err
	}
	doc, err := h.svc.ExportFile(req)
	if err != nil {
		return nil, err
	}
	c.SetHeader("Cache-Control", "private, no-store")
	c.SetHeader("Content-Disposition", "attachment; filename="+doc.Name)
	return web.Bytes(doc.MediaType, doc.Content), nil
}
