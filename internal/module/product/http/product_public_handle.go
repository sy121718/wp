package producthttp

import (
	"context"
	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"

	"github.com/google/uuid"
)

// 访客端点只接受 Host 路由提供的完整工程和站点。
func publicProductScope(c *web.Ctx) (string, string, error) {
	project, site, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok || uuid.Validate(project) != nil || uuid.Validate(site) != nil {
		return "", "", productenums.Err(productenums.ErrNotFound)
	}
	return project, site, nil
}

// ProductPublicHandle 是访客面商品数据接口控制器（变体、目录、选项）。
//
// 它只有读方法，且各自走访客面的限流与鉴权策略，因此与后台控制器分开构造。
type ProductPublicHandle struct {
	svc interface {
		PurchaseOptions(ctx context.Context, req *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error)
		PublicVariants(ctx context.Context, req *productdto.PublicVariantsReq) ([]productdto.PublicVariantResp, error)
		PublicCatalog(ctx context.Context, req *productdto.PublicCatalogReq) (*productdto.PublicCatalogResp, error)
		PublicProductOptions(ctx context.Context, req *productdto.PublicProductOptionsReq) (*productdto.PublicProductOptionsResp, error)
	}
}

// NewProductPublicHandle 交出访客面数据接口句柄。
func NewProductPublicHandle(svc *productservice.Service) *ProductPublicHandle {
	return &ProductPublicHandle{svc: svc}
}

// Variants 读取访客面变体事实。
func (h *ProductPublicHandle) Variants(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.PublicVariantsReq](c)
	if err != nil {
		return nil, err
	}
	req.ProjectID, req.SiteID, err = publicProductScope(c)
	if err != nil {
		return nil, err
	}
	return h.svc.PublicVariants(c.Context(), req)
}

// List 读取访客面商品目录事实。
func (h *ProductPublicHandle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.PublicCatalogReq](c)
	if err != nil {
		return nil, err
	}
	req.ProjectID, req.SiteID, err = publicProductScope(c)
	if err != nil {
		return nil, err
	}
	return h.svc.PublicCatalog(c.Context(), req)
}

// Get 读取访客面商品选项事实。
func (h *ProductPublicHandle) Get(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.PublicProductOptionsReq](c)
	if err != nil {
		return nil, err
	}
	req.ProjectID, req.SiteID, err = publicProductScope(c)
	if err != nil {
		return nil, err
	}
	return h.svc.PublicProductOptions(c.Context(), req)
}
