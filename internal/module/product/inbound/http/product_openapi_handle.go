package producthttp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type productOpenAPIHandle struct {
	svc productcontract.ProductService
}

func (h *productOpenAPIHandle) ListProducts(c *web.Ctx) {
	req, err := binding.ParseQuery[productdto.ListReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	items, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, items)
}

func (h *productOpenAPIHandle) GetProduct(c *web.Ctx) {
	q, err := binding.ParseQuery[productdto.OpenAPIProjectQueryReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &q.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.Get(c.Request().Context(), &productdto.GetReq{ID: strings.TrimSpace(c.Param("id")), ProjectID: q.ProjectID})
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, res)
}

func (h *productOpenAPIHandle) execCreateProduct(ctx context.Context, req *productdto.CreateReq, operator string, dryRun bool) (any, error) {
	req.OperatorID = operator
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would create product %q (slug=%q)", req.Name, req.Slug),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "name": req.Name, "slug": req.Slug},
		}, nil
	}
	return h.svc.Create(ctx, req)
}

func (h *productOpenAPIHandle) CreateProduct(c *web.Ctx) {
	req, err := binding.ParseJSON[productdto.CreateReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.execCreateProduct(c.Request().Context(), req, builtin.OperatorName(c), mw.IsDryRun(c))
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, res)
}

func (h *productOpenAPIHandle) execUpdateProduct(ctx context.Context, id string, req *productdto.OpenAPIProductPatchReq, scope, operator string, dryRun bool) (any, bool, error) {
	projectID := strings.TrimSpace(req.ProjectID)
	if scope != "" && projectID != "" && projectID != scope {
		return nil, false, nil
	}
	if projectID == "" {
		projectID = scope
	}
	current, err := h.svc.Get(ctx, &productdto.GetReq{ID: id, ProjectID: projectID})
	if err != nil {
		return nil, true, err
	}
	if scope != "" && current.ProjectID != scope {
		return nil, false, nil
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would update product %q (%s)", current.Name, current.ID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": current.ID, "name": req.Name, "status": req.Status, "defaultPrice": req.DefaultPrice},
		}, true, nil
	}
	res, err := h.svc.Update(ctx, &productdto.UpdateReq{
		ID: id, ProjectID: current.ProjectID, Name: req.Name, Subtitle: req.Subtitle,
		Description: req.Description, Slug: req.Slug, SKUCode: req.SKUCode, Status: req.Status,
		Unit: req.Unit, Weight: req.Weight, SEOTitle: req.SEOTitle, SEODescription: req.SEODescription,
		Images: req.Images, ImageAlts: req.ImageAlts, AttributeIDs: req.AttributeIDs,
		CategoryIDs: req.CategoryIDs, PrimaryCategoryID: req.PrimaryCategoryID,
		TagIDs: req.TagIDs, RelatedIDs: req.RelatedIDs, BrandID: req.BrandID,
		ExtraBlockID: req.ExtraBlockID, DefaultPrice: req.DefaultPrice, DefaultImage: req.DefaultImage,
		Metadata: req.Metadata, ClearDefaultPrice: req.ClearDefaultPrice, ClearWeight: req.ClearWeight,
		OperatorID: operator,
	})
	return res, true, err
}

func (h *productOpenAPIHandle) UpdateProduct(c *web.Ctx) {
	req, err := binding.ParseJSON[productdto.OpenAPIProductPatchReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	res, allowed, err := h.execUpdateProduct(c.Request().Context(), strings.TrimSpace(c.Param("id")), req, mw.OpenAPIProjectScope(c), builtin.OperatorName(c), mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, res)
}

func (h *productOpenAPIHandle) execDeleteProduct(ctx context.Context, projectID, id, operator string, dryRun bool) (any, error) {
	if dryRun {
		item, err := h.svc.Get(ctx, &productdto.GetReq{ID: id, ProjectID: projectID})
		if err != nil {
			return nil, err
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would delete product %q (%s)", item.Name, item.ID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": item.ID, "name": item.Name, "slug": item.Slug},
		}, nil
	}
	if err := h.svc.Delete(ctx, &productdto.DeleteReq{ID: id, ProjectID: projectID, OperatorID: operator}); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "deleted": true}, nil
}

func (h *productOpenAPIHandle) DeleteProduct(c *web.Ctx) {
	q, err := binding.ParseQuery[productdto.OpenAPIProjectQueryReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &q.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.execDeleteProduct(c.Request().Context(), q.ProjectID, strings.TrimSpace(c.Param("id")), builtin.OperatorName(c), mw.IsDryRun(c))
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, res)
}

func (h *productOpenAPIHandle) execBulkPricing(ctx context.Context, req *productdto.PricingApplyReq, operator string, dryRun bool) (any, error) {
	req.OperatorID = operator
	if req.Prices != nil {
		result, err := h.svc.PriceBySKU(ctx, req, dryRun)
		if err != nil {
			return nil, err
		}
		if dryRun {
			return response.DryRunResult{DryRun: true, Summary: fmt.Sprintf("SKU prices (CNY): %d", result.Changed), WouldAffectCount: result.Changed, DiffPreview: result}, nil
		}
		return result, nil
	}
	if dryRun {
		preview, err := h.svc.PreviewPricing(ctx, &productdto.PricingPreviewReq{PricingRuleReq: req.PricingRuleReq, Note: req.Note})
		if err != nil {
			return nil, err
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Pricing rule %s would affect %d of %d variants", preview.RuleType, preview.ChangedCount, preview.TargetCount),
			WouldAffectCount: preview.ChangedCount,
			DiffPreview:      preview,
		}, nil
	}
	return h.svc.ApplyPricing(ctx, req)
}

func (h *productOpenAPIHandle) BulkPricing(c *web.Ctx) {
	req, err := binding.ParseJSON[productdto.PricingApplyReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if req.Prices != nil && !mw.OpenAPIRouteAllowed(c, web.APIRoute{Pattern: "/api/v1/products/{id}", Method: http.MethodPatch}) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.execBulkPricing(c.Request().Context(), req, builtin.OperatorName(c), mw.IsDryRun(c))
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, res)
}

func (h *productOpenAPIHandle) ListProductCategories(c *web.Ctx) {
	req, err := binding.ParseQuery[productdto.ListCategoryReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	items, err := h.svc.ListCategories(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, items)
}

func (h *productOpenAPIHandle) ListProductBrands(c *web.Ctx) {
	req, err := binding.ParseQuery[productdto.ListBrandReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	items, err := h.svc.ListBrands(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, items)
}

func (h *productOpenAPIHandle) ListProductTags(c *web.Ctx) {
	req, err := binding.ParseQuery[productdto.ListTagReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	items, err := h.svc.ListTags(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	response.Success(c, items)
}

func (h *productOpenAPIHandle) ImportDrafts(c *web.Ctx) {
	req, err := binding.ParseJSON[productdto.ImportDraftsReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	req.OperatorID = builtin.OperatorName(c)
	preview := mw.IsDryRun(c)
	res, err := h.svc.ImportDrafts(c.Request().Context(), req, preview)
	if err != nil {
		response.OpenAPIErrorAuto(c, productScene, err)
		return
	}
	if preview {
		response.Success(c, response.DryRunResult{DryRun: true, Summary: "Import product drafts", WouldAffectCount: len(res.Rows), DiffPreview: res})
		return
	}
	response.Success(c, res)
}
