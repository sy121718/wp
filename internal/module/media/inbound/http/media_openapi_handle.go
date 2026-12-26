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
	if mw.IsDryRun(c) {
		response.Success(c, response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Validated upload %s (%d bytes), no file written", form.File.Filename, form.File.Size),
			WouldAffectCount: 1,
			DiffPreview: map[string]any{
				"fileName":    form.File.Filename,
				"sizeBytes":   form.File.Size,
				"categoryId":  form.CategoryIDValue(),
				"contentType": form.File.Header.Get("Content-Type"),
			},
		})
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
	if mw.IsDryRun(c) {
		cur, derr := h.svc.Detail(c.Request().Context(), &mediadto.DetailReq{ID: id})
		if derr != nil {
			response.OpenAPIErrorAuto(c, "media", derr)
			return
		}
		response.Success(c, response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would update metadata for media #%d (%s)", cur.ID, cur.FileName),
			WouldAffectCount: 1,
			DiffPreview: map[string]any{
				"id": cur.ID,
				"before": map[string]any{
					"fileName": cur.FileName, "categoryId": cur.CategoryID, "extraInfo": cur.ExtraInfo,
				},
				"after": map[string]any{
					"fileName": req.FileName, "categoryId": req.CategoryID, "alt": req.Alt, "title": req.Title, "description": req.Description,
				},
			},
		})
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
			DiffPreview:      map[string]any{"id": strconv.FormatUint(att.ID, 10), "fileName": att.FileName, "referenceCount": len(refs)},
		}, nil
	}
	if err := h.svc.Delete(ctx, &mediadto.DeleteReq{IDs: []string{strconv.FormatUint(id, 10)}}); err != nil {
		return nil, err
	}
	return map[string]any{"id": strconv.FormatUint(id, 10), "deleted": true}, nil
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
