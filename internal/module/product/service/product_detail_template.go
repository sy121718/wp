package productservice

import (
	"context"
	"errors"
	"net/http"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

type DetailTemplateInstancePort interface {
	GetByEntity(ctx context.Context, req *presentationcontract.GetByEntityReq) (res *presentationcontract.InstanceResp, err error)
	PreviewInstance(ctx context.Context, req *presentationcontract.PreviewInstanceReq) (res *presentationcontract.PreviewInstanceResp, err error)
	CreateInstance(ctx context.Context, req *presentationcontract.CreateInstanceReq) (res *presentationcontract.InstanceResp, err error)
	Rebuild(ctx context.Context, req *presentationcontract.RebuildReq) (res *presentationcontract.InstanceResp, err error)
	UpdateURL(ctx context.Context, req *presentationcontract.UpdateURLReq) (res *presentationcontract.InstanceResp, err error)
}

type DetailTemplateDeps struct {
	Templates contenttemplatecontract.ContentTemplateService
	Instances DetailTemplateInstancePort
	Products  ProductReadPort
	Projects  projectcontract.ProjectReader
}

var (
	errDetailTemplateNilGetResult = errors.New("product: 模板契约 Get 返回空结果（nil, nil），取不到模板文档")

	errDetailTemplateEmptyDoc = errors.New("product: 复制来源的模板文档为空，拒绝建没有内容的模板")
)

func DetailTemplateDocument(ctx context.Context, templates contenttemplatecontract.ContentTemplateService,
	projectID, templateID string) (doc json.RawMessage, err error) {
	if templates == nil {
		return nil, productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	projectID = strings.TrimSpace(projectID)
	id := strings.TrimSpace(templateID)
	if id == "" {
		tpl, rerr := templates.ResolveTemplateScoped(ctx, projectID, productcontract.EntityTypeProduct)
		if rerr != nil {
			return nil, rerr
		}
		if tpl == nil {
			return nil, errDetailTemplateNilGetResult
		}
		id = tpl.TemplateID
	}
	res, gerr := templates.GetScoped(ctx, projectID, id)
	if gerr != nil {
		return nil, gerr
	}

	if res == nil {
		return nil, errDetailTemplateNilGetResult
	}
	return res.DraftDocument, nil
}

func CreateDetailTemplate(ctx context.Context, deps DetailTemplateDeps, projectID, name, copyFrom string) error {
	projectID, name, copyFrom = strings.TrimSpace(projectID), strings.TrimSpace(name), strings.TrimSpace(copyFrom)
	if name == "" {
		return productenums.Err(productenums.ErrDetailTemplateNameRequired)
	}
	doc, err := DetailTemplateDocument(ctx, deps.Templates, projectID, copyFrom)
	if err != nil {
		return err
	}

	if detailTemplateDocEmpty(doc) {
		return errDetailTemplateEmptyDoc
	}
	_, err = deps.Templates.Create(ctx, &contenttemplatecontract.CreateReq{
		EntityType: productcontract.EntityTypeProduct, Name: name, DraftDocument: doc, ProjectID: projectID,
	})
	return err
}

func detailTemplateDocEmpty(doc json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(doc))
	return trimmed == "" || trimmed == "null"
}

func PublishDetailTemplate(ctx context.Context, deps DetailTemplateDeps, projectID, siteID, productID, templateID, urlPath string) error {
	projectID, siteID, productID = strings.TrimSpace(projectID), strings.TrimSpace(siteID), strings.TrimSpace(productID)
	templateID, urlPath = strings.TrimSpace(templateID), strings.TrimSpace(urlPath)
	if siteID == "" || productID == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if deps.Instances == nil || (urlPath == "" && deps.Products == nil) {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	req := &presentationcontract.CreateInstanceReq{
		ProjectID: projectID, SiteID: siteID, EntityType: productcontract.EntityTypeProduct, EntityID: productID,
		TemplateID: templateID, URLPath: urlPath,
	}
	if req.URLPath == "" {

		product, err := deps.Products.Get(ctx, &productdto.GetReq{ID: productID, ProjectID: projectID})
		if err != nil {
			return err
		}
		if product == nil {
			return productenums.Err(productenums.ErrNotFound)
		}
		req.URLPath = projectcontract.DetailPathForProject(ctx, deps.Projects, projectID,
			projectcontract.KindProduct, product.Slug, productID)
	}
	_, err := deps.Instances.CreateInstance(ctx, req)
	return err
}

func UpdateDetailTemplateURL(ctx context.Context, instances DetailTemplateInstancePort,
	projectID, siteID, productID, newPath string, withRedirect bool) error {
	projectID, siteID, productID, newPath = strings.TrimSpace(projectID), strings.TrimSpace(siteID), strings.TrimSpace(productID), strings.TrimSpace(newPath)
	if siteID == "" || productID == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if newPath == "" {
		return productenums.Err(productenums.ErrDetailTemplatePathRequired)
	}
	if instances == nil {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	_, err := instances.UpdateURL(ctx, &presentationcontract.UpdateURLReq{
		EntityType: productcontract.EntityTypeProduct,
		EntityID:   productID,
		ProjectID:  projectID, SiteID: siteID,
		NewPath:      newPath,
		WithRedirect: withRedirect,
	})
	return err
}

func ApplyDetailTemplate(ctx context.Context, instances DetailTemplateInstancePort,
	projectID, siteID, productID, templateID string) error {
	projectID, siteID, productID, templateID = strings.TrimSpace(projectID), strings.TrimSpace(siteID), strings.TrimSpace(productID), strings.TrimSpace(templateID)
	if siteID == "" || productID == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if instances == nil {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	_, err := instances.Rebuild(ctx, &presentationcontract.RebuildReq{
		EntityType: productcontract.EntityTypeProduct, EntityID: productID, ProjectID: projectID, SiteID: siteID, TemplateID: templateID,
	})
	return err
}

func PreviewDetailTemplate(ctx context.Context, instances DetailTemplateInstancePort,
	projectID, entityID, templateID string) (*presentationcontract.PreviewInstanceResp, error) {
	projectID, entityID, templateID = strings.TrimSpace(projectID), strings.TrimSpace(entityID), strings.TrimSpace(templateID)
	if entityID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if instances == nil {
		return nil, productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	res, err := instances.PreviewInstance(ctx, &presentationcontract.PreviewInstanceReq{
		ProjectID: projectID, EntityType: productcontract.EntityTypeProduct,
		EntityID: entityID, TemplateID: templateID,
	})
	return previewResult(res, err)
}

// SampleProductReader 为设置页模板预览提供样例商品 ID。
type SampleProductReader interface {
	SampleProductID(ctx context.Context, projectID string) (string, error)
}

// CompileSettingsTemplatePreview 编译「前端模板绑定」的实时预览 HTML；缺参、缺样例或编译失败时返回归口提示 key。
func CompileSettingsTemplatePreview(ctx context.Context, samples SampleProductReader, instances DetailTemplateInstancePort,
	projectID, templateID string) (html, noticeKey, noticeFallback string) {
	projectID, templateID = strings.TrimSpace(projectID), strings.TrimSpace(templateID)
	if projectID == "" || templateID == "" {
		return "", "setPrevMiss", "缺少预览参数：先保存模板绑定再预览。"
	}
	if samples == nil {
		return "", "setPrevNone", "工程内还没有商品可供预览。"
	}
	sampleID, err := samples.SampleProductID(ctx, projectID)
	if err != nil {
		logger.Scene("product").With("project", projectID).Error(err, "模板预览样例商品读取失败")
		return "", "setPrevFail", "预览渲染失败（读取样例商品出错）。"
	}
	if sampleID == "" {
		return "", "setPrevNone", "工程内还没有商品可供预览。"
	}
	res, err := PreviewDetailTemplate(ctx, instances, projectID, sampleID, templateID)
	if err != nil || res == nil || strings.TrimSpace(res.HTML) == "" {
		if err != nil {
			logger.Scene("product").With("project", projectID).With("template", templateID).
				Error(err, "模板预览编译失败")
		}
		return "", "setPrevFail", "预览渲染失败（模板可能还不能编译）。"
	}
	return utils.StripHTMLRuntimeTags(res.HTML), "", ""
}

type ProductPreviewBindingReader interface {
	QueryBoundDetailTemplate(context.Context, string, string) (productcontract.BoundTemplateView, error)
}

func PreviewProductDetailTemplate(ctx context.Context, products ProductReadPort, instances DetailTemplateInstancePort,
	projectID, productID, templateID string) (*presentationcontract.PreviewInstanceResp, error) {
	product, err := previewProduct(ctx, products, projectID, productID)
	if err != nil {
		return nil, err
	}
	return PreviewDetailTemplate(ctx, instances, product.ProjectID, product.ID, templateID)
}

func PreviewSavedProduct(ctx context.Context, products ProductReadPort, reader ProductPreviewBindingReader, instances DetailTemplateInstancePort,
	projectID, productID string) (*presentationcontract.PreviewInstanceResp, error) {
	product, err := previewProduct(ctx, products, projectID, productID)
	if err != nil {
		return nil, err
	}
	if instances == nil || reader == nil {
		return nil, productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	bound, err := reader.QueryBoundDetailTemplate(ctx, product.ProjectID, product.ID)
	if err != nil {
		return nil, err
	}
	if !bound.Exists {
		return PreviewDetailTemplate(ctx, instances, product.ProjectID, product.ID, "")
	}
	res, err := instances.PreviewInstance(ctx, &presentationcontract.PreviewInstanceReq{ProjectID: product.ProjectID, InstanceID: bound.InstanceID})
	return previewResult(res, err)
}

func previewProduct(ctx context.Context, products ProductReadPort, projectID, productID string) (*productdto.ProductResp, error) {
	projectID, productID = strings.TrimSpace(projectID), strings.TrimSpace(productID)
	if productID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	if products == nil {
		return nil, productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	product, err := products.Get(ctx, &productdto.GetReq{ProjectID: projectID, ID: productID})
	if err != nil {
		return nil, err
	}
	if product == nil || (projectID != "" && product.ProjectID != projectID) {
		return nil, productenums.Err(productenums.ErrNotFound)
	}
	return product, nil
}

func previewResult(res *presentationcontract.PreviewInstanceResp, err error) (*presentationcontract.PreviewInstanceResp, error) {
	if err != nil {
		return nil, err
	}
	if res == nil || strings.TrimSpace(res.HTML) == "" {
		return nil, productenums.Err(productenums.ErrDetailTemplatePreviewEmpty)
	}
	return res, nil
}

func ReapplyDetailTemplatePreset(ctx context.Context, port presentationcontract.DetailTemplateModePort, req *productdto.DetailTemplateModeReapplyReq) error {
	if req == nil || strings.TrimSpace(req.InstanceID) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if port == nil {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	_, err := port.ReapplyPreset(ctx, &presentationcontract.ReapplyPresetReq{
		InstanceID: strings.TrimSpace(req.InstanceID), ProjectID: strings.TrimSpace(req.ProjectID), TemplateID: strings.TrimSpace(req.TemplateID),
	})
	return err
}

func RollbackDetailTemplateDocument(ctx context.Context, port presentationcontract.DetailTemplateModePort, req *productdto.DetailTemplateModeRollbackReq) error {
	if req == nil || strings.TrimSpace(req.InstanceID) == "" || strings.TrimSpace(req.SnapshotID) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if port == nil {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	_, err := port.RollbackDocument(ctx, &presentationcontract.RollbackDocumentReq{
		InstanceID: strings.TrimSpace(req.InstanceID), ProjectID: strings.TrimSpace(req.ProjectID), SnapshotID: strings.TrimSpace(req.SnapshotID),
	})
	return err
}

func (s *Service) QueryDetailTemplates(ctx context.Context, projectID string) ([]productcontract.DetailTemplateCandidateView, error) {
	out := []productcontract.DetailTemplateCandidateView{}
	if s.settingsTemplates == nil {
		return out, nil
	}
	rows, err := s.settingsTemplates.List(ctx, &contenttemplatecontract.ListReq{
		EntityType: productcontract.EntityTypeProduct, ProjectID: projectID,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		out = append(out, productcontract.DetailTemplateCandidateView{
			ID:           row.ID,
			Name:         row.Name,
			DraftVersion: row.DraftVersion,
			UpdatedAt:    row.UpdatedAt.TimeOrZero(),
		})
	}
	return out, nil
}

func (s *Service) QueryDefaultDetailTemplate(ctx context.Context, projectID string) (string, error) {
	if s.settingsTemplates == nil {
		return "", nil
	}
	tpl, err := s.settingsTemplates.ResolveTemplateScoped(ctx, projectID, productcontract.EntityTypeProduct)
	if status, ok := facing.StatusOf(err); ok && status == http.StatusNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if tpl == nil {
		return "", nil
	}
	return tpl.TemplateID, nil
}

// QueryDetailTemplatePicker 一次给出模板候选与类型默认模板。
// 详情页与详情模板页都要这一对事实，合并成一个业务查询避免控制器逐份取数。
func (s *Service) QueryDetailTemplatePicker(ctx context.Context, projectID string) ([]productcontract.DetailTemplateCandidateView, string, error) {
	candidates, err := s.QueryDetailTemplates(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	defaultID, err := s.QueryDefaultDetailTemplate(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	return candidates, defaultID, nil
}

// QueryDetailPublication 在站点选定后才读取该站商品实例，禁止把其他站的实例当作本次操作对象。
func (s *Service) QueryDetailPublication(ctx context.Context, projectID, productID, siteID string, sites projectcontract.SiteReader) (*productcontract.DetailPublication, error) {
	list, selected, err := TemplateSites(ctx, sites, projectID, siteID, true)
	if err != nil {
		return nil, err
	}
	out := &productcontract.DetailPublication{Sites: list, SiteID: selected, Available: s.presentations != nil && s.settingsTemplates != nil}
	if !out.Available || selected == "" {
		return out, nil
	}
	out.Templates, out.DefaultTemplateID, err = s.QueryDetailTemplatePicker(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out.Bound, err = boundDetailTemplate(ctx, s.presentations, projectID, productID, selected)
	if err != nil {
		return nil, err
	}
	out.Online = out.Bound.Exists && (out.Bound.Status == "active" || out.Bound.Status == "published")
	if out.Bound.TemplateID != "" {
		for _, tpl := range out.Templates {
			if tpl.ID == out.Bound.TemplateID {
				out.TemplateName = tpl.Name
				break
			}
		}
	}
	return out, nil
}

func (s *Service) QueryBoundDetailTemplate(ctx context.Context, projectID, productID string) (productcontract.BoundTemplateView, error) {
	return boundDetailTemplate(ctx, s.presentations, projectID, productID, "")
}

func boundDetailTemplate(ctx context.Context, instances DetailTemplateInstancePort, projectID, productID, siteID string) (productcontract.BoundTemplateView, error) {
	if instances == nil || productID == "" {
		return productcontract.BoundTemplateView{}, nil
	}
	inst, err := instances.GetByEntity(ctx, &presentationcontract.GetByEntityReq{
		SiteID: siteID, InstanceRole: "detail",
		EntityType: productcontract.EntityTypeProduct, EntityID: productID, ProjectID: projectID,
	})
	if status, ok := facing.StatusOf(err); ok && status == http.StatusConflict && siteID == "" {
		return productcontract.BoundTemplateView{RequiresSite: true}, nil
	}
	if status, ok := facing.StatusOf(err); ok && status == http.StatusNotFound {
		return productcontract.BoundTemplateView{}, nil
	}
	if err != nil {
		return productcontract.BoundTemplateView{}, err
	}
	if inst == nil {
		return productcontract.BoundTemplateView{}, nil
	}
	if siteID != "" && (inst.SiteID != siteID || inst.ProjectID != projectID || inst.EntityType != productcontract.EntityTypeProduct ||
		inst.EntityID != productID || inst.InstanceRole != "detail") {
		return productcontract.BoundTemplateView{}, productenums.Err(productenums.ErrNotFound)
	}
	return productcontract.BoundTemplateView{
		Exists: true, InstanceID: inst.ID, TemplateID: inst.TemplateID,
		SiteID: inst.SiteID,
		Status: inst.Status, URLPath: inst.URLPath, RenderMode: inst.RenderMode,
		SourceTemplateVersionID: inst.SourceTemplateVersionID,
	}, nil
}

func (s *Service) ProductDetailPath(ctx context.Context, projectID string, product *productdto.ProductResp) string {
	return projectcontract.DetailPathForProject(ctx, s.project, projectID, projectcontract.KindProduct, product.Slug, product.ID)
}

// ProductCanvas 只向已投放站点提供同一商品的已发布详情实例。
type ProductCanvas struct {
	Sites                          []projectcontract.SiteResp
	SiteID, InstanceID, TemplateID string
}

func SelectProductCanvas(sites productcontract.ProductSites, projectID, siteID string) ProductCanvas {
	var result ProductCanvas
	if !sites.Known {
		return result
	}
	for _, site := range sites.Sites {
		if site.ProjectID != projectID || site.ID == "" || site.Status != "active" || !sites.Targets[site.ID] {
			continue
		}
		result.Sites = append(result.Sites, site)
		if site.ID == siteID {
			result.SiteID = site.ID
		}
	}
	if siteID == "" && len(result.Sites) == 1 {
		result.SiteID = result.Sites[0].ID
	}
	return result
}

func (c ProductCanvas) WithBinding(bound productcontract.BoundTemplateView) ProductCanvas {
	if c.SiteID != "" && bound.SiteID == c.SiteID && bound.Exists && (bound.Status == "active" || bound.Status == "published") {
		c.InstanceID = bound.InstanceID
		c.TemplateID = bound.TemplateID
	}
	return c
}

func EditProductCanvas(ctx context.Context, instances DetailTemplateInstancePort, sites productcontract.ProductSites, projectID, productID, siteID string) (ProductCanvas, error) {
	canvas := SelectProductCanvas(sites, projectID, siteID)
	if canvas.SiteID == "" {
		return canvas, nil
	}
	bound, err := boundDetailTemplate(ctx, instances, projectID, productID, canvas.SiteID)
	if err != nil {
		return ProductCanvas{}, err
	}
	return canvas.WithBinding(bound), nil
}
