package producthttp

import (
	"github.com/gin-gonic/gin"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// ProductPublicHandle 是访客面变体查询控制器。
type ProductPublicHandle struct {
	svc productcontract.PublicVariantReader
}

// NewProductPublicHandle 交出访客面变体查询句柄。
func NewProductPublicHandle(svc productcontract.PublicVariantReader) *ProductPublicHandle {
	return &ProductPublicHandle{svc: svc}
}

// Variants 读取访客面变体事实。
func (h *ProductPublicHandle) Variants(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.PublicVariantsReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	data, err := h.svc.PublicVariants(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.Success(c, data)
}

// ProductCatalogHandle 是访客面商品目录查询控制器。
type ProductCatalogHandle struct {
	svc productcontract.PublicCatalogReader
}

// NewProductCatalogHandle 交出访客面商品目录查询句柄。
func NewProductCatalogHandle(svc productcontract.PublicCatalogReader) *ProductCatalogHandle {
	return &ProductCatalogHandle{svc: svc}
}

// List 读取访客面商品目录事实。
func (h *ProductCatalogHandle) List(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.PublicCatalogReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	data, err := h.svc.PublicCatalog(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.Success(c, data)
}

// ProductOptionsHandle 是访客面商品选项查询控制器。
type ProductOptionsHandle struct {
	svc productcontract.PublicProductOptionsReader
}

func NewProductOptionsHandle(svc productcontract.PublicProductOptionsReader) *ProductOptionsHandle {
	return &ProductOptionsHandle{svc: svc}
}

// Get 读取访客面商品选项事实。
func (h *ProductOptionsHandle) Get(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.PublicProductOptionsReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	data, err := h.svc.PublicProductOptions(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.Success(c, data)
}
