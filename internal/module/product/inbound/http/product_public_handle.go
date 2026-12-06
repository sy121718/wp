package producthttp

import (
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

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
	data, err := h.options.PublicProductOptions(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(data), nil
}
