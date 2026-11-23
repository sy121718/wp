package producthttp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const (
	ProductDetailTemplatePageTemplate = "admin/product/product_detail_template.html"

	// ProductDetailTemplateNewPageTemplate 是命名模板的独立新建页：商品发布设置页不再内嵌新建抽屉。
	ProductDetailTemplateNewPageTemplate = "admin/product/product_detail_template_new.html"
)

var (
	_ productservice.ProductReadPort            = (productcontract.ProductService)(nil)
	_ productservice.DetailTemplateInstancePort = (ProductDetailTemplatePort)(nil)
)

func (h *ProductHandle) ReapplyDetailTemplatePreset(c *gin.Context) {
	req, err := binding.ParseForm[productdto.DetailTemplateModeReapplyReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	detailTemplateFinish(c, productservice.ReapplyDetailTemplatePreset(c.Request.Context(), h.modePort, req))
}

func (h *ProductHandle) RollbackDetailTemplateDocument(c *gin.Context) {
	req, err := binding.ParseForm[productdto.DetailTemplateModeRollbackReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	detailTemplateFinish(c, productservice.RollbackDetailTemplateDocument(c.Request.Context(), h.modePort, req))
}

func detailTemplateFinish(c *gin.Context, err error) {
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *ProductHandle) CreateDetailTemplate(c *gin.Context) {
	req, err := binding.ParseForm[productdto.DetailTemplateCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	detailTemplateFinish(c, productservice.CreateDetailTemplate(c.Request.Context(), h.templateDeps, req.ProjectID, req.Name, req.CopyFrom))
}

func (h *ProductHandle) PublishDetailTemplate(c *gin.Context) {
	req, err := binding.ParseForm[productdto.DetailTemplatePublishReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	detailTemplateFinish(c, productservice.PublishDetailTemplate(c.Request.Context(), h.templateDeps, req.ProjectID, req.ProductID, req.TemplateID, req.URLPath))
}

func (h *ProductHandle) ApplyDetailTemplate(c *gin.Context) {
	req, err := binding.ParseForm[productdto.DetailTemplateApplyReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	detailTemplateFinish(c, productservice.ApplyDetailTemplate(c.Request.Context(), h.templateDeps.Instances, req.ProjectID, req.ProductID, req.TemplateID))
}

func (h *ProductHandle) UpdateDetailTemplateURL(c *gin.Context) {
	req, err := binding.ParseForm[productdto.DetailTemplateUpdateURLReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, err)
		return
	}
	detailTemplateFinish(c, productservice.UpdateDetailTemplateURL(c.Request.Context(), h.templateDeps.Instances, req.ProjectID, req.ProductID, req.NewPath, req.WithRedirect))
}

const productDetailTemplatePath = "/admin/products/template"

type ProductDetailTemplatePort interface {
	GetByEntity(ctx context.Context, req *presentationcontract.GetByEntityReq) (res *presentationcontract.InstanceResp, err error)
	PreviewInstance(ctx context.Context, req *presentationcontract.PreviewInstanceReq) (res *presentationcontract.PreviewInstanceResp, err error)
	CreateInstance(ctx context.Context, req *presentationcontract.CreateInstanceReq) (res *presentationcontract.InstanceResp, err error)
	Rebuild(ctx context.Context, req *presentationcontract.RebuildReq) (res *presentationcontract.InstanceResp, err error)

	UpdateURL(ctx context.Context, req *presentationcontract.UpdateURLReq) (res *presentationcontract.InstanceResp, err error)
}

type ProductDetailTemplateModePort = presentationcontract.DetailTemplateModePort

func (h *ProductPageHandle) ProductDetailTemplatePage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductDetailTemplatePageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	product, err := h.products.Get(c.Request.Context(), &productdto.GetReq{ID: req.ProductID, ProjectID: scope.ProjectID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	candidates, err := h.reader.QueryDetailTemplates(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	defaultID, err := h.reader.QueryDefaultDetailTemplate(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	bound, err := h.reader.QueryBoundDetailTemplate(c.Request.Context(), scope.ProjectID, product.ID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	path := h.reader.ProductDetailPath(c.Request.Context(), scope.ProjectID, product)
	pageview.RenderPage(c, ProductDetailTemplatePageTemplate, pageview.Objects(
		pageview.Object("Scope", scope), pageview.Object("Product", product),
		pageview.Object("Templates", candidates), pageview.Object("DefaultTemplateID", defaultID),
		pageview.Object("Bound", bound), pageview.Object("DetailPath", path),
		pageview.Object("Available", h.templates != nil && h.instances != nil),
	))
}

// ProductDetailTemplateNewPage 渲染命名模板的独立新建页：模板清单与新建不再内嵌在商品发布页。
func (h *ProductPageHandle) ProductDetailTemplateNewPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductDetailTemplateNewPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	product := &productdto.ProductResp{}
	if req.ProductID != "" {
		product, err = h.products.Get(c.Request.Context(), &productdto.GetReq{ID: req.ProductID, ProjectID: scope.ProjectID})
		if err != nil {
			pageview.FailScene(c, productErrScene, err)
			return
		}
	}
	candidates, err := h.reader.QueryDetailTemplates(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	defaultID, err := h.reader.QueryDefaultDetailTemplate(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductDetailTemplateNewPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope), pageview.Object("Product", product),
		pageview.Object("Templates", candidates), pageview.Object("DefaultTemplateID", defaultID)))
}

func (h *ProductPageHandle) ProductDetailTemplatePreview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[productdto.DetailTemplatePreviewReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene, productenums.Err(productenums.ErrInvalidParam))
		return
	}
	res, err := productservice.PreviewProductDetailTemplate(c.Request.Context(), h.products, h.instances, req.ProjectID, req.ProductID, req.TemplateID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	// 路由没有声明 HTML 协议：这是数据接口，成功仍交 JSON 结果。
	response.Success(c, res)
}

const MsgProductsTitle = "MsgProductsTitle"
