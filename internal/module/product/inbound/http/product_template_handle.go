package producthttp

import (
	"context"
	"strings"

	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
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

// ProductDetailTemplatePort 是商品详情页模板所需的展示实例端口。
type ProductDetailTemplatePort interface {
	GetByEntity(ctx context.Context, req *presentationcontract.GetByEntityReq) (res *presentationcontract.InstanceResp, err error)
	PreviewInstance(ctx context.Context, req *presentationcontract.PreviewInstanceReq) (res *presentationcontract.PreviewInstanceResp, err error)
	CreateInstance(ctx context.Context, req *presentationcontract.CreateInstanceReq) (res *presentationcontract.InstanceResp, err error)
	Rebuild(ctx context.Context, req *presentationcontract.RebuildReq) (res *presentationcontract.InstanceResp, err error)

	UpdateURL(ctx context.Context, req *presentationcontract.UpdateURLReq) (res *presentationcontract.InstanceResp, err error)
}

// ProductDetailTemplateModePort 是详情模板模式切换所需的展示实例端口。
type ProductDetailTemplateModePort = presentationcontract.DetailTemplateModePort

// ReapplyDetailTemplatePreset 重新套用详情模板预设文档。
func (h *ProductHandle) ReapplyDetailTemplatePreset(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DetailTemplateModeReapplyReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.ReapplyDetailTemplatePreset(c.Request().Context(), h.modePort, req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// RollbackDetailTemplateDocument 回滚详情模板文档到指定快照。
func (h *ProductHandle) RollbackDetailTemplateDocument(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DetailTemplateModeRollbackReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.RollbackDetailTemplateDocument(c.Request().Context(), h.modePort, req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// CreateDetailTemplate 新建命名详情模板。
func (h *ProductHandle) CreateDetailTemplate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DetailTemplateCreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.CreateDetailTemplate(c.Request().Context(), h.templateDeps, req.ProjectID, req.Name, req.CopyFrom); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// PublishDetailTemplate 发布详情模板到商品的路径。
func (h *ProductHandle) PublishDetailTemplate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DetailTemplatePublishReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.PublishDetailTemplate(c.Request().Context(), h.templateDeps, req.ProjectID, req.SiteID, req.ProductID, req.TemplateID, req.URLPath); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// ApplyDetailTemplate 把模板绑定到商品。
func (h *ProductHandle) ApplyDetailTemplate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DetailTemplateApplyReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.ApplyDetailTemplate(c.Request().Context(), h.templateDeps.Instances, req.ProjectID, req.ProductID, req.TemplateID); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// UpdateDetailTemplateURL 改写商品详情页路径。
func (h *ProductHandle) UpdateDetailTemplateURL(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[productdto.DetailTemplateUpdateURLReq](c)
	if err != nil {
		return nil, err
	}
	if err := productservice.UpdateDetailTemplateURL(c.Request().Context(), h.templateDeps.Instances, req.ProjectID, req.ProductID, req.NewPath, req.WithRedirect); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// ProductDetailTemplatePage 渲染商品详情页模板管理页。
func (h *ProductHandle) ProductDetailTemplatePage(c *web.Ctx) (web.Result, error) {
	return h.renderProductDetailTemplatePage(c, nil)
}

// ProductDetailTemplatePageWithSites 返回注入工程站点读口的商品详情页模板管理页处理器。
func (h *ProductHandle) ProductDetailTemplatePageWithSites(sites projectcontract.SiteReader) web.ResultHandler {
	return func(c *web.Ctx) (web.Result, error) {
		return h.renderProductDetailTemplatePage(c, sites)
	}
}

func (h *ProductHandle) renderProductDetailTemplatePage(c *web.Ctx, sites projectcontract.SiteReader) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductDetailTemplatePageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product, err := h.svc.Get(ctx, &productdto.GetReq{ID: req.ProductID, ProjectID: scope.ProjectID})
	if err != nil {
		return nil, err
	}
	candidates, defaultID, err := h.svc.QueryDetailTemplatePicker(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	bound, err := h.reader.QueryBoundDetailTemplate(ctx, scope.ProjectID, product.ID)
	if err != nil {
		return nil, err
	}
	path := h.reader.ProductDetailPath(ctx, scope.ProjectID, product)
	siteList, selectedSiteID := resolveTemplatePageSites(ctx, sites, scope.ProjectID, c.QueryValue("siteId"))
	return c.View(ProductDetailTemplatePageTemplate, web.Data{
		"Scope": scope, "Product": product,
		"Templates": candidates, "DefaultTemplateID": defaultID,
		"Bound": bound, "DetailPath": path,
		"Available":      h.templates != nil && h.instances != nil,
		"Sites":          siteList,
		"SelectedSiteID": selectedSiteID,
	}), nil
}

// resolveTemplatePageSites 读取当前工程的真实站点列表并校验 ?siteId= 归属；绝不自动回退默认站。
func resolveTemplatePageSites(ctx context.Context, sites projectcontract.SiteReader, projectID, rawSiteID string) ([]projectcontract.SiteResp, string) {
	want := strings.TrimSpace(rawSiteID)
	projectID = strings.TrimSpace(projectID)
	if sites == nil {
		return nil, want
	}
	if projectID == "" {
		return nil, ""
	}
	list, err := sites.ListSites(ctx, projectID)
	if err != nil {
		logger.Scene("product").With("projectId", projectID).With("err", err).Warn("站点列表读取失败，详情模板页不预选站点")
		return nil, ""
	}
	if want == "" {
		return list, ""
	}
	for i := range list {
		if list[i].ID == want {
			return list, list[i].ID
		}
	}
	return list, ""
}

// ProductDetailTemplateNewPage 渲染命名模板的独立新建页：模板清单与新建不再内嵌在商品发布页。
func (h *ProductHandle) ProductDetailTemplateNewPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	req, err := binding.Query[productdto.ProductDetailTemplateNewPageReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	product := &productdto.ProductResp{}
	if req.ProductID != "" {
		product, err = h.svc.Get(ctx, &productdto.GetReq{ID: req.ProductID, ProjectID: scope.ProjectID})
		if err != nil {
			return nil, err
		}
	}
	candidates, err := h.reader.QueryDetailTemplates(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	defaultID, err := h.reader.QueryDefaultDetailTemplate(ctx, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	return c.View(ProductDetailTemplateNewPageTemplate, web.Data{
		"Scope": scope, "Product": product,
		"Templates": candidates, "DefaultTemplateID": defaultID}), nil
}

// ProductDetailTemplatePreview 预览详情模板（数据接口，成功仍交 JSON）。
func (h *ProductHandle) ProductDetailTemplatePreview(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[productdto.DetailTemplatePreviewReq](c)
	if err != nil {
		return nil, err
	}
	res, err := productservice.PreviewProductDetailTemplate(c.Request().Context(), h.svc, h.instances, req.ProjectID, req.ProductID, req.TemplateID)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}
