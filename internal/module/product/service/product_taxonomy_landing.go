package productservice

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
)

func resolveTaxonomyEntityType(kind string) (string, bool) {
	switch strings.TrimSpace(kind) {
	case "category", productcontract.EntityTypeCategory:
		return productcontract.EntityTypeCategory, true
	case "brand", productcontract.EntityTypeBrand:
		return productcontract.EntityTypeBrand, true
	case "tag", productcontract.EntityTypeTag:
		return productcontract.EntityTypeTag, true
	default:
		return "", false
	}
}

func taxonomyKindOf(entityType string) string {
	switch entityType {
	case productcontract.EntityTypeCategory:
		return "category"
	case productcontract.EntityTypeBrand:
		return "brand"
	case productcontract.EntityTypeTag:
		return "tag"
	default:
		return entityType
	}
}

func taxonomyDefaultArchiveTplTitle(entityType string) string {
	switch entityType {
	case productcontract.EntityTypeCategory:
		return "商品分类默认归档模板"
	case productcontract.EntityTypeBrand:
		return "商品品牌默认归档模板"
	case productcontract.EntityTypeTag:
		return "商品标签默认归档模板"
	default:
		return "归档模板"
	}
}

func taxonomyArchivePath(entityType, slug string) string {
	s := strings.Trim(strings.TrimSpace(slug), "/")
	if s == "" {
		return "/" + entityType
	}
	return "/" + entityType + "/" + s
}

func taxonomyWorkbenchURL(instanceID, entityType, entityID, projectID string) string {
	instanceID = strings.TrimSpace(instanceID)
	if instanceID == "" {
		return ""
	}
	q := url.Values{}
	q.Set("instance", instanceID)
	q.Set("entityType", entityType)
	q.Set("entityId", entityID)
	if projectID != "" {
		q.Set("projectId", projectID)
	}
	return "/workbench?" + q.Encode()
}

func loadTaxonomySlug(ctx context.Context, products ProductReadPort, projectID, entityType, entityID string) (string, error) {
	if products == nil || strings.TrimSpace(entityID) == "" {
		return "", productenums.Err(productenums.ErrInvalidParam)
	}
	switch entityType {
	case productcontract.EntityTypeCategory:
		row, err := products.GetCategory(ctx, &productdto.GetCategoryReq{ID: entityID, ProjectID: projectID})
		if err != nil {
			return "", err
		}
		return row.Slug, nil
	case productcontract.EntityTypeBrand:
		row, err := products.GetBrand(ctx, &productdto.GetBrandReq{ID: entityID, ProjectID: projectID})
		if err != nil {
			return "", err
		}
		return row.Slug, nil
	case productcontract.EntityTypeTag:
		type tagGetter interface {
			GetTag(context.Context, *productdto.GetTagReq) (*productdto.TagResp, error)
		}
		tg, ok := products.(tagGetter)
		if !ok {
			return "", productenums.Err(productenums.ErrDetailTemplateUnavailable)
		}
		row, err := tg.GetTag(ctx, &productdto.GetTagReq{ID: entityID, ProjectID: projectID})
		if err != nil {
			return "", err
		}
		return row.Slug, nil
	default:
		return "", productenums.Err(productenums.ErrInvalidParam)
	}
}

func ensureTaxonomyArchiveTemplate(ctx context.Context, templates contenttemplatecontract.ContentTemplateService, projectID, entityType string) error {
	if templates == nil {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	_, err := templates.ResolveTemplateByRoleScoped(ctx, projectID, entityType, contenttemplatecontract.TemplateRoleArchive)
	if err == nil {
		return nil
	}
	created, err := templates.Create(ctx, &contenttemplatecontract.CreateReq{
		ProjectID:    projectID,
		EntityType:   entityType,
		Name:         taxonomyDefaultArchiveTplTitle(entityType),
		TemplateRole: contenttemplatecontract.TemplateRoleArchive,
		FromFields:   false,
	})
	if err != nil {
		return err
	}
	_, err = templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: created.ID})
	return err
}

