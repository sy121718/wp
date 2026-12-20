package producthttp

import (
	"strings"

	"github.com/google/uuid"
	"go_wp/internal/middleware/builtin"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func applyPublicProjectScope(c *web.Ctx, projectID *string) {
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		*projectID = trustedProjectID
	}
}

func applyCatalogScope(c *web.Ctx, req *productdto.PublicCatalogReq) error {
	if trustedProjectID, trustedSiteID, _, _, ok := builtin.SiteScopeFromCtx(c); ok {
		if trustedProjectID != "" {
			req.ProjectID = trustedProjectID
		}
		req.SiteID = trustedSiteID
	}
	req.SiteID = strings.TrimSpace(req.SiteID)
	if req.SiteID == "" || uuid.Validate(req.SiteID) != nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	return nil
}

// ProductPublicHandle 是访客面商品数据接口控制器（变体、目录、选项）。
//
// 它只有读方法，且各自走访客面的限流与鉴权策略，因此与后台控制器分开构造。
type ProductPublicHandle struct {
	variants productcontract.PublicVariantReader
	catalog  productcontract.PublicCatalogReader
	options  productcontract.PublicProductOptionsReader
}

// NewProductPublicHandle 交出访客面数据接口句柄。
func NewProductPublicHandle(variants productcontract.PublicVariantReader,
	catalog productcontract.PublicCatalogReader,
	options productcontract.PublicProductOptionsReader) *ProductPublicHandle {
	return &ProductPublicHandle{variants: variants, catalog: catalog, options: options}
}

// Variants 读取访客面变体事实。
func (h *ProductPublicHandle) Variants(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.PublicVariantsReq](c)
	if err != nil {
		return nil, err
	}
	applyPublicProjectScope(c, &req.ProjectID)
	data, err := h.variants.PublicVariants(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}

// List 读取访客面商品目录事实。
func (h *ProductPublicHandle) List(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.PublicCatalogReq](c)
	if err != nil {
		return nil, err
	}
	if err := applyCatalogScope(c, req); err != nil {
		return nil, err
	}
	data, err := h.catalog.PublicCatalog(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}

// Get 读取访客面商品选项事实。
func (h *ProductPublicHandle) Get(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.PublicProductOptionsReq](c)
	if err != nil {
		return nil, err
	}
	applyPublicProjectScope(c, &req.ProjectID)
	data, err := h.options.PublicProductOptions(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}
