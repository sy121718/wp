package producthttp

import (
	"github.com/google/uuid"
	"go_wp/internal/middleware/builtin"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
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
func (h *ProductPublicHandle) Variants(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.PublicVariantsReq](c)
	if err != nil {
		return nil, err
	}
	req.ProjectID, req.SiteID, err = publicProductScope(c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	data, err := h.variants.PublicVariants(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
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
	ctx := c.Request().Context()
	data, err := h.catalog.PublicCatalog(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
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
	ctx := c.Request().Context()
	data, err := h.options.PublicProductOptions(ctx, req)
	if err != nil {
		return nil, err
	}
	return data, nil
}