func ensureTaxonomyLandingInstance(ctx context.Context, deps DetailTemplateDeps, projectID, siteID, kind, entityID string) (*presentationcontract.InstanceResp, string, error) {
	siteID = strings.TrimSpace(siteID)
	entityType, ok := resolveTaxonomyEntityType(kind)
	if !ok || siteID == "" || strings.TrimSpace(entityID) == "" {
		return nil, "", productenums.Err(productenums.ErrInvalidParam)
	}
	if deps.Instances == nil || deps.Templates == nil {
		return nil, entityType, productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	slug, err := loadTaxonomySlug(ctx, deps.Products, projectID, entityType, entityID)
	if err != nil {
		return nil, entityType, err
	}
	if err := ensureTaxonomyArchiveTemplate(ctx, deps.Templates, projectID, entityType); err != nil {
		return nil, entityType, err
	}
	inst, err := deps.Instances.GetByEntity(ctx, &presentationcontract.GetByEntityReq{
		ProjectID: projectID, SiteID: siteID, EntityType: entityType, EntityID: entityID,
	})
	if err == nil && inst != nil {
		return inst, entityType, nil
	}
	if status, isFacing := facing.StatusOf(err); err != nil && (!isFacing || status != http.StatusNotFound) {
		return nil, entityType, err
	}
	if ensurer, ok := deps.Instances.(presentationcontract.ArchiveInstanceEnsurer); ok {
		resp, eerr := ensurer.EnsureArchiveInstance(ctx, &presentationcontract.EnsureArchiveReq{
			ProjectID: projectID, SiteID: siteID, EntityType: entityType, EntityID: entityID, Slug: slug,
		})
		if eerr != nil {
			return nil, entityType, eerr
		}
		if resp != nil && resp.Skipped != "" {
			return nil, entityType, productenums.Err(productenums.ErrInvalidParam)
		}
	} else {
		tpl, terr := deps.Templates.ResolveTemplateByRoleScoped(ctx, projectID, entityType, contenttemplatecontract.TemplateRoleArchive)
		if terr != nil || tpl == nil {
			return nil, entityType, terr
		}
		if _, cerr := deps.Instances.CreateInstance(ctx, &presentationcontract.CreateInstanceReq{
			ProjectID: projectID, SiteID: siteID, EntityType: entityType, EntityID: entityID,
			URLPath: taxonomyArchivePath(entityType, slug), TemplateID: tpl.TemplateID,
			InstanceRole: contenttemplatecontract.TemplateRoleArchive,
		}); cerr != nil {
			return nil, entityType, cerr
		}
	}
	inst, err = deps.Instances.GetByEntity(ctx, &presentationcontract.GetByEntityReq{
		ProjectID: projectID, SiteID: siteID, EntityType: entityType, EntityID: entityID,
	})
	return inst, entityType, err
}

func queryTaxonomyTemplates(ctx context.Context, templates contenttemplatecontract.ContentTemplateService, projectID, entityType string) ([]productdto.TaxonomyTemplateResp, string, error) {
	out := []productdto.TaxonomyTemplateResp{}
	if templates == nil {
		return out, "", nil
	}
	rows, err := templates.List(ctx, &contenttemplatecontract.ListReq{EntityType: entityType, ProjectID: projectID})
	if err != nil {
		return nil, "", err
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		out = append(out, productdto.TaxonomyTemplateResp{
			ID:           row.ID,
			Name:         row.Name,
			DraftVersion: int(row.DraftVersion),
			UpdatedAt:    row.UpdatedAt.TimeOrZero(),
		})
	}
	defaultID := ""
	if tpl, err := templates.ResolveTemplateByRoleScoped(ctx, projectID, entityType, contenttemplatecontract.TemplateRoleArchive); err == nil && tpl != nil {
		defaultID = tpl.TemplateID
	}
	return out, defaultID, nil
}

// QueryTaxonomyLanding 查询商品分类/品牌/标签的落地页模板、发布状态与工作台地址；端口未装配时返回 Available=false。
func QueryTaxonomyLanding(ctx context.Context, deps DetailTemplateDeps, projectID, kind, entityID, slug string) productdto.TaxonomyLandingResp {
	return QueryTaxonomyLandingForSite(ctx, deps, projectID, "", kind, entityID, slug)
}

// QueryTaxonomyLandingForSite 按指定站点查询落地页状态；siteID 为空时不限定站点。
func QueryTaxonomyLandingForSite(ctx context.Context, deps DetailTemplateDeps, projectID, siteID, kind, entityID, slug string) productdto.TaxonomyLandingResp {
	siteID = strings.TrimSpace(siteID)
	entityType, ok := resolveTaxonomyEntityType(kind)
	normKind := taxonomyKindOf(entityType)
	view := productdto.TaxonomyLandingResp{
		EntityType:     entityType,
		EntityID:       strings.TrimSpace(entityID),
		Kind:           normKind,
		ArchivePath:    taxonomyArchivePath(entityType, slug),
		SelectedSiteID: siteID,
	}
	if !ok || deps.Instances == nil || deps.Templates == nil || strings.TrimSpace(entityID) == "" {
		return view
	}
	view.Available = true
	if list, defID, err := queryTaxonomyTemplates(ctx, deps.Templates, projectID, entityType); err == nil {
		view.Templates = list
		view.DefaultTemplateID = defID
	}
	inst, err := deps.Instances.GetByEntity(ctx, &presentationcontract.GetByEntityReq{
		ProjectID: projectID, SiteID: siteID, EntityType: entityType, EntityID: entityID,
	})
	if err != nil || inst == nil {
		return view
	}
	view.InstanceID = inst.ID
	view.TemplateID = inst.TemplateID
	view.HasCustomLanding = inst.RenderMode == presentationdto.RenderModeDocument
	view.WorkbenchURL = taxonomyWorkbenchURL(inst.ID, entityType, entityID, projectID)
	if inst.URLPath != "" {
		view.ArchivePath = inst.URLPath
	}
	for _, pub := range inst.Publications {
		if pub.ActivePath != "" {
			view.Published = true
			view.PublicURL = pub.ActivePath
			break
		}
	}
	return view
}

// PreviewTaxonomyLanding 实时编译并返回分类/品牌/标签归档落地页 HTML（含实时筛选出的商品列表）。
func PreviewTaxonomyLanding(ctx context.Context, deps DetailTemplateDeps, req *productdto.TaxonomyLandingQueryReq) (*presentationcontract.PreviewInstanceResp, error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	req.Normalize()
	inst, _, err := ensureTaxonomyLandingInstance(ctx, deps, req.ProjectID, req.SiteID, req.Kind, req.ID)
	if err != nil {
		return nil, err
	}
	if inst == nil {
		return nil, productenums.Err(productenums.ErrDetailTemplatePreviewEmpty)
	}
	res, err := deps.Instances.PreviewInstance(ctx, &presentationcontract.PreviewInstanceReq{
		ProjectID: inst.ProjectID, InstanceID: inst.ID,
	})
	return previewResult(res, err)
}

// ApplyTaxonomyLandingTemplate 为分类/品牌/标签选择并应用指定落地页模板。
func ApplyTaxonomyLandingTemplate(ctx context.Context, deps DetailTemplateDeps, modePort presentationcontract.DetailTemplateModePort, req *productdto.TaxonomyLandingActionReq) error {
	if req == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	req.Normalize()
	if modePort == nil {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	inst, _, err := ensureTaxonomyLandingInstance(ctx, deps, req.ProjectID, req.SiteID, req.Kind, req.ID)
	if err != nil {
		return err
	}
	_, err = modePort.ReapplyPreset(ctx, &presentationcontract.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: inst.ProjectID, TemplateID: req.TemplateID,
	})
	return err
}

// PublishTaxonomyLanding 构建并发布分类/品牌/标签落地页静态产物。
func PublishTaxonomyLanding(ctx context.Context, deps DetailTemplateDeps, req *productdto.TaxonomyLandingActionReq) error {
	if req == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	req.Normalize()
	inst, _, err := ensureTaxonomyLandingInstance(ctx, deps, req.ProjectID, req.SiteID, req.Kind, req.ID)
	if err != nil {
		return err
	}
	_, err = deps.Instances.Rebuild(ctx, &presentationcontract.RebuildReq{
		EntityID: req.ID, ProjectID: inst.ProjectID, TemplateID: req.TemplateID,
	})
	return err
}

// OpenTaxonomyLandingVisual 确保落地页实例存在并返回工作台可视化编辑器地址。
func OpenTaxonomyLandingVisual(ctx context.Context, deps DetailTemplateDeps, req *productdto.TaxonomyLandingActionReq) (string, error) {
	if req == nil {
		return "", productenums.Err(productenums.ErrInvalidParam)
	}
	req.Normalize()
	inst, entityType, err := ensureTaxonomyLandingInstance(ctx, deps, req.ProjectID, req.SiteID, req.Kind, req.ID)
	if err != nil {
		return "", err
	}
	if inst == nil {
		return "", productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	return taxonomyWorkbenchURL(inst.ID, entityType, req.ID, inst.ProjectID), nil
}

// ResetTaxonomyLandingTemplate 将自定义可视化落地页恢复为默认模板归档模式。
func ResetTaxonomyLandingTemplate(ctx context.Context, deps DetailTemplateDeps, modePort presentationcontract.DetailTemplateModePort, req *productdto.TaxonomyLandingActionReq) error {
	if req == nil {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	req.Normalize()
	if modePort == nil || deps.Instances == nil {
		return productenums.Err(productenums.ErrDetailTemplateUnavailable)
	}
	entityType, ok := resolveTaxonomyEntityType(req.Kind)
	if !ok {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	inst, err := deps.Instances.GetByEntity(ctx, &presentationcontract.GetByEntityReq{
		ProjectID: req.ProjectID, SiteID: req.SiteID, EntityType: entityType, EntityID: req.ID,
	})
	if err != nil || inst == nil {
		return err
	}
	_, err = modePort.ReapplyPreset(ctx, &presentationcontract.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: inst.ProjectID, TemplateID: "",
	})
	return err
}

// TemplateSites 校验指定站点的工程归属。只有分类归档允许在未指定站点时自动选中唯一站点。
func TemplateSites(ctx context.Context, reader projectcontract.SiteReader, projectID, siteID string, selectSingle bool) ([]projectcontract.SiteResp, string, error) {
	projectID, siteID = strings.TrimSpace(projectID), strings.TrimSpace(siteID)
	var sites []projectcontract.SiteResp
	if reader != nil && projectID != "" {
		var err error
		sites, err = reader.ListSites(ctx, projectID)
		if err != nil {
			return nil, "", err
		}
	}
	if siteID == "" {
		if selectSingle && len(sites) == 1 {
			siteID = sites[0].ID
		}
		return sites, siteID, nil
	}
	for _, site := range sites {
		if site.ID == siteID {
			return sites, siteID, nil
		}
	}
	// 非本站点按未选择显示，不能替换成默认站点。
	return sites, "", nil
}
