package presentationservice

import (
	"context"
	"errors"
	"fmt"
	commerceport "go_wp/internal/builder/commerceport"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/i18n"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/richtext"
	seoutil "go_wp/pkg/seo"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/utils/money"
)

func (s *Service) resolveTemplate(ctx context.Context, projectID, entityType, templateID string) (tpl *contenttemplatecontract.ResolvedTemplate, err error) {
	return s.resolveTemplateForEntity(ctx, projectID, entityType, "", templateID)
}

func (s *Service) resolveTemplateForEntity(ctx context.Context, projectID, entityType, entityID, templateID string) (tpl *contenttemplatecontract.ResolvedTemplate, err error) {
	return s.resolveTemplateForSite(ctx, projectID, "", entityType, contenttemplatecontract.TemplateRoleDetail, entityID, templateID)
}

func (s *Service) resolveTemplateForSite(ctx context.Context, projectID, siteID, entityType, role, entityID, templateID string) (tpl *contenttemplatecontract.ResolvedTemplate, err error) {
	explicitID := strings.TrimSpace(templateID)
	role = strings.TrimSpace(role)
	if role == "" {
		role = contenttemplatecontract.TemplateRoleDetail
	}
	sid := strings.TrimSpace(siteID)

	resolvedID := explicitID
	if s.siteTemplateBindings != nil && sid != "" {
		id, rerr := s.siteTemplateBindings.ResolveTemplateForSite(ctx, projectID, sid, entityType, role, explicitID, "")
		if rerr != nil {
			return nil, rerr
		}
		resolvedID = strings.TrimSpace(id)
	}
	if resolvedID != "" {
		if s.templateTypeMismatch(ctx, projectID, resolvedID, entityType) {
			return nil, presentationenums.Err(presentationenums.ErrTemplateTypeMismatch)
		}
		tpl, err = s.templates.ResolveTemplateByIDScoped(ctx, projectID, resolvedID)
		if err != nil {
			return nil, err
		}
		return tpl, nil
	}
	if eid := strings.TrimSpace(entityID); eid != "" {
		attrs := s.entityMatchAttributes(ctx, projectID, entityType, eid)
		tpl, err = s.templates.ResolveTemplateForAttributesScoped(ctx, projectID, entityType, role, attrs)
	} else if role == contenttemplatecontract.TemplateRoleDetail {
		tpl, err = s.templates.ResolveTemplateScoped(ctx, projectID, entityType)
	} else {
		tpl, err = s.templates.ResolveTemplateByRoleScoped(ctx, projectID, entityType, role)
	}
	if err != nil {
		return nil, err
	}
	return tpl, nil
}

func (s *Service) entityMatchAttributes(ctx context.Context, projectID, entityType, entityID string) contenttemplatecontract.MatchAttributes {
	var attrs contenttemplatecontract.MatchAttributes
	if s.registry == nil || strings.TrimSpace(entityID) == "" || !s.registry.IsValidType(entityType) {
		return attrs
	}
	buildCtx := core.WithBuildProjectID(ctx, projectID)
	resolver, err := s.registry.ResolverFor(buildCtx, entityType, entityID)
	if err != nil || resolver == nil {
		return attrs
	}
	if raw, rerr := resolver.ResolveString(entityType + ".categoryIds"); rerr == nil {
		attrs.CategoryIDs = parseAttrTokens(raw)
	} else if single, rerr := resolver.ResolveString(entityType + ".category"); rerr == nil {
		attrs.CategoryIDs = parseAttrTokens(single)
	}
	if brand, rerr := resolver.ResolveString(entityType + ".brandId"); rerr == nil {
		attrs.BrandID = strings.TrimSpace(brand)
	}
	if rawTags, rerr := resolver.ResolveString(entityType + ".tagIds"); rerr == nil {
		attrs.Tags = parseAttrTokens(rawTags)
	} else if rawTags, rerr := resolver.ResolveString(entityType + ".tags"); rerr == nil {
		attrs.Tags = parseAttrTokens(rawTags)
	}
	return attrs
}

