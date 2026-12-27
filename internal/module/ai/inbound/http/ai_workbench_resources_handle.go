package aihttp

import (
	"net/http"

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

func (h *aiWorkbenchHandle) Replica(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.WorkbenchReplicaReq](c)
	if err != nil {
		return nil, err
	}
	return h.tasks.Replica(c.Context(), userID(c), req, h.tools)
}

func (h *aiWorkbenchHandle) ClaimBrowser(c *web.Ctx) (any, error) {
	c.Request().Body = http.MaxBytesReader(c.Writer(), c.Request().Body, 4096)
	q, err := binding.JSON[aidto.BrowserClaimReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ClaimBrowser(c.Context(), userID(c), q)
}

func (h *aiWorkbenchHandle) SubmitBrowser(c *web.Ctx) (any, error) {
	limit, release, err := h.svc.BrowserReplySlot(userID(c))
	if err != nil {
		return nil, err
	}
	defer release()
	c.Request().Body = http.MaxBytesReader(c.Writer(), c.Request().Body, limit)
	req, err := binding.JSON[aidto.BrowserResultReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.SubmitBrowser(c.Context(), userID(c), req)
}
