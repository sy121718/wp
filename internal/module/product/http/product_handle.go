package producthttp

import (
	"context"
	"go_wp/internal/middleware/builtin"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type productWrites interface {
	BulkDeleteProducts(ctx context.Context, req *productdto.BulkDeleteReq) (res *productdto.BulkResultResp, err error)
	Create(ctx context.Context, req *productdto.CreateReq) (res *productdto.ProductResp, err error)
	Delete(ctx context.Context, req *productdto.DeleteReq) (err error)
	SaveVariantList(ctx context.Context, req *productdto.SaveVariantListReq) (res *productdto.SaveVariantListResp, err error)
	Update(ctx context.Context, req *productdto.UpdateReq) (res *productdto.ProductResp, err error)
}

// ProductHandleDeps 是商品控制器唯一的构造依赖声明；晚接项由组合根在依赖就位后补入。
type ProductHandleDeps struct {
	Service *productservice.Service

	Templates   contenttemplatecontract.ContentTemplateService
	Instances   ProductDetailTemplatePort
	ModePort    presentationcontract.DetailTemplateModePort
	DetailDeps  productservice.DetailTemplateDeps
	L10n        l10ncontract.EditReader
	SeoTitles   productservice.SeoTitleExtraSources
	Assignments *assignment.Store
	Assignables assignment.Directory
	Projects    projectcontract.ProjectLister
	Sites       projectcontract.SiteReader
	Targets     presentationcontract.PublishTargetReader
}

// ProductHandle 是商品模块唯一的后台控制器：商品主体、分类维度、定价、模板、设置与页面渲染共用一份依赖。
type ProductHandle struct {
	svc          *productservice.Service
	writes       productWrites
	taxonomy     taxonomyActions
	pricing      pricingActions
	editor       editorActions
	publication  publicationActions
	read         productservice.ProductReadPort
	catalog      catalogProductQueries
	terms        catalogTaxonomyQueries
	resolveScope func(ctx context.Context, projectID string) (*productcontract.CatalogScope, error)

	templates    contenttemplatecontract.ContentTemplateService
	instances    ProductDetailTemplatePort
	modePort     presentationcontract.DetailTemplateModePort
	templateDeps productservice.DetailTemplateDeps

	// l10n 是编辑页的语种与槽位读口（组合根注入，nil 时编辑页只显示主语言）。
	l10n l10ncontract.EditReader

	seoTitles productservice.SeoTitleExtraSources

	assignments *assignment.Store
	assignables assignment.Directory

	projects projectcontract.ProjectLister
	sites    projectcontract.SiteReader
	targets  presentationcontract.PublishTargetReader
}

// NewProductHandle 交出唯一商品控制器句柄。
func NewProductHandle(d ProductHandleDeps) *ProductHandle {
	return &ProductHandle{
		svc:          d.Service,
		writes:       d.Service,
		taxonomy:     d.Service,
		pricing:      d.Service,
		editor:       d.Service,
		publication:  d.Service,
		read:         d.Service,
		catalog:      d.Service,
		terms:        d.Service,
		resolveScope: d.Service.ResolveCatalogScope,
		templates:    d.Templates,
		instances:    d.Instances,
		modePort:     d.ModePort,
		templateDeps: d.DetailDeps,
		l10n:         d.L10n,
		seoTitles:    d.SeoTitles,
		assignments:  d.Assignments,
		assignables:  d.Assignables,
		projects:     d.Projects,
		sites:        d.Sites,
		targets:      d.Targets,
	}
}

// ExportCatalog 只返回站点示例草稿的可移植字段。
func (h *ProductHandle) ExportCatalog(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.ExportCatalogReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ExportCatalog(c.Context(), h.sites, req)
}

// ImportCatalog 接收商品、属性和变体，由服务统一写入草稿与投放记录。
func (h *ProductHandle) ImportCatalog(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.ImportCatalogReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	return h.svc.ImportCatalog(c.Context(), h.sites, req)
}

// Create 绑定新建表单，交 Service 在同一事务内创建商品与投放账本，并由 Jet 模板头声明提供真实编辑链接片段。
func (h *ProductHandle) Create(c *web.Ctx) (any, error) {
	req, err := binding.Form[productdto.CreateReq](c)
	if err != nil {
		return nil, err
	}

	req.OperatorID = builtin.OperatorName(c)

	return h.writes.Create(c.Context(), req)
}

// Update 接收编辑器的结构化对象，交 Service 在同一事务内更新主体与投放账本。
func (h *ProductHandle) Update(c *web.Ctx) error {
	req, err := binding.JSON[productdto.UpdateReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	_, err = h.writes.Update(c.Context(), req)
	return err
}

func (h *ProductHandle) OpenVisualDescription(c *web.Ctx) (any, error) {
	req, err := binding.Form[productdto.DescriptionModeReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.OpenVisualDescription(c.Context(), req, builtin.OperatorName(c))
}

func (h *ProductHandle) RestoreRichDescription(c *web.Ctx) error {
	req, err := binding.Form[productdto.DescriptionModeReq](c)
	if err != nil {
		return err
	}
	return h.svc.RestoreRichDescription(c.Context(), req, builtin.OperatorName(c))
}

// Get 读取单个商品事实。
func (h *ProductHandle) Get(c *web.Ctx) (any, error) {
	req, err := binding.Query[productdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	return h.read.Get(c.Context(), req)
}

// Delete 只绑定写入 body，操作人始终取自当前登录态。
func (h *ProductHandle) Delete(c *web.Ctx) error {
	req, err := binding.Form[productdto.DeleteReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	return h.writes.Delete(c.Context(), req)
}

// BulkDelete 保留 Service 的整批原子语义。
func (h *ProductHandle) BulkDelete(c *web.Ctx) error {
	req, err := binding.Form[productdto.BulkDeleteReq](c)
	if err != nil {
		return err
	}

	_, err = h.writes.BulkDeleteProducts(c.Context(), req)
	return err
}

// CreateVariant 绑定变体创建表单并注入可信操作人。
func (h *ProductHandle) CreateVariant(c *web.Ctx) error {
	req, err := binding.Form[productdto.CreateVariantReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	_, err = h.svc.CreateVariant(c.Context(), req)
	return err
}

// UpdateVariant 接收变体结构化对象并交 JSON 结果。
func (h *ProductHandle) UpdateVariant(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.UpdateVariantReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	return h.svc.UpdateVariant(c.Context(), req)
}

// DeleteVariant 删除变体并交统一成功出口。
func (h *ProductHandle) DeleteVariant(c *web.Ctx) error {
	req, err := binding.Form[productdto.DeleteVariantReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	return h.svc.DeleteVariant(c.Context(), req)
}

// GenerateVariants 按属性组合生成变体并交 JSON 结果。
func (h *ProductHandle) GenerateVariants(c *web.Ctx) (any, error) {
	req, err := binding.JSON[productdto.GenerateVariantsReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	return h.svc.GenerateVariants(c.Context(), req)
}

// SaveVariantList 保存编辑器提交的变体列表。
func (h *ProductHandle) SaveVariantList(c *web.Ctx) error {
	req, err := binding.JSON[productdto.SaveVariantListReq](c)
	if err != nil {
		return err
	}

	req.OperatorID = builtin.OperatorName(c)

	_, err = h.writes.SaveVariantList(c.Context(), req)
	return err
}

// AddRating 接收标准表单并返回完整评分区域，不替换商品编辑器。
func (h *ProductHandle) AddRating(c *web.Ctx) (any, error) {
	req, err := binding.Form[productdto.AddRatingReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.OperatorName(c)
	res, err := h.svc.AddRating(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return ratingPanelData(res), nil
}

// DeleteRating 将删除后的评分事实交同一 Jet 区域，失败保留当前输入。
func (h *ProductHandle) DeleteRating(c *web.Ctx) (any, error) {
	req, err := binding.Form[productdto.DeleteRatingReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.DeleteRating(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return ratingPanelData(res), nil
}

// ratingPanelData 是评分区域唯一的数据形状：模板只认 Rating 一项。
func ratingPanelData(res *productdto.RatingResp) map[string]any {
	return map[string]any{"Rating": res}
}
