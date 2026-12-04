package producthttp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/l10n"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const (
	ProductListPageTemplate   = "admin/product/products.html"
	ProductNewPageTemplate    = "admin/product/products_new.html"
	ProductEditPageTemplate   = "admin/product/product_edit.html"
	ProductDetailPageTemplate = "admin/product/product_detail.html"

	// 商品 SEO 与评分各自独立成页：编辑页只保留单实体主表单。
	ProductSEOPageTemplate    = "admin/product/product_seo.html"
	ProductRatingPageTemplate = "admin/product/product_rating.html"

	productCreatedTemplate     = "admin/product/components/product_created.html"
	productRatingPanelTemplate = "admin/product/components/product_rating_panel.html"

	productErrScene = "product"
)

var productActionDoneMsg = productenums.ActionDoneMessage()

// ProductHandle 是商品主体（商品、变体、评分）的读写控制器。
type ProductHandle struct {
	svc          productcontract.ProductService
	templateDeps productservice.DetailTemplateDeps
	modePort     presentationcontract.DetailTemplateModePort
}

// ProductPageHandle 是商品后台页面的控制器：页面读模型与跨模块端口都由构造实参给齐。
type ProductPageHandle struct {
	products productcontract.ProductService

	// l10n 是编辑页的语种与槽位读口（组合根注入，nil 时编辑页只显示主语言）。
	l10n l10ncontract.EditReader

	reader productcontract.ProductPageReader

	templates contenttemplatecontract.ContentTemplateService
	instances ProductDetailTemplatePort

	modePort ProductDetailTemplateModePort

	seoPages    productservice.DraftPageLister
	seoContents contentcontract.ContentService

	assignments *assignment.Store
	assignables assignment.Directory
}

// NewProductHandle 交出商品主体句柄：详情模板写入口所需的跨模块依赖由构造实参传入。
func NewProductHandle(svc productcontract.ProductService, deps productservice.DetailTemplateDeps,
	modePort presentationcontract.DetailTemplateModePort) *ProductHandle {
	return &ProductHandle{svc: svc, templateDeps: deps, modePort: modePort}
}

// NewProductPageHandle 交出商品后台页面句柄：渲染所需的跨模块端口全部是构造实参，
// 句柄不再接受运行期注入。
func NewProductPageHandle(products productcontract.ProductService,
	reader productcontract.ProductPageReader,
	templates contenttemplatecontract.ContentTemplateService,
	instances ProductDetailTemplatePort,
	modePort ProductDetailTemplateModePort,
	seoPages productservice.DraftPageLister,
	seoContents contentcontract.ContentService) *ProductPageHandle {
	return &ProductPageHandle{
		products: products, reader: reader,
		templates: templates, instances: instances, modePort: modePort,
		seoPages: seoPages, seoContents: seoContents,
	}
}

// Create 绑定新建表单，交 Service 创建并由 Jet 提供真实编辑链接。
func (h *ProductHandle) Create(c *gin.Context) {
	productWrite.RunForm[productdto.CreateReq, *productdto.ProductResp](c,
		func(ctx context.Context, req *productdto.CreateReq) (*productdto.ProductResp, error) {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.Create(ctx, req)
		},
		func(c *gin.Context, res *productdto.ProductResp) {
			pageview.RenderFragment(c, productCreatedTemplate, res)
		})
}

// Update 接收编辑器的结构化对象，结果交 Jet，失败不替换已编辑内容。
// 编辑器提交的是 JSON 对象，失败落 HTML 错误区而不是 JSON 参数出口。
func (h *ProductHandle) Update(c *gin.Context) {
	productWrite.RunJSON[productdto.UpdateReq, *productdto.ProductResp](c,
		func(ctx context.Context, req *productdto.UpdateReq) (*productdto.ProductResp, error) {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.Update(ctx, req)
		},
		func(c *gin.Context, _ *productdto.ProductResp) { pageview.Success(c) })
}

// Get 读取单个商品事实。
func (h *ProductHandle) Get(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.svc.Get(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgDetailSuccess, res)
}

