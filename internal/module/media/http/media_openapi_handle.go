package mediahttp

import (
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type mediaOpenAPIStore interface {
	Delete(ctx context.Context, req *mediadto.DeleteReq) error
	Detail(ctx context.Context, req *mediadto.DetailReq) (*mediadto.AttachmentResp, error)
	List(ctx context.Context, req *mediadto.ListReq) (*mediadto.ListResp, error)
	References(ctx context.Context, id uint64) (res []mediadto.AttachmentRefResp, err error)
	UpdateAttachment(ctx context.Context, req *mediadto.AttachmentUpdateReq) error
	Upload(ctx context.Context, file *multipart.FileHeader, categoryID *uint64) (*mediadto.AttachmentResp, error)
}

type mediaOpenAPIHandle struct {
	svc mediaOpenAPIStore
}

func parseMediaIDParam(c *web.Ctx) (uint64, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		return 0, &response.ParamIssue{Hint: "invalid media id", Details: []response.FieldDetail{{Field: "id", Code: "invalid", Message: "valid positive integer id is required"}}}
	}
	return id, nil
}

func (h *mediaOpenAPIHandle) ListMedia(c *web.Ctx) (any, error) {
	req, err := binding.Query[mediadto.ListReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.List(c.Context(), req)
}

func (h *mediaOpenAPIHandle) GetMedia(c *web.Ctx) (any, error) {
	id, err := parseMediaIDParam(c)
	if err != nil {
		return nil, err
	}
	return h.svc.Detail(c.Context(), &mediadto.DetailReq{ID: id})
}

func (h *mediaOpenAPIHandle) UploadMedia(c *web.Ctx) (any, error) {
	var form mediadto.UploadReq
	err := c.FormMultipart(&form)
	if err != nil && web.ErrorStatus(err) == http.StatusRequestEntityTooLarge {
		return nil, err
	}
	if err != nil || form.File == nil {
		return nil, &response.ParamIssue{Hint: "file is required", Details: []response.FieldDetail{{Field: "file", Code: "required", Message: "multipart file is required"}}}
	}
	if mw.IsDryRun(c) {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Validated upload %s (%d bytes), no file written", form.File.Filename, form.File.Size),
			WouldAffectCount: 1,
			DiffPreview: map[string]any{
				"fileName":    form.File.Filename,
				"sizeBytes":   form.File.Size,
				"categoryId":  form.CategoryIDValue(),
				"contentType": form.File.Header.Get("Content-Type"),
			},
		}, nil
	}
	return h.svc.Upload(c.Context(), form.File, form.CategoryIDValue())
}

func (h *mediaOpenAPIHandle) UpdateMedia(c *web.Ctx) (any, error) {
	id, err := parseMediaIDParam(c)
	if err != nil {
		return nil, err
	}
	req, err := binding.JSON[mediadto.OpenAPIMediaUpdateReq](c)
	if err != nil {
		return nil, err
	}
	if mw.IsDryRun(c) {
		cur, derr := h.svc.Detail(c.Context(), &mediadto.DetailReq{ID: id})
		if derr != nil {
			return nil, derr
		}
		return response.DryRunResult{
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
		}, nil
	}
	if err := h.svc.UpdateAttachment(c.Context(), &mediadto.AttachmentUpdateReq{
		ID: id, FileName: req.FileName, CategoryID: req.CategoryID,
		Alt: req.Alt, Title: req.Title, Description: req.Description,
	}); err != nil {
		return nil, err
	}
	return h.svc.Detail(c.Context(), &mediadto.DetailReq{ID: id})
}

func (h *mediaOpenAPIHandle) execDeleteMedia(ctx context.Context, id uint64, dryRun bool) (any, error) {
	if dryRun {
		att, err := h.svc.Detail(ctx, &mediadto.DetailReq{ID: id})
		if err != nil {
			return nil, err
		}
		refs, err := h.svc.References(ctx, id)
		if err != nil {
			return nil, err
		}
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

func (h *mediaOpenAPIHandle) DeleteMedia(c *web.Ctx) (any, error) {
	id, err := parseMediaIDParam(c)
	if err != nil {
		return nil, err
	}
	return h.execDeleteMedia(c.Context(), id, mw.IsDryRun(c))
}

func (h *mediaOpenAPIHandle) MediaReferences(c *web.Ctx) (any, error) {
	id, err := parseMediaIDParam(c)
	if err != nil {
		return nil, err
	}
	return h.svc.References(c.Context(), id)
}
