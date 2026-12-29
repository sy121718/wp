package producthttp

import (
	"context"

	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

var (
	_ productservice.ProductReadPort            = (*productservice.Service)(nil)
	_ productservice.DetailTemplateInstancePort = (ProductDetailTemplatePort)(nil)
)

type publicationActions interface {
	ProductDetailPath(ctx context.Context, projectID string, product *productdto.ProductResp) string
	QueryDefaultDetailTemplate(ctx context.Context, projectID string) (string, error)
	QueryDetailTemplates(ctx context.Context, projectID string) ([]productcontract.DetailTemplateCandidateView, error)
	QueryPublishRecords(ctx context.Context, req *productdto.ProductPublishRecordPageReq) (*productcontract.PublishRecordList, error)
	ProductPublishAttempts(ctx context.Context, req *productdto.PublishAttemptListReq) (*productdto.PublishAttemptListResp, error)
}

// ProductDetailTemplatePort 是商品详情页模板所需的展示实例端口。
type ProductDetailTemplatePort interface {
	GetByEntity(ctx context.Context, req *presentationcontract.GetByEntityReq) (res *presentationcontract.InstanceResp, err error)
	PreviewInstance(ctx context.Context, req *presentationcontract.PreviewInstanceReq) (res *presentationcontract.PreviewInstanceResp, err error)
	CreateInstance(ctx context.Context, req *presentationcontract.CreateInstanceReq) (res *presentationcontract.InstanceResp, err error)
	Rebuild(ctx context.Context, req *presentationcontract.RebuildReq) (res *presentationcontract.InstanceResp, err error)

	UpdateURL(ctx context.Context, req *presentationcontract.UpdateURLReq) (res *presentationcontract.InstanceResp, err error)
}

// ReapplyDetailTemplatePreset 重新套用详情模板预设文档。
func (h *ProductHandle) ReapplyDetailTemplatePreset(c *web.Ctx) error {
	req, err := binding.Form[productdto.DetailTemplateModeReapplyReq](c)
	if err != nil {
		return err
	}

	return productservice.ReapplyDetailTemplatePreset(c.Context(), h.modePort, req)
}

// RollbackDetailTemplateDocument 回滚详情模板文档到指定快照。
func (h *ProductHandle) RollbackDetailTemplateDocument(c *web.Ctx) error {
	req, err := binding.Form[productdto.DetailTemplateModeRollbackReq](c)
	if err != nil {
		return err
	}

	return productservice.RollbackDetailTemplateDocument(c.Context(), h.modePort, req)
}

// CreateDetailTemplate 新建命名详情模板。
func (h *ProductHandle) CreateDetailTemplate(c *web.Ctx) error {
	req, err := binding.Form[productdto.DetailTemplateCreateReq](c)
	if err != nil {
		return err
	}

	return productservice.CreateDetailTemplate(c.Context(), h.templateDeps, req.ProjectID, req.Name, req.CopyFrom)
}

// PublishDetailTemplate 发布详情模板到商品的路径。
func (h *ProductHandle) PublishDetailTemplate(c *web.Ctx) error {
	req, err := binding.Form[productdto.DetailTemplatePublishReq](c)
	if err != nil {
		return err
	}

	return productservice.PublishDetailTemplate(c.Context(), h.templateDeps, req.ProjectID, req.SiteID, req.ProductID, req.TemplateID, req.URLPath)
}

// ApplyDetailTemplate 把模板绑定到商品。
func (h *ProductHandle) ApplyDetailTemplate(c *web.Ctx) error {
	req, err := binding.Form[productdto.DetailTemplateApplyReq](c)
	if err != nil {
		return err
	}

	return productservice.ApplyDetailTemplate(c.Context(), h.templateDeps.Instances, req.ProjectID, req.SiteID, req.ProductID, req.TemplateID)
}

// UpdateDetailTemplateURL 改写商品详情页路径。
func (h *ProductHandle) UpdateDetailTemplateURL(c *web.Ctx) error {
	req, err := binding.Form[productdto.DetailTemplateUpdateURLReq](c)
	if err != nil {
		return err
	}

	return productservice.UpdateDetailTemplateURL(c.Context(), h.templateDeps.Instances, req.ProjectID, req.SiteID, req.ProductID, req.NewPath, req.WithRedirect)
}

// ProductDetailTemplatePage 从当前工程的站点中选择详情页投放范围。
func (h *ProductHandle) ProductDetailTemplatePage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductDetailTemplatePageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product, err := h.read.Get(ctx, &productdto.GetReq{ID: req.ProductID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	publication, err := h.svc.QueryDetailPublication(ctx, scope.ProjectID, product.ID, req.SiteID, h.sites)
	if err != nil {
		return nil, err
	}
	return web.Data{"Scope": scope, "Product": product, "Publication": publication, "DetailPath": h.publication.ProductDetailPath(ctx, scope.ProjectID, product)}, nil
}

// ProductDetailTemplateNewPage 渲染命名模板的独立新建页：模板清单与新建不再内嵌在商品发布页。
func (h *ProductHandle) ProductDetailTemplateNewPage(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Query[productdto.ProductDetailTemplateNewPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.resolveScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product := &productdto.ProductResp{}
	if req.ProductID != "" {
		product, err = h.read.Get(ctx, &productdto.GetReq{ID: req.ProductID, ProjectID: scope.ProjectID})
		if err != nil {
			return nil, err
		}
	}
	candidates, err := h.publication.QueryDetailTemplates(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	defaultID, err := h.publication.QueryDefaultDetailTemplate(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	return web.Data{
		"Scope": scope, "Product": product,
		"Templates": candidates, "DefaultTemplateID": defaultID}, nil
}

// ProductDetailTemplatePreview 预览详情模板（数据接口，成功仍交 JSON）。
func (h *ProductHandle) ProductDetailTemplatePreview(c *web.Ctx) (any, error) {
	req, err := binding.Form[productdto.DetailTemplatePreviewReq](c)
	if err != nil {
		return nil, err
	}
	return productservice.PreviewProductDetailTemplate(c.Context(), h.svc, h.instances, req.ProjectID, req.ProductID, req.TemplateID)
}
