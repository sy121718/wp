package mediahttp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type mediaOpenAPIHandle struct {
	svc mediacontract.MediaService
}

func parseMediaIDParam(c *web.Ctx) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		response.OpenAPIInvalidParams(c, "invalid media id", []response.FieldDetail{{Field: "id", Code: "invalid", Message: "valid positive integer id is required"}})
		return 0, false
	}
	return id, true
}

func (h *mediaOpenAPIHandle) ListMedia(c *web.Ctx) {
	req, err := binding.ParseQuery[mediadto.ListReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	resp, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, "media", err)
		return
	}
	response.Success(c, resp)
}

func (h *mediaOpenAPIHandle) GetMedia(c *web.Ctx) {
	id, ok := parseMediaIDParam(c)
	if !ok {
		return
	}
	att, err := h.svc.Detail(c.Request().Context(), &mediadto.DetailReq{ID: id})
	if err != nil {
		response.OpenAPIErrorAuto(c, "media", err)
		return
	}
	response.Success(c, att)
}

func (h *mediaOpenAPIHandle) UploadMedia(c *web.Ctx) {
	var form mediadto.UploadReq
	if err := c.FormMultipart(&form); err != nil || form.File == nil {
		response.OpenAPIInvalidParams(c, "file is required", []response.FieldDetail{{Field: "file", Code: "required", Message: "multipart file is required"}})
		return
	}
	att, err := h.svc.Upload(c.Request().Context(), form.File, form.CategoryIDValue())
	if err != nil {
		response.OpenAPIErrorAuto(c, "media", err)
		return
	}
	response.Success(c, att)
}

func (h *mediaOpenAPIHandle) UpdateMedia(c *web.Ctx) {
	id, ok := parseMediaIDParam(c)
	if !ok {
		return
	}
	req, err := binding.ParseJSON[mediadto.OpenAPIMediaUpdateReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if err := h.svc.UpdateAttachment(c.Request().Context(), &mediadto.AttachmentUpdateReq{
		ID: id, FileName: req.FileName, CategoryID: req.CategoryID,
		Alt: req.Alt, Title: req.Title, Description: req.Description,
	}); err != nil {
		response.OpenAPIErrorAuto(c, "media", err)
		return
	}
	att, err := h.svc.Detail(c.Request().Context(), &mediadto.DetailReq{ID: id})
	if err != nil {
		response.OpenAPIErrorAuto(c, "media", err)
		return
	}
	response.Success(c, att)
}

func (h *mediaOpenAPIHandle) execDeleteMedia(ctx context.Context, id uint64, dryRun bool) (any, error) {
	if dryRun {
		att, err := h.svc.Detail(ctx, &mediadto.DetailReq{ID: id})
		if err != nil {
			return nil, err
		}
		refs, _ := h.svc.References(ctx, id)
		var warnings []string
		if len(refs) > 0 {
			warnings = append(warnings, fmt.Sprintf("%d reference(s) still point to this attachment", len(refs)))
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would delete media #%d (%s)", att.ID, att.FileName),
			WouldAffectCount: 1,
			Warnings:         warnings,
			DiffPreview:      map[string]any{"id": att.ID, "fileName": att.FileName, "referenceCount": len(refs)},
		}, nil
	}
	if err := h.svc.Delete(ctx, &mediadto.DeleteReq{ID: id}); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "deleted": true}, nil
}

func (h *mediaOpenAPIHandle) DeleteMedia(c *web.Ctx) {
	id, ok := parseMediaIDParam(c)
	if !ok {
		return
	}
	res, err := h.execDeleteMedia(c.Request().Context(), id, mw.IsDryRun(c))
	if err != nil {
		response.OpenAPIErrorAuto(c, "media", err)
		return
	}
	response.Success(c, res)
}

func (h *mediaOpenAPIHandle) MediaReferences(c *web.Ctx) {
	id, ok := parseMediaIDParam(c)
	if !ok {
		return
	}
	refs, err := h.svc.References(c.Request().Context(), id)
	if err != nil {
		response.OpenAPIErrorAuto(c, "media", err)
		return
	}
	response.Success(c, refs)
}
