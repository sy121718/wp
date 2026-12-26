package aihttp

import (
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *aiWorkbenchHandle) PublicSearch(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.WorkbenchPublicSearchReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PublicSources(c.Context(), req.Query)
}

func (h *aiWorkbenchHandle) ImportFile(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.WorkbenchFileImportReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ImportFile(c.Context(), req)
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
	c.SetHeader("Content-Disposition", "attachment; filename="+doc.Name)
	return web.Bytes(doc.MediaType, doc.Content), nil
}