func parseAttrTokens(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []string
		if err := json.Unmarshal([]byte(trimmed), &list); err == nil {
			return list
		}
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (s *Service) templateTypeMismatch(ctx context.Context, projectID, templateID, entityType string) bool {
	if s.templates == nil {
		return false
	}
	tpl, err := s.templates.GetScoped(ctx, projectID, templateID)
	if err != nil || tpl == nil {
		return false
	}
	return tpl.EntityType != entityType
}

func (s *Service) resolveBoundTemplate(ctx context.Context, inst *presentationmodel.InstanceEntity,
	explicitID string) (*contenttemplatecontract.ResolvedTemplate, error) {
	role := strings.TrimSpace(inst.InstanceRole)
	if role == "" {
		role = contenttemplatecontract.TemplateRoleDetail
	}
	if strings.TrimSpace(explicitID) != "" {
		return s.resolveTemplateForSite(ctx, inst.ProjectID, inst.SiteID, inst.EntityType, role, inst.EntityID, explicitID)
	}
	if id := strings.TrimSpace(inst.TemplateID); id != "" {
		tpl, err := s.templates.ResolveTemplateByIDScoped(ctx, inst.ProjectID, id)
		if err == nil && tpl.EntityType == inst.EntityType {
			return tpl, nil
		}
		logger.Scene("build").With("presentation_id", inst.ID).With("template_id", id).
			Warn("实例绑定的模板不可用，本次重建回落到该类型的默认模板")
	}
	return s.resolveTemplateForSite(ctx, inst.ProjectID, inst.SiteID, inst.EntityType, role, inst.EntityID, "")
}

func withInstanceDocument(inst *presentationmodel.InstanceEntity,
	tpl *contenttemplatecontract.ResolvedTemplate) *contenttemplatecontract.ResolvedTemplate {
	if inst != nil && len(inst.OverrideDocument) > 0 {
		override := *tpl
		override.Document = inst.OverrideDocument
		return &override
	}
	return tpl
}

func (s *Service) effectiveTemplateForSite(ctx context.Context, projectID, siteID string, tpl *contenttemplatecontract.ResolvedTemplate) (*projectcontract.SiteResp, *contenttemplatecontract.ResolvedTemplate, error) {
	site, err := pipeline.ResolveCompileSite(ctx, s.sites, projectID, siteID)
	if err != nil {
		return nil, nil, err
	}
	effective := *tpl
	effective.Document, err = pipeline.MergeAppearanceIntoDocument(tpl.Document, site.Appearance)
	if err != nil {
		return nil, nil, fmt.Errorf("合并展示站点外观: %w", err)
	}
	return site, &effective, nil
}

func (s *Service) buildArtifact(ctx context.Context, inst *presentationmodel.InstanceEntity, urlPath, lang string,
	targetLangs []string, tpl *contenttemplatecontract.ResolvedTemplate) (built builtArtifact, err error) {
	entityType, entityID, projectID := inst.EntityType, inst.EntityID, inst.ProjectID
	site, effectiveTpl, err := s.effectiveTemplateForSite(ctx, projectID, inst.SiteID, tpl)
	if err != nil {
		return built, err
	}
	docBytes := effectiveTpl.Document

	references, err := s.freezeReferences(ctx, projectID, entityType, entityID, docBytes)
	if err != nil {
		return built, err
	}
	ctx = pipeline.WithReferenceSnapshot(ctx, references)
	usage := &publish.CompileUsage{}

	diags := builder.NewDegradeCollector()

	sourceHash := publish.SHA256(docBytes)
	manifest := &publish.Manifest{
		ManifestSchemaVersion: publish.ManifestSchemaVersion, PageDocumentSchemaVersion: 1,
		SourceID: inst.ID, SourceType: publish.SourceTypePresentation,
		CanonicalPath: urlPath, Lang: lang, SourceHash: sourceHash, BuildInputHash: sourceHash,
		References: references.Clone().Unwrap(),
	}
	routeRef := l10n.EntityRef{Type: l10n.EntityPresentation, ID: inst.ID}
	html, err := s.renderHTMLForSite(ctx, site, entityType, entityID, routeRef, inst.URLPath, urlPath, projectID, lang, targetLangs, effectiveTpl, usage,
		builder.CompileModePublish, diags, manifest.FormRecorder())
	if err != nil {
		return built, err
	}

	if err := s.requireMobile(ctx, urlPath, lang, html); err != nil {
		return built, err
	}

	var slotDeps []publish.Dependency

	var collectionSources []string
	if pageDoc, perr := builder.ParsePage(docBytes); perr == nil {
		slotDeps = pipeline.StructureSlotDependencies(ctx, references, projectID, pageDoc.Settings.Structure)
		collectionSources = core.CollectionSourcesOf(pageDoc.Root)
	}

	deps := presentationDependencies(entityType, entityID, tpl.TemplateID, projectID, collectionSources, usage)
	// 逐 key 依赖：实例构建期实际取过词的 key 各写一行；没有逐 key 事实时退回整站粒度。
	rev := i18n.Revision()
	keys := usage.I18nKeyList()
	if len(keys) == 0 {
		deps = append(deps, publish.I18NDependency(rev))
	}
	for _, key := range keys {
		deps = append(deps, publish.I18nKeyDependency(key, rev))
	}
	// 内容槽位依赖：实例构建期读过的实体逐条登记（与页面构建同一口径）。
	for _, key := range usage.L10nEntityList() {
		deps = append(deps, publish.Dependency{Kind: key.Kind, Key: key.Key})
	}
	manifest.Dependencies = append(deps, slotDeps...)
	manifest.Diagnostics = builder.DiagnosticsOf(diags.Items())
	artifact, loc, err := publish.PackageArtifact(s.store, pipeline.PageGuardFunc, publish.PackageInput{
		HTML: html, Manifest: manifest, GuardDocJSON: docBytes, GuardLang: lang,
	})
	if err != nil {
		return built, err
	}
	return builtArtifact{Hash: artifact.Hash, Loc: loc, Manifest: artifact.Manifest}, nil
}

// entityPath 是实体的主语言逻辑路径；urlPath 是本语种的最终访问路径。两者分开，
// 本地化 slug 生成才不会把 accessPath 反推成逻辑路径。
type previewBlockOverrideKey struct{}

type previewBlockOverride struct {
	blockID  string
	document json.RawMessage
}

type frozenRouteMapKey struct{}

func withFrozenRouteMap(ctx context.Context, routes *publish.RouteMapSnapshot) context.Context {
	if routes == nil {
		return ctx
	}
	return context.WithValue(ctx, frozenRouteMapKey{}, routes)
}

func frozenRouteMapFromContext(ctx context.Context) (*publish.RouteMapSnapshot, bool) {
	if ctx == nil {
		return nil, false
	}
	r, ok := ctx.Value(frozenRouteMapKey{}).(*publish.RouteMapSnapshot)
	return r, ok && r != nil
}

func withPreviewBlockOverride(ctx context.Context, blockID string, document json.RawMessage) context.Context {
	blockID = strings.TrimSpace(blockID)
	if blockID == "" || len(document) == 0 {
		return ctx
	}
	return context.WithValue(ctx, previewBlockOverrideKey{}, previewBlockOverride{blockID: blockID, document: document})
}

func previewBlockOverrideFromContext(ctx context.Context) (previewBlockOverride, bool) {
	if ctx == nil {
		return previewBlockOverride{}, false
	}
	v, ok := ctx.Value(previewBlockOverrideKey{}).(previewBlockOverride)
	return v, ok && v.blockID != "" && len(v.document) > 0
}

func (s *Service) renderHTMLForSite(ctx context.Context, site *projectcontract.SiteResp, entityType, entityID string, routeRef l10n.EntityRef, entityPath, urlPath, projectID, lang string,
	targetLangs []string, tpl *contenttemplatecontract.ResolvedTemplate, usage *publish.CompileUsage,
	mode builder.CompileMode, diags *builder.DegradeCollector, forms *publish.FormRecorder) (html []byte, err error) {
	siteID := site.ID
	docBytes := tpl.Document
	page, err := builder.ParsePage(docBytes)
	if err != nil {
		return nil, err
	}
	if s.registry == nil {
		return nil, presentationenums.Err(presentationenums.ErrRegistryMissing)
	}

	if err = builder.ValidateFieldRefs(page, entityType, s.registry); err != nil {
		return nil, err
	}

	if strings.TrimSpace(lang) == "" {
		lang = s.resolveLang(ctx, projectID)
	}

	buildCtx := core.WithBuildProjectID(core.WithBuildLang(ctx, lang), projectID)
	logicalPath := strings.TrimSpace(entityPath)
	if logicalPath == "" {
		logicalPath = pipeline.LogicalPathOf(ctx, s.project, projectID, urlPath)
	}

	// 本地化 slug 以冻结路由为准：命中就用该语种的规范路径，未覆写时与规则拼接等价。
	var routes *publish.RouteMapSnapshot
	entityRef := l10n.EntityRef{Type: entityType, ID: entityID}
	// 路径槽位属于发布实例本身（本地化 slug），内容槽位属于被绑定的业务实体。
	if routeRef.Empty() {
		routeRef = entityRef
	}
	if frozenRoutes, ok := frozenRouteMapFromContext(ctx); ok {
		routes = frozenRoutes
	} else if routesReader, ok := s.l10n.(l10ncontract.RouteReader); ok && routesReader != nil && strings.TrimSpace(logicalPath) != "" {
		if langs := pipeline.EnabledLangs(ctx, s.project, projectID); len(langs) > 0 {
			own, rerr := routesReader.RoutesFor(ctx, projectID, routeRef, logicalPath, langs)
			if rerr == nil {
				// 与本页路径一起冻结全站激活路由：菜单与语言切换器要反查被引用的其他实体。
				site := s.activeRouteEntriesForSite(ctx, projectID, siteID, langs)
				if merged := publish.MergeRouteEntries(site, own); len(merged) > 0 {
					routes = publish.NewRouteMapSnapshot(merged)
				}
			}
		}
	}
	// accessPath 是本语种的最终路径（可能已带本地化 slug），从它反推逻辑路径会把
	// 主语言路径也算成本地化的那段。逻辑路径以默认语言条目为准。
	if routes != nil {
		if def := projectcontract.DefaultLocale(ctx, s.project, projectID); def != "" {
			if p, ok := routes.Path(routeRef.Type, routeRef.ID, def); ok && strings.TrimSpace(p) != "" {
				logicalPath = p
			}
		}
	}
	highlightPath := pipeline.CanonicalPathOf(routes, routeRef, lang,
		pipeline.HighlightPath(ctx, s.project, projectID, lang, logicalPath))
	if urlPath == "" {
		highlightPath = ""
	}
	resolver, err := s.registry.ResolverFor(buildCtx, entityType, entityID)
	if err != nil {
		return nil, err
	}

	fields := s.registry.FieldWhitelist(entityType)
	if err = applyEntitySEO(page, entityType, urlPath, fields, resolver); err != nil {
		return nil, err
	}
	set, err := pipeline.ComponentSet()
	if err != nil {
		return nil, err
	}

	localBlockAdapter := newBlockResolverAdapter(s.blocks, buildCtx, projectID)
	if mode == builder.CompileModePreview {
		if ov, ok := previewBlockOverrideFromContext(ctx); ok {
			if err := localBlockAdapter.preload(ov.blockID, ov.document); err != nil {
				return nil, err
			}
		}
	}
	var blockAdapter core.BlockResolver = localBlockAdapter
	var structurePort pipeline.StructureTemplatePort = s
	var frozenBlocks map[string]publish.FrozenBlock
	if mode == builder.CompileModePublish {
		buildCtx = commerceport.WithCatalogSite(buildCtx, siteID)
		frozen := pipeline.ReferenceSnapshotFromContext(ctx, projectID)
		if frozen == nil {
			frozen, err = s.freezeReferences(ctx, projectID, entityType, entityID, docBytes)
			if err != nil {
				return nil, err
			}
		}
		blockAdapter = frozen
		structurePort = frozen
		frozenBlocks = frozen.Blocks
	}

	archiveOpts := []builder.CompileOption{}
	if entityType == "product" || entityType == "article" || (tpl != nil && strings.TrimSpace(tpl.TemplateRole) == contenttemplatecontract.TemplateRoleArchive) {
		archiveOpts = append(archiveOpts, builder.WithArchiveEntity(entityType, entityID))
	}
	compileOpts := []builder.CompileOption{
		builder.WithContext(buildCtx),
		builder.WithComponentSet(set),
		builder.WithContentResolver(resolver),
		builder.WithBlockResolver(blockAdapter),

		builder.WithCompileMode(mode), builder.WithFormRecorder(forms),
		s.publishedActionOptions(ctx, projectID, lang),
	}
	if entityType == entityTypeArticle {
		compileOpts = append(compileOpts, builder.WithArticleMetadata(articleMetadata(fields, resolver)))
	}
	if diags != nil {
		compileOpts = append(compileOpts, builder.WithDegradeCollector(diags))
	}
	compileOpts = append(compileOpts, archiveOpts...)
	compileOpts = append(compileOpts, pipeline.LocaleCompileOptions(lang)...)

	var scopedPub publish.PublicationStore
	if pub, perr := s.publicationForSite(siteID); perr == nil {
		scopedPub = pub
	}
	siteOpts, serr := pipeline.SiteCompileOptions(pipeline.SiteCompilePorts{
		Project: s.project, Navigation: s.navigation, MediaProbe: s.mediaProbe, MediaBatchProbe: s.mediaBatchProbe, Translator: s.translator,
		RoutePublished: func(accessPath string) bool {
			if scopedPub == nil {
				return false
			}
			state, ierr := scopedPub.Inspect(accessPath)
			return ierr == nil && state != nil && state.Kind != "none"
		},
	}, pipeline.SiteCompileParams{
		Site: site,
		Ctx:  ctx, ProjectID: projectID, Lang: lang,
		LogicalPath: logicalPath, CurrentPath: highlightPath,
		TargetLangs: targetLangs,
		Routes:      routes,
		L10nEntity:  routeRef,
	})
	if serr != nil {
		return nil, serr
	}
	compileOpts = append(compileOpts, siteOpts...)
	if page.Settings.Theme != nil {
		compileOpts = append(compileOpts, builder.WithThemeSettings(page.Settings.Theme))
	}
	compileOpts = append(compileOpts, pipeline.ClientAssetOptions()...)

	if usage != nil {
		compileOpts = append(compileOpts, builder.WithUsageRecorder(pipeline.NewActionUsage(usage)))
	}

	slotRes, slotErr := pipeline.BuildStructureSlots(ctx, pipeline.StructureSlotInput{
		Port: structurePort, ProjectID: projectID, Structure: page.Settings.Structure,
		HeaderOverride: page.Settings.StructureOverride,
		Inner:          blockAdapter, Mode: mode, Diagnostics: diags,
	})
	if slotErr != nil {

		return nil, slotErr
	}
	slotList, slotResolver := slotRes.Slots, slotRes.Resolver
	if s.l10n != nil {
		refs := []l10n.EntityRef{{Type: entityType, ID: entityID}}
		// 引用块的内联文本也走 l10n 槽位，快照覆盖递归引用的全部块实体。
		if len(frozenBlocks) > 0 {
			ids := make([]string, 0, len(frozenBlocks))
			for id := range frozenBlocks {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				refs = append(refs, l10n.EntityRef{Type: l10n.EntityBlock, ID: id})
			}
		}
		snap, lerr := s.l10n.SnapshotFor(ctx, projectID, refs, []string{lang})
		if lerr != nil {
			return nil, lerr
		}
		if snap != nil {
			compileOpts = append(compileOpts, builder.WithL10nSnapshot(snap))
		}
	}

	if s.collection != nil || s.productDS != nil {
		compileOpts = append(compileOpts, builder.WithCollectionResolver(pipeline.NewCollectionMux(s.collection, s.productDS)))
	}

	if s.productDS != nil {
		compileOpts = append(compileOpts, builder.WithRenderAttachment(func(ctx *core.RenderContext) { commerceport.SetProduct(ctx, s.productDS) }))
		// 商品展示口径（目录模式 / 新品标）是可选能力：数据源不实现时保持零值（旧行为）。
		if provider, ok := s.productDS.(commerceport.CommerceSettingsProvider); ok && provider != nil {
			if commerce, cerr := provider.CommerceSettings(ctx, projectID); cerr == nil {
				compileOpts = append(compileOpts, builder.WithRenderAttachment(func(ctx *core.RenderContext) { commerceport.SetCommerce(ctx, commerce) }))
			}
		}
	}
	if s.registry != nil {
		compileOpts = append(compileOpts, builder.WithEntitySourceRegistry(s.registry))
	}

	if s.checkoutCountries != nil {
		if countries := s.checkoutCountries(ctx, lang); len(countries) > 0 {
			compileOpts = append(compileOpts, builder.WithRenderAttachment(func(ctx *core.RenderContext) { commerceport.SetCheckoutCountries(ctx, countries) }))
		}
	}
	compileOpts = append(compileOpts, pipeline.AnalyticsCompileOptions(ctx, s.project, projectID)...)
	if len(slotList) > 0 {
		compileOpts = append(compileOpts, builder.WithBlockResolver(slotResolver))
		compileOpts = append(compileOpts, builder.WithStructureSlots(slotList...))
	}
	compiled, err := builder.Compile(page, compileOpts...)
	if err != nil {
		return nil, err
	}
	doc, err := pipeline.RenderCompiledDocument(compiled, mode)
	if err != nil {
		return nil, err
	}
	return []byte(doc), nil
}

func (s *Service) activate(inst *presentationmodel.InstanceEntity, urlPath string, built builtArtifact) error {
	pub, perr := s.publicationForSite(inst.SiteID)
	if perr != nil {
		return fmt.Errorf("解析站点发布空间失败: %w", perr)
	}
	if err := s.withPath(inst.SiteID+":"+urlPath, func() error {
		if disabled, derr := s.m.IsPublishTargetDisabled(context.Background(), inst.ProjectID, inst.SiteID, inst.EntityType, inst.EntityID); derr != nil {
			return fmt.Errorf("切换访问面前校验站点投放状态失败: %w", derr)
		} else if disabled {
			return errPublishTargetDisabled
		}
		if _, err := s.inspectOwnedPathForSite(inst.SiteID, inst.ProjectID, inst.ID, urlPath); err != nil {
			return err
		}
		return pub.Activate(urlPath, built.Loc)
	}); err != nil {
		return fmt.Errorf("激活 %s 失败: %w", urlPath, err)
	}
	return nil
}

func presentationDependencies(entityType, entityID, templateID, projectID string,
	collectionSources []string, usage *publish.CompileUsage) []publish.Dependency {
	dep := publish.DirectContentKey(entityType, entityID)
	out := []publish.Dependency{{Kind: dep.Kind, Key: dep.Key}}
	out = append(out, publish.ActionTargetDependencies(usage)...)

	for _, src := range collectionSources {
		if src = strings.TrimSpace(src); src == "" {
			continue
		}
		out = append(out, publish.Dependency{
			Kind: publish.DepKindContentCollection,
			Key:  "collection:" + src,
		})
	}
	if strings.TrimSpace(templateID) != "" {
		out = append(out, publish.Dependency{
			Kind: publish.DepKindContentTemplate,
			Key:  "content_template:" + templateID,
		})
	}
	if pid := strings.TrimSpace(projectID); pid != "" {
		for _, kind := range usage.MenuList() {
			k := publish.MenuKey(pid, kind)
			out = append(out, publish.Dependency{Kind: k.Kind, Key: k.Key})
		}

		for _, navID := range usage.NavigationList() {
			k := publish.NavigationKey(navID)
			out = append(out, publish.Dependency{Kind: k.Kind, Key: k.Key})
		}

		for _, blockID := range usage.BlockList() {
			k := publish.BlockKey(blockID)
			out = append(out, publish.Dependency{Kind: k.Kind, Key: k.Key})
		}
	}
	return out
}

func (s *Service) resolveLang(ctx context.Context, projectID string) string {
	if s.project == nil || strings.TrimSpace(projectID) == "" {
		return ""
	}
	lang, err := s.project.DefaultLocale(ctx, projectID)
	if err != nil {
		logger.Scene("build").With("project_id", projectID).
			Warn("构建语言解析失败，本次构建按原文输出: " + err.Error())
		return ""
	}
	return strings.TrimSpace(lang)
}

func (s *Service) resolveProjectID(ctx context.Context, explicit string) (string, error) {
	missingErr := presentationenums.Err(presentationenums.ErrProjectRequired)
	if s == nil {
		return "", missingErr
	}
	return projectcontract.Resolve(ctx, s.project, explicit, missingErr)
}

func seoCanonicalPath(path string) string {
	return seoutil.CanonicalPublicPath(path)
}

const (
	seoTitleLimitBytes       = 200
	seoDescriptionLimitBytes = 500
)

const (
	entityTypeArticle = "article"
	entityTypeProduct = "product"
)

var (
	seoTitleCandidates       = []string{"seoTitle", "title", "name"}
	seoDescriptionCandidates = []string{"seoDescription", "excerpt", "description"}
)

func schemaTypeOf(entityType string) string {
	switch entityType {
	case entityTypeArticle:
		return entityTypeArticle
	case entityTypeProduct:
		return entityTypeProduct
	}
	return ""
}

var entityImageCandidates = map[string][]string{
	entityTypeArticle: {"featuredImage"},
	entityTypeProduct: {"defaultImage", "images"},
}

func pickEntityImage(entityType string, writable []string, resolver core.ContentResolver) string {
	if resolver == nil {
		return ""
	}
	for _, field := range entityImageCandidates[entityType] {
		if !fieldWritable(writable, field) {
			continue
		}
		v, err := resolver.ResolveString(entityType + "." + field)
		if err != nil {
			continue
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "[") {
			var list []string
			if jerr := json.Unmarshal([]byte(v), &list); jerr == nil && len(list) > 0 {
				v = strings.TrimSpace(list[0])
			}
		}
		if v != "" {
			return v
		}
	}
	return ""
}

func applyEntitySEO(page *builder.Page, entityType, urlPath string,
	writable []string, resolver core.ContentResolver) error {
	title, err := pickSEOField(entityType, writable, resolver, seoTitleCandidates, seoPlainText)
	if err != nil {
		return err
	}
	description, err := pickSEOField(entityType, writable, resolver, seoDescriptionCandidates, seoDescriptionText)
	if err != nil {
		return err
	}

	if title != "" {
		page.Settings.SEO.Title = clampSEOField(entityType, "seoTitle", title, seoTitleLimitBytes)
	}
	if description != "" {
		page.Settings.SEO.Description = clampSEOField(entityType, "seoDescription", description, seoDescriptionLimitBytes)
	}
	if st := schemaTypeOf(entityType); st != "" {
		page.Settings.SEO.SchemaType = st
	}
	if entityType == entityTypeProduct {
		// 商品实例只采用本次实体报价，缺失时也要清除模板中的旧报价。
		page.Settings.SEO.ProductOffer, err = productOfferLD(writable, resolver)
		if err != nil {
			return err
		}
	}

	if img := pickEntityImage(entityType, writable, resolver); img != "" {

		page.Settings.SEO.OGImage = upload.StorageURL(img)
	}

	if path := strings.TrimSpace(urlPath); path != "" {
		page.Settings.SEO.Canonical = seoCanonicalPath(path)
	}
	return nil
}

func articleMetadata(fields []string, resolver core.ContentResolver) source.ArticleMetadata {
	provider, ok := resolver.(source.ArticleMetadataProvider)
	if !ok {
		return source.ArticleMetadata{}
	}
	meta := provider.ArticleMetadata()
	if !fieldWritable(fields, "author") {
		meta.Author = ""
	}
	if !fieldWritable(fields, "publishedAt") {
		meta.PublishedAt = ""
	}
	if !fieldWritable(fields, "updatedAt") {
		meta.UpdatedAt = ""
	}
	return meta
}

func productOfferLD(writable []string, resolver core.ContentResolver) (*builder.ProductOfferLD, error) {
	read := func(field string) (string, error) {
		return pickSEOField(entityTypeProduct, writable, resolver, []string{field}, strings.TrimSpace)
	}
	price, err := read("price")
	if err != nil || price == "" {
		return nil, err
	}
	cents, ok := money.ParseYuanToCents(price)
	if !ok {
		return nil, fmt.Errorf("商品报价 product.price 无效")
	}
	// 展示规格没有站点可售事实，不能由规格存在或启用推断 availability。
	offer := &builder.ProductOfferLD{Price: price, PriceCurrency: i18n.GetDefaultCurrency()}
	if fieldWritable(writable, "sku") {
		variants, err := read("variants")
		if err != nil {
			return nil, err
		}
		if variants != "" {
			offer.SKU, err = offerVariantSKU(variants, cents)
			if err != nil {
				return nil, err
			}
		}
	}
	count, err := read("ratingCount")
	if err != nil {
		return nil, err
	}
	if count == "" {
		return offer, nil
	}
	n, err := strconv.Atoi(count)
	if err != nil {
		return nil, fmt.Errorf("解析 product.ratingCount: %w", err)
	}
	if n <= 0 {
		return offer, nil
	}
	rating, err := read("rating")
	if err != nil {
		return nil, err
	}
	if rating != "" {
		value, err := strconv.ParseFloat(rating, 64)
		if err != nil {
			return nil, fmt.Errorf("解析 product.rating: %w", err)
		}
		if value > 0 && value <= 5 {
			offer.RatingCount, offer.RatingValue = n, value
		}
	}
	return offer, nil
}

// product.sku 是首个规格，product.price 是已启用规格的最低价。只有报价能唯一确定规格时才附带 SKU。
func offerVariantSKU(raw string, cents int64) (string, error) {
	var variants []struct {
		SKU     string `json:"sku"`
		Price   string `json:"price"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.Unmarshal([]byte(raw), &variants); err != nil {
		return "", fmt.Errorf("解析 product.variants: %w", err)
	}
	var sku string
	matched := false
	for _, v := range variants {
		if !v.Enabled {
			continue
		}
		price, ok := money.ParseYuanToCents(v.Price)
		if !ok {
			return "", fmt.Errorf("商品规格报价 product.variants.price 无效")
		}
		if price != cents {
			continue
		}
		if matched {
			return "", nil
		}
		matched, sku = true, strings.TrimSpace(v.SKU)
	}
	return sku, nil
}

func clampSEOField(entityType, field, value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	cut := value[:limit]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	logger.Scene("build").
		With("entityType", entityType).
		With("field", field).
		With("limitBytes", limit).
		With("actualBytes", len(value)).
		Warn("实体 SEO 字段超过页面设置上限，已按上限截断")
	return strings.TrimSpace(cut)
}

func pickSEOField(entityType string, writable []string, resolver core.ContentResolver,
	candidates []string, normalize func(string) string) (string, error) {
	for _, name := range candidates {
		if !fieldWritable(writable, name) {
			continue
		}
		raw, err := resolver.ResolveString(entityType + "." + name)
		if err != nil {

			return "", fmt.Errorf("读取实体 SEO 字段 %s.%s 失败: %w", entityType, name, err)
		}
		if v := normalize(raw); v != "" {
			return v, nil
		}
	}
	return "", nil
}

func fieldWritable(writable []string, name string) bool {
	for _, f := range writable {
		if f == name {
			return true
		}
	}
	return false
}

var blockBoundaryRe = regexp.MustCompile(`(?i)</(p|div|li|h[1-6]|tr|td|th|blockquote|summary|details|thead|tbody|tfoot|caption|dt|dd)>|<br\s*/?>`)

func seoPlainText(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || !richtext.HasRichMarkup(v) {
		return v
	}
	v = blockBoundaryRe.ReplaceAllString(v, " ")
	return strings.TrimSpace(richtext.StripRichTags(v))
}

func seoDescriptionText(v string) string {
	return strings.Join(strings.Fields(seoPlainText(v)), " ")
}

type langBuildResult struct {
	lang        string
	accessPath  string
	built       builtArtifact
	artifactID  string
	pathPending bool
}

func (s *Service) instanceLogicalPath(ctx context.Context, inst *presentationmodel.InstanceEntity) string {
	return pipeline.LogicalPathOf(ctx, s.project, inst.ProjectID, inst.URLPath)
}

func (s *Service) normalizeLogicalPath(ctx context.Context, projectID, raw string) (string, error) {
	normalized, err := publish.NormalizeURL(raw)
	if err != nil {
		return "", err
	}
	return pipeline.LogicalPathOf(ctx, s.project, projectID, normalized), nil
}

func (s *Service) ensureLogicalPathFreeForSite(ctx context.Context, projectID, siteID, logicalPath, excludeInstanceID string) error {
	entries, err := pipeline.SiteRouteEntries(ctx, s.project, projectID, logicalPath)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := s.ensurePathFreeForSite(ctx, projectID, siteID, e.Path, excludeInstanceID); err != nil {
			return err
		}
	}

	if existing, err := s.m.FindInstanceBySitePath(ctx, projectID, siteID, logicalPath); err == nil && existing.ID != excludeInstanceID {
		logger.Scene("build").With("url", logicalPath).With("siteId", siteID).Warn("详情页逻辑路径预检被拒绝：已被本站其他展示实例占用")
		return presentationenums.Err(presentationenums.ErrPathOccupied)
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return nil
}

func (s *Service) ensureLogicalPathFree(ctx context.Context, projectID, logicalPath, excludeInstanceID string) error {
	entries, err := pipeline.SiteRouteEntries(ctx, s.project, projectID, logicalPath)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := s.ensurePathFree(ctx, projectID, e.Path, excludeInstanceID); err != nil {
			return err
		}
	}

	if _, err := s.m.FindInstanceByPath(ctx, projectID, logicalPath, excludeInstanceID); err == nil {
		logger.Scene("build").With("url", logicalPath).Warn("详情页逻辑路径预检被拒绝：已被其他展示实例占用")
		return presentationenums.Err(presentationenums.ErrPathOccupied)
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return nil
}

func (s *Service) publishLangsOf(ctx context.Context, projectID string) ([]string, error) {
	return pipeline.ResolveSiteLangs(ctx, s.project, projectID, pipeline.LangFallbackForbidden)
}

func (s *Service) publishAllLangs(ctx context.Context, inst *presentationmodel.InstanceEntity,
	intent publishIntent) (primaryArtifactID string, err error) {

	metrics := publishSessionMetrics{startedAt: time.Now()}

	var frozenLangs []string

	defer func() {
		s.logPublishSession(inst, metrics, err)
		s.recordPublishAttempt(ctx, inst, intent, frozenLangs, metrics.attempts, primaryArtifactID, err, metrics.total())
	}()

	var moved error
	for attempt := 1; attempt <= publishAttempts; attempt++ {
		metrics.attempts = attempt
		frozen, freezeTiming, ferr := s.freezePublish(ctx, inst, intent)
		metrics.lockWaitFreeze += freezeTiming.lockWait
		metrics.freeze += freezeTiming.work
		if ferr != nil {
			return "", ferr
		}
		metrics.langs = len(frozen.langs)
		frozenLangs = frozen.langs

		results, compileWork, cerr := s.compileLangs(ctx, inst, frozen)
		metrics.compile += compileWork
		if cerr != nil {
			return "", cerr
		}

		var commitTiming phaseTiming
		// 地址迁移有独立的旧路径处置回执，不能按普通重建丢掉重定向计划。
		if inst.EntityType == entityTypeProduct && len(intent.oldPaths) == 0 && !frozen.inputPersisted && frozen.pendingInputPath == "" {
			start := time.Now()
			create := intent.trigger == presentationmodel.PublishTriggerCreate
			moved = s.commitDetailBatch(ctx, inst.ProjectID, []detailBuild{{inst, create, frozen, results}})
			commitTiming.work = time.Since(start)
			if moved == nil {
				primaryArtifactID = derefString(inst.ActiveArtifactID)
			} else if create {
				return "", moved
			}
		} else {
			primaryArtifactID, commitTiming, moved = s.commitPublish(ctx, inst, frozen, results, intent.oldPaths)
		}
		metrics.lockWaitCommit += commitTiming.lockWait
		metrics.commit += commitTiming.work
		if moved == nil {
			return primaryArtifactID, nil
		}

		if !errors.Is(moved, errPublishStateMoved) && !errors.Is(moved, errInputVersionMoved) {
			return "", moved
		}

		logger.Scene("build").With("instanceId", inst.ID).With("attempt", attempt).
			With("reason", moved.Error()).
			Warn("发布会话的实例状态或编译输入已被推进，丢弃本次编译结果并重新冻结: " + moved.Error())
	}
	return "", fmt.Errorf("发布会话连续 %d 次被并发的发布批次推进实例状态，本次中止: %w", publishAttempts, moved)
}

func (s *Service) markBatchUnconverged(ctx context.Context, inst *presentationmodel.InstanceEntity, cause error) {
	inst.Stale = true
	if _, err := s.m.MarkStale(ctx, inst.ProjectID, []string{inst.ID}, time.Now().UTC()); err != nil {
		logger.Scene("build").With("instanceId", inst.ID).Error(err, "标记实例待重建失败")
	}
	logger.Scene("build").With("instanceId", inst.ID).
		Error(cause, "多语言发布批次未收敛（实例已标记待重建）")
}

func (s *Service) publishedArtifactsByLang(ctx context.Context, instanceID string) map[string]string {
	out := map[string]string{}
	pubs, err := s.m.ListPublications(ctx, instanceID)
	if err != nil {
		return out
	}
	for _, pub := range pubs {
		if pub.ArtifactID != nil {
			out[pub.Lang] = *pub.ArtifactID
		}
	}
	return out
}

func (s *Service) publishedReceiptIDsByLang(ctx context.Context, instanceID string,
	results []langBuildResult) map[string]string {
	out := make(map[string]string, len(results))
	for i := range results {
		lang := strings.TrimSpace(results[i].lang)
		if lang == "" {
			continue
		}
		id, err := s.m.PublishedReceiptID(ctx, instanceID, lang)
		if err != nil {

			logger.Scene("publication").With("instanceId", instanceID).With("lang", lang).
				Warn("读取语言账本成功回执身份失败，本次按未知上送")
			continue
		}
		out[lang] = strings.TrimSpace(id)
	}
	return out
}

func (s *Service) persistMultiLangArtifactsTx(ctx context.Context, tx *gorm.DB, inst *presentationmodel.InstanceEntity,
	tpl *contenttemplatecontract.ResolvedTemplate, results []langBuildResult, now time.Time,
	logicalPath, defaultLang string, mode *instanceModePending) (primaryArtifactID, snapID string, err error) {
	snapID = uuid.NewString()
	snap := &presentationmodel.SnapshotEntity{
		ID: snapID, PresentationInstanceID: inst.ID,
		SourceTemplateVersionID: tpl.VersionID, SourceEntityRevisionID: inst.EntityID,
		Document: tpl.Document, CreatedAt: now,
	}

	if cerr := s.m.CreateSnapshotTx(tx, snap); cerr != nil {
		return "", "", cerr
	}

	if mode != nil {
		if uerr := s.m.UpdateInstanceModeTx(tx, inst.ProjectID, inst.ID, mode.renderMode, mode.document, now, mode.expectedVersion); uerr != nil {
			if errors.Is(uerr, presentationmodel.ErrDraftVersionConflict) {
				return "", "", presentationenums.DraftVersionConflict()
			}
			return "", "", uerr
		}
		inst.DraftVersion = mode.expectedVersion + 1
		inst.RenderMode = mode.renderMode
		if mode.renderMode == presentationmodel.RenderModeDocument {
			inst.OverrideDocument = mode.document
		} else {
			inst.OverrideDocument = nil
		}
	}
	if inst.TemplateID != tpl.TemplateID {

		if uerr := s.m.RecordBatchTemplateTx(tx, inst.ProjectID, inst.ID, tpl.TemplateID, now); uerr != nil {
			return "", "", uerr
		}
		inst.TemplateID = tpl.TemplateID

		if mode == nil && (presentationmodel.IsDocumentMode(inst.RenderMode) || len(inst.OverrideDocument) > 0) {
			if cerr := s.m.ClearInstanceModeTx(tx, inst.ProjectID, inst.ID, now); cerr != nil {
				return "", "", cerr
			}
			inst.RenderMode = presentationmodel.RenderModeTemplate
			inst.OverrideDocument = nil
		}
	}
	if logicalPath != "" && inst.URLPath != logicalPath {
		if uerr := s.m.RecordBatchURLTx(tx, inst.ProjectID, inst.ID, logicalPath, now); uerr != nil {
			return "", "", uerr
		}
		inst.URLPath = logicalPath
	}
	version, verr := s.m.NextArtifactVersionTx(tx, inst.ID)
	if verr != nil {
		return "", "", verr
	}
	for i := range results {
		b := &results[i]
		presetID := b.artifactID
		aid, aerr := s.recordArtifactTx(ctx, tx, inst, snapID, b.built, b.lang, version, presetID, now)
		if aerr != nil {
			return "", "", aerr
		}

		if presetID != "" && aid != presetID {
			return "", "", fmt.Errorf("产物身份与登记的发布回执不一致（账本 %s / 回执 %s）: %w",
				aid, presetID, presentationenums.Err(presentationenums.ErrBuildFailed))
		}
		b.artifactID = aid
		if b.lang == defaultLang {
			primaryArtifactID = aid
		}
	}
	if primaryArtifactID == "" && len(results) > 0 {
		primaryArtifactID = results[0].artifactID
	}

	if len(results) > 0 {
		deps := results[0].built.Manifest.Dependencies
		if derr := s.persistDependenciesTx(tx, inst.ID, primaryArtifactID, deps, now); derr != nil {
			return "", "", derr
		}
	}
	return primaryArtifactID, snapID, nil
}

// activeRouteEntriesForSite 把指定站点（siteID 为空时为本工程）全部激活路由转成冻结条目。
// 读失败按「只冻结本实体」处理并在编译诊断里体现，不阻断发布。
func (s *Service) activeRouteEntriesForSite(ctx context.Context, projectID, siteID string, langs []string) []publish.RouteEntry {
	if s == nil || s.routes == nil || strings.TrimSpace(projectID) == "" || len(langs) == 0 {
		return nil
	}
	var (
		active []pubcontract.ActiveRoute
		err    error
	)
	if sid := strings.TrimSpace(siteID); sid != "" {
		active, err = s.routes.ListActiveRoutesBySite(ctx, projectID, sid)
	} else {
		active, err = s.routes.ListActiveRoutes(ctx, projectID)
	}
	if err != nil {
		return nil
	}
	return pipeline.RouteEntriesOfActive(pipeline.LangURLRuleForProject(ctx, s.project, projectID), langs, active)
}
