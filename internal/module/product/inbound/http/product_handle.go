package producthttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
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
)

// ProductPublishTargetPort 是商品编辑页多站投放的最小读写端口，由组合根注入以避免引入依赖环。
type ProductPublishTargetPort interface {
	ListTargetSiteIDs(ctx context.Context, projectID, entityType, entityID string) ([]string, error)
	ReplaceTargets(ctx context.Context, projectID, entityType, entityID string, siteIDs []string) ([]string, error)
}

// ProductHandleDeps 是商品控制器唯一的构造依赖声明；晚接项由组合根在依赖就位后补入。
type ProductHandleDeps struct {
	Service       productcontract.ProductService
	Reader        productcontract.ProductPageReader
	Templates     contenttemplatecontract.ContentTemplateService
	Instances     ProductDetailTemplatePort
	ModePort      presentationcontract.DetailTemplateModePort
	DetailDeps    productservice.DetailTemplateDeps
	L10n          l10ncontract.EditReader
	SeoPages      productservice.DraftPageLister
	SeoContents   contentcontract.ContentService
	Assignments   *assignment.Store
	Assignables   assignment.Directory
	Projects      projectcontract.ProjectLister
	Sites         projectcontract.SiteReader
	Targets       ProductPublishTargetPort
	PublicVariant productcontract.PublicVariantReader
	PublicCatalog productcontract.PublicCatalogReader
	PublicOptions productcontract.PublicProductOptionsReader
}

// ProductHandle 是商品模块唯一的后台控制器：商品主体、分类维度、定价、模板、设置与页面渲染共用一份依赖。
type ProductHandle struct {
	svc productcontract.ProductService

	reader productcontract.ProductPageReader

	templates    contenttemplatecontract.ContentTemplateService
	instances    ProductDetailTemplatePort
	modePort     presentationcontract.DetailTemplateModePort
	templateDeps productservice.DetailTemplateDeps

	// l10n 是编辑页的语种与槽位读口（组合根注入，nil 时编辑页只显示主语言）。
	l10n l10ncontract.EditReader

	seoPages    productservice.DraftPageLister
	seoContents contentcontract.ContentService

	assignments *assignment.Store
	assignables assignment.Directory

	projects projectcontract.ProjectLister
	sites    projectcontract.SiteReader
	targets  ProductPublishTargetPort
}

// NewProductHandle 交出唯一商品控制器句柄。
func NewProductHandle(d ProductHandleDeps) *ProductHandle {
	return &ProductHandle{
		svc:          d.Service,
		reader:       d.Reader,
		templates:    d.Templates,
		instances:    d.Instances,
		modePort:     d.ModePort,
		templateDeps: d.DetailDeps,
		l10n:         d.L10n,
		seoPages:     d.SeoPages,
		seoContents:  d.SeoContents,
		assignments:  d.Assignments,
		assignables:  d.Assignables,
		projects:     d.Projects,
		sites:        d.Sites,
		targets:      d.Targets,
	}
}

// Create 绑定新建表单，交 Service 在同一事务内创建商品与投放账本，并由 Jet 提供真实编辑链接。
func (h *ProductHandle) Create(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(productCreatedTemplate, res), nil
}

// Update 接收编辑器的结构化对象，交 Service 在同一事务内更新主体与投放账本。
func (h *ProductHandle) Update(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if _, err := h.svc.Update(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// Get 读取单个商品事实。
func (h *ProductHandle) Get(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Get(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgDetailSuccess, res), nil
}

// List 读取商品列表事实。
func (h *ProductHandle) List(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.QueryProducts(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgListSuccess, list), nil
}

// Delete 只绑定写入 body，操作人始终取自当前登录态。
func (h *ProductHandle) Delete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// BulkDelete 保留 Service 的整批原子语义。
func (h *ProductHandle) BulkDelete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.BulkDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.BulkDeleteProducts(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// CreateVariant 绑定变体创建表单并注入可信操作人。
func (h *ProductHandle) CreateVariant(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.CreateVariantReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if _, err := h.svc.CreateVariant(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// UpdateVariant 接收变体结构化对象并交 JSON 结果。
func (h *ProductHandle) UpdateVariant(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.UpdateVariantReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	res, err := h.svc.UpdateVariant(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgUpdateSuccess, res), nil
}

// DeleteVariant 删除变体并交统一成功出口。
func (h *ProductHandle) DeleteVariant(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DeleteVariantReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if err := h.svc.DeleteVariant(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// GenerateVariants 按属性组合生成变体并交 JSON 结果。
func (h *ProductHandle) GenerateVariants(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.GenerateVariantsReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	res, err := h.svc.GenerateVariants(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OKMsg(productenums.MsgVariantGenerateSuccess, res), nil
}

// SaveVariantList 保存编辑器提交的变体列表。
func (h *ProductHandle) SaveVariantList(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[productdto.SaveVariantListReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	if _, err := h.svc.SaveVariantList(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// AddRating 接收标准表单并返回完整评分区域，不替换商品编辑器。
func (h *ProductHandle) AddRating(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.AddRatingReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	res, err := h.svc.AddRating(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(productRatingPanelTemplate, ratingPanelData(res)), nil
}

// DeleteRating 将删除后的评分事实交同一 Jet 区域，失败保留当前输入。
func (h *ProductHandle) DeleteRating(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DeleteRatingReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.DeleteRating(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(productRatingPanelTemplate, ratingPanelData(res)), nil
}

// ratingPanelData 是评分区域唯一的数据形状：模板只认 Rating 一项。
func ratingPanelData(res *productdto.RatingResp) map[string]any {
	return map[string]any{"Rating": res}
}