// List 读取商品列表事实。
func (h *ProductHandle) List(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	list, err := h.svc.QueryProducts(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.SuccessWithMessage(c, productenums.MsgListSuccess, list)
}

// Delete 只绑定写入 body，操作人始终取自当前登录态。
func (h *ProductHandle) Delete(c *gin.Context) {
	productWrite.RunFormErr[productdto.DeleteReq](c,
		func(ctx context.Context, req *productdto.DeleteReq) error {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.Delete(ctx, req)
		}, pageview.Success)
}

// BulkDelete 保留 Service 的整批原子语义，失败事实交共享 Jet 出口。
func (h *ProductHandle) BulkDelete(c *gin.Context) {
	productWrite.RunFormErr[productdto.BulkDeleteReq](c,
		func(ctx context.Context, req *productdto.BulkDeleteReq) error {
			_, err := h.svc.BulkDeleteProducts(ctx, req)
			return err
		}, pageview.Success)
}

// CreateVariant 绑定变体创建表单并注入可信操作人。
func (h *ProductHandle) CreateVariant(c *gin.Context) {
	productWrite.RunFormErr[productdto.CreateVariantReq](c,
		func(ctx context.Context, req *productdto.CreateVariantReq) error {
			req.OperatorID = builtin.OperatorName(c)
			_, err := h.svc.CreateVariant(ctx, req)
			return err
		}, pageview.Success)
}

// UpdateVariant 接收变体结构化对象并交 JSON 结果。
func (h *ProductHandle) UpdateVariant(c *gin.Context) {
	productWrite.RunJSON[productdto.UpdateVariantReq, *productdto.VariantResp](c,
		func(ctx context.Context, req *productdto.UpdateVariantReq) (*productdto.VariantResp, error) {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.UpdateVariant(ctx, req)
		},
		func(c *gin.Context, res *productdto.VariantResp) {
			response.SuccessWithMessage(c, productenums.MsgUpdateSuccess, res)
		})
}

// DeleteVariant 删除变体并交统一成功出口。
func (h *ProductHandle) DeleteVariant(c *gin.Context) {
	productWrite.RunFormErr[productdto.DeleteVariantReq](c,
		func(ctx context.Context, req *productdto.DeleteVariantReq) error {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.DeleteVariant(ctx, req)
		}, pageview.Success)
}

// GenerateVariants 按属性组合生成变体并交 JSON 结果。
func (h *ProductHandle) GenerateVariants(c *gin.Context) {
	productWrite.RunJSON[productdto.GenerateVariantsReq, *productdto.GenerateVariantsResp](c,
		func(ctx context.Context, req *productdto.GenerateVariantsReq) (*productdto.GenerateVariantsResp, error) {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.GenerateVariants(ctx, req)
		},
		func(c *gin.Context, res *productdto.GenerateVariantsResp) {
			response.SuccessWithMessage(c, productenums.MsgVariantGenerateSuccess, res)
		})
}

// SaveVariantList 保存编辑器提交的变体列表。
func (h *ProductHandle) SaveVariantList(c *gin.Context) {
	productWrite.RunJSON[productdto.SaveVariantListReq, *productdto.SaveVariantListResp](c,
		func(ctx context.Context, req *productdto.SaveVariantListReq) (*productdto.SaveVariantListResp, error) {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.SaveVariantList(ctx, req)
		},
		func(c *gin.Context, res *productdto.SaveVariantListResp) {
			response.SuccessMsg(c, productActionDoneMsg, res)
		})
}

// AddRating 接收标准表单并返回完整评分区域，不替换商品编辑器。
func (h *ProductHandle) AddRating(c *gin.Context) {
	productWrite.RunForm[productdto.AddRatingReq, *productdto.RatingResp](c,
		func(ctx context.Context, req *productdto.AddRatingReq) (*productdto.RatingResp, error) {
			req.OperatorID = builtin.OperatorName(c)
			return h.svc.AddRating(ctx, req)
		},
		func(c *gin.Context, res *productdto.RatingResp) {
			pageview.RenderFragment(c, productRatingPanelTemplate, pageview.Objects(pageview.Object("Rating", res)))
		})
}

// DeleteRating 将删除后的评分事实交同一 Jet 区域，失败保留当前输入。
func (h *ProductHandle) DeleteRating(c *gin.Context) {
	productWrite.RunForm[productdto.DeleteRatingReq, *productdto.RatingResp](c,
		func(ctx context.Context, req *productdto.DeleteRatingReq) (*productdto.RatingResp, error) {
			return h.svc.DeleteRating(ctx, req)
		},
		func(c *gin.Context, res *productdto.RatingResp) {
			pageview.RenderFragment(c, productRatingPanelTemplate, pageview.Objects(pageview.Object("Rating", res)))
		})
}

// ProductsPage 渲染商品列表页。
func (h *ProductPageHandle) ProductsPage(c *gin.Context) {
	h.productsPage(c, false)
}

// MyProductsPage 渲染分配给我的商品。
func (h *ProductPageHandle) MyProductsPage(c *gin.Context) {
	h.productsPage(c, true)
}

func (h *ProductPageHandle) productsPage(c *gin.Context, mineOnly bool) {
	req, err := binding.ParseQuery[productdto.ProductListPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	var ids []string
	if mineOnly {
		var idsErr error
		ids, idsErr = h.myProductIDs(c)
		if idsErr != nil {
			pageview.FailScene(c, productErrScene, idsErr)
			return
		}
	}
	result, err := h.products.QueryProducts(c.Request.Context(), &productdto.ListReq{ProjectID: scope.ProjectID, Keyword: req.Keyword, Status: req.Status, Page: req.Page, Size: 20, IDs: ids})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	categories, err := h.products.CategoryNodes(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	brands, err := h.products.CatalogBrands(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	tags, err := h.products.CatalogTags(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	warehouses, err := h.products.CatalogWarehouses(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductListPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Query", req),
		pageview.Object("Result", result), pageview.Object("Categories", categories), pageview.Object("Brands", brands),
		pageview.Object("Tags", tags), pageview.Object("WarehouseOptions", warehouses),
		pageview.Object("Rules", h.products.ListPricingRuleTypes(c.Request.Context())),
		pageview.Object("Roundings", h.products.ListPricingRoundingOptions(c.Request.Context())),
		pageview.Object("MineOnly", mineOnly), pageview.Object("BasePath", productBasePath(mineOnly))))
}

// ProductNewPage 渲染新建商品页。
func (h *ProductPageHandle) ProductNewPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductNewPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	warehouses, err := h.products.CatalogWarehouses(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	attributes, err := h.products.CatalogAttributes(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	skus, err := h.products.CatalogWarehouseSKUs(c.Request.Context(), scope.ProjectID, warehouses)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	templates, err := h.products.CatalogEntityTemplates(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductNewPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("WarehouseOptions", warehouses),
		pageview.Object("Attributes", attributes), pageview.Object("WarehouseSKUOptions", skus), pageview.Object("TemplateCatalog", templates)))
}

// ProductEditPage 渲染商品编辑页。
func (h *ProductPageHandle) ProductEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductEditPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	facts, err := h.products.ProductEditPageResp(c.Request.Context(), scope.ProjectID, req.ProductID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	editFacts := h.editFactsOf(c.Request.Context(), scope.ProjectID, req.ProductID, req.Lang)
	pageview.RenderPage(c, ProductEditPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Product", facts.Product), pageview.Object("L10n", editFacts), pageview.Object("Categories", facts.Categories),
		pageview.Object("Brands", facts.Brands), pageview.Object("Tags", facts.Tags), pageview.Object("Attributes", facts.Attributes),
		pageview.Object("WarehouseOptions", facts.WarehouseOptions), pageview.Object("WarehouseSKUOptions", facts.WarehouseSKUOptions), pageview.Object("TplPanel", facts.TplPanel),
		pageview.Object("BundleItems", facts.BundleItems), pageview.Object("BundleCandidates", facts.BundleCandidates),
		pageview.Object("SKUCatalog", facts.SKUCatalog), pageview.Object("BundleRows", facts.BundleRows)))
}

// editFactsOf 取该商品在当前语种下的本地化槽位事实；未装配或读取失败时给空事实。
func (h *ProductPageHandle) editFactsOf(ctx context.Context, projectID, productID, lang string) l10ncontract.EditFacts {
	if h.l10n == nil {
		return l10ncontract.EditFacts{}
	}
	facts, err := h.l10n.EditFacts(ctx, projectID, l10n.EntityProduct, productID, lang)
	if err != nil {
		return l10ncontract.EditFacts{}
	}
	return facts
}

// ProductDetailPage 渲染商品详情页。
func (h *ProductPageHandle) ProductDetailPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductDetailPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	product, err := h.products.Get(c.Request.Context(), &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	panel, err := h.products.QueryDetailTemplatePanel(c.Request.Context(), scope.ProjectID, product.ID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	// 详情页展示模板名而不是内部 ID：候选清单同时供「当前模板 / 类型默认」两处解析。
	candidates, err := h.reader.QueryDetailTemplates(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	defaultTemplateID, err := h.reader.QueryDefaultDetailTemplate(c.Request.Context(), scope.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	detailPath := h.reader.ProductDetailPath(c.Request.Context(), scope.ProjectID, product)
	pageview.RenderPage(c, ProductDetailPageTemplate, pageview.Objects(
		pageview.Object("Scope", scope), pageview.Object("Product", product), pageview.Object("TplPanel", panel),
		pageview.Object("Templates", candidates), pageview.Object("DefaultTemplateID", defaultTemplateID),
		pageview.Object("DetailPath", detailPath)))
}

// ProductSEOPage 渲染商品的独立 SEO 检查页（编辑页只保留单实体主表单）。
func (h *ProductPageHandle) ProductSEOPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductDetailPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	product, err := h.products.Get(c.Request.Context(), &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductSEOPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Product", product)))
}

// ProductRatingPage 渲染商品的独立评分维护页。
func (h *ProductPageHandle) ProductRatingPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductDetailPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	product, err := h.products.Get(c.Request.Context(), &productdto.GetReq{ProjectID: scope.ProjectID, ID: req.ProductID})
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductRatingPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Product", product)))
}

// PreviewVariant 预览变体组合。变体预览由 product_variant_write.js 以 FormData 提交；
// 显式表单入口保留 DTO 的 BindForm 钩子（attr:<id> 重复键 → Selections）。
func (h *ProductPageHandle) PreviewVariant(c *gin.Context) {
	form, err := binding.ParseForm[productdto.VariantPreviewFormReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.products.PreviewVariantCombinations(c.Request.Context(), form.ServiceReq())
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	response.Success(c, res)
}

// ProductPreviewFrame 渲染已保存商品的预览帧。
func (h *ProductPageHandle) ProductPreviewFrame(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseQuery[productdto.ProductPreviewFrameReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := productservice.PreviewSavedProduct(c.Request.Context(), h.products, h.reader, h.instances, req.ProjectID, req.ProductID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(res.HTML))
}

// SynthesizeVariants 从 SKU 目录多选合成变量（每 SKU 一条变量）。
func (h *ProductPageHandle) SynthesizeVariants(c *gin.Context) {
	form, err := binding.ParseForm[productdto.SynthesizeVariantsFormReq](c)
	if err != nil {
		pageview.FailParam(c, productErrScene)
		return
	}
	req := form.ToReq()
	if _, serr := h.products.SynthesizeVariantsFromSKUs(c.Request.Context(), req); serr != nil {
		pageview.FailScene(c, productErrScene, serr)
		return
	}
	pageview.Success(c)
}

// SaveBundle 保存套装明细（文本行 productId|min|default|max）。
func (h *ProductPageHandle) SaveBundle(c *gin.Context) {
	form, err := binding.ParseForm[productdto.SaveBundleFormReq](c)
	if err != nil {
		pageview.FailParam(c, productErrScene)
		return
	}
	if serr := h.products.SaveBundleItems(c.Request.Context(), form.ToReq()); serr != nil {
		pageview.FailScene(c, productErrScene, serr)
		return
	}
	pageview.Success(c)
}

// SaveBundleConfig 保存套装整体配置（定价方式/折扣、整套上下限、展示样式）。
func (h *ProductPageHandle) SaveBundleConfig(c *gin.Context) {
	form, err := binding.ParseForm[productdto.BundleConfigFormReq](c)
	if err != nil {
		pageview.FailParam(c, productErrScene)
		return
	}
	cfg := form.ToJSON()
	if _, serr := h.products.Update(c.Request.Context(), &productdto.UpdateReq{
		ID: form.ProductID, ProjectID: form.ProjectID, BundleConfig: cfg,
	}); serr != nil {
		pageview.FailScene(c, productErrScene, serr)
		return
	}
	pageview.Success(c)
}

// BulkVariantPrice 变量区批量设价。
func (h *ProductPageHandle) BulkVariantPrice(c *gin.Context) {
	form, err := binding.ParseForm[productdto.BulkVariantPriceFormReq](c)
	if err != nil {
		pageview.FailParam(c, productErrScene)
		return
	}
	if serr := h.products.BulkUpdateVariantPrices(c.Request.Context(), form.ToReq()); serr != nil {
		pageview.FailScene(c, productErrScene, serr)
		return
	}
	pageview.Success(c)
}
