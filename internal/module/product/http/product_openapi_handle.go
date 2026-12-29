package producthttp

import (
	"context"
	"fmt"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/openapi"
	"strings"

	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type productOpenAPIHandle struct {
	svc         *productservice.Service
	pricing     pricingActions
	draftCopy   func(ctx context.Context, req *productdto.DraftCopyReq, operator string, dryRun bool) (*openapi.Mutation, error)
	updateRoute web.APIRoute
}

func (h *productOpenAPIHandle) ListProducts(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.List(c.Context(), req)
}

func (h *productOpenAPIHandle) GetProduct(c *web.Ctx) (any, error) {
	q, err := binding.Query[productdto.OpenAPIProjectQueryReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.Get(c.Context(), &productdto.GetReq{ID: strings.TrimSpace(c.Param("id")), ProjectID: q.ProjectID})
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

func (h *productOpenAPIHandle) CreateProduct(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execCreateProduct(c.Context(), req, builtin.OperatorName(c), mw.IsDryRun(c))
}

func (h *productOpenAPIHandle) execUpdateProduct(ctx context.Context, id string, req *productdto.OpenAPIProductPatchReq, scope, operator string, dryRun bool) (any, error) {
	projectID, err := mw.OpenAPIResolveProject(scope, req.ProjectID)
	if err != nil {
		return nil, err
	}
	current, err := h.svc.Get(ctx, &productdto.GetReq{ID: id, ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	if err := mw.RequireOpenAPIProject(scope, current.ProjectID); err != nil {
		return nil, err
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would update product %q (%s)", current.Name, current.ID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": current.ID, "name": req.Name, "status": req.Status, "defaultPrice": req.DefaultPrice},
		}, nil
	}
	return h.svc.Update(ctx, &productdto.UpdateReq{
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
}

func (h *productOpenAPIHandle) UpdateProduct(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.OpenAPIProductPatchReq](c)
	if err != nil {
		return nil, err
	}
	return h.execUpdateProduct(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.OpenAPIProjectScope(c), builtin.OperatorName(c), mw.IsDryRun(c))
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

func (h *productOpenAPIHandle) DeleteProduct(c *web.Ctx) (any, error) {
	q, err := binding.Query[productdto.OpenAPIProjectQueryReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.execDeleteProduct(c.Context(), q.ProjectID, strings.TrimSpace(c.Param("id")), builtin.OperatorName(c), mw.IsDryRun(c))
}

func (h *productOpenAPIHandle) execBulkPricing(ctx context.Context, req *productdto.PricingApplyReq, operator string, dryRun bool) (any, error) {
	req.OperatorID = operator
	if req.Prices != nil {
		result, err := h.pricing.PriceBySKU(ctx, req, dryRun)
		if err != nil {
			return nil, err
		}
		if dryRun {
			return response.DryRunResult{DryRun: true, Summary: fmt.Sprintf("SKU prices (CNY): %d", result.Changed), WouldAffectCount: result.Changed, DiffPreview: result}, nil
		}
		return result, nil
	}
	if dryRun {
		preview, err := h.pricing.PreviewPricing(ctx, &productdto.PricingPreviewReq{PricingRuleReq: req.PricingRuleReq, Note: req.Note})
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
	return h.pricing.ApplyPricing(ctx, req)
}

func (h *productOpenAPIHandle) BulkPricing(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.PricingApplyReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	if req.Prices != nil && !mw.OpenAPIRouteAllowed(c, h.updateRoute) {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	return h.execBulkPricing(c.Context(), req, builtin.OperatorName(c), mw.IsDryRun(c))
}

func (h *productOpenAPIHandle) ListProductCategories(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ListCategoryReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ListCategories(c.Context(), req)
}

func (h *productOpenAPIHandle) ListProductBrands(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ListBrandReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ListBrands(c.Context(), req)
}

func (h *productOpenAPIHandle) ListProductTags(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ListTagReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ListTags(c.Context(), req)
}

func (h *productOpenAPIHandle) ImportDrafts(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.ImportDraftsReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	preview := mw.IsDryRun(c)
	res, err := h.svc.ImportDrafts(c.Context(), req, preview)
	if err != nil {
		return nil, err
	}
	if preview {
		return response.DryRunResult{DryRun: true, Summary: "Import product drafts", WouldAffectCount: len(res.Rows), DiffPreview: res}, nil
	}
	return res, nil
}

func (h *productOpenAPIHandle) DraftCopy(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.DraftCopyReq](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, req.ProjectID); err != nil {
		return nil, err
	}
	return h.draftCopy(c.Context(), req, builtin.OperatorName(c), mw.IsDryRun(c))
}
