package pageservice

import (
	"context"
	"errors"
	"fmt"
	commerceport "go_wp/internal/builder/commerceport"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"sort"
	"strings"

	"go_wp/internal/builder/publish"
	blockcontract "go_wp/internal/module/block/contract"
	mediacontract "go_wp/internal/module/media/contract"
	pagecontract "go_wp/internal/module/page/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
)

// 页面编译：发布构建编译、预览编译与编译选项装配。
func (s *Service) assembleCompile(ctx context.Context, in publish.BuildInput) ([]byte, error) {
	return s.renderPublishInput(ctx, in, true)
}

// 手动体检沿用正式页面编译选项，不能把未保存的媒体引用写回页面。
func (s *Service) renderPublishInput(ctx context.Context, in publish.BuildInput, syncReferences bool) ([]byte, error) {
	projectID, siteID, currentPath, err := s.pageContextOfWithDefault(ctx, in.PageID, in.Lang, planDefaultLang(in.Plan))
	if err != nil {
		return nil, err
	}
	site, err := pipeline.ResolveCompileSite(ctx, s.sites, projectID, siteID)
	if err != nil {
		return nil, err
	}
	in.DocJSON, err = pipeline.MergeAppearanceIntoDocument(in.DocJSON, site.Appearance)
	if err != nil {
		return nil, fmt.Errorf("合并发布站点外观: %w", err)
	}
	page, err := builder.ParsePage(in.DocJSON)
	if err != nil {
		logger.Scene("build").With("err", err).Warn("页面文档解析失败，回退默认编译")
		return pipeline.DefaultCompile(ctx, in)
	}

	// 发布内核只收中立诊断；collector 是构建器侧的实现，在应用适配层持有。
	diags := builder.NewDegradeCollector()
	html, err := s.compileDocument(ctx, page, projectID, site, currentPath, in.PageID, in.Lang, in.Usage, true,
		builder.CompileModePublish, diags, in.Plan,
		builder.WithFormRecorder(in.Forms), s.buildActionOptions(ctx, projectID, in.Lang, in.PageID, in.Path))
	if err != nil {
		if errors.Is(err, errCompileFailed) {
			logger.Scene("build").Error(err, "页面编译失败")
		}
		return nil, err
	}
	in.Diagnostics.Replace(builder.DiagnosticsOf(diags.Items()))
	if syncReferences {
		s.syncMediaRefs(ctx, in.PageID, currentPath, html)
	}
	return html, nil
}

func (s *Service) syncMediaRefs(ctx context.Context, pageID, pagePath string, html []byte) {
	if s.media == nil || strings.TrimSpace(pageID) == "" || len(html) == 0 {
		return
	}
	if _, err := s.media.SyncReferencesFromHTML(ctx, "page", pageID, pagePath, string(html)); err != nil {
		logger.Scene("build").With("page_id", pageID).Warn("媒体引用缓存同步失败（已降级，不阻断构建）")
	}
}

func (s *Service) compileDocument(ctx context.Context, page *builder.Page, projectID string, site *projectcontract.SiteResp, currentPath, pageID, lang string, usage core.UsageRecorder, withPublishScope bool, mode builder.CompileMode, diags *builder.DegradeCollector, plan *publish.PublicationPlan, extra ...builder.CompileOption) ([]byte, error) {

	set, err := pipeline.ComponentSet()
	if err != nil {
		return nil, err
	}
	var resolver core.BlockResolver = newBlockResolverAdapter(s, ctx, projectID)
	structurePort := s.structureTemplates
	if mode == builder.CompileModePublish {
		frozen := pipeline.ReferenceSnapshotFromContext(ctx, projectID)
		if plan != nil && plan.References != nil {
			frozen = pipeline.WrapReferenceSnapshot(plan.References.Clone())
		}
		if frozen == nil {
			raw, marshalErr := json.Marshal(page)
			if marshalErr != nil {
				return nil, marshalErr
			}
			frozen, err = s.freezeReferences(ctx, projectID, raw)
			if err != nil {
				return nil, err
			}
		}
		if frozen.ProjectID != projectID {
			return nil, fmt.Errorf("冻结区块工程不匹配")
		}
		resolver = frozen
		structurePort = frozen
		// URL 变更等没有预存引用计划的编译也必须归档实际使用的工程及冻结输入。
		if plan == nil {
			plan = &publish.PublicationPlan{}
		}
		frozenPlan := *plan
		frozenPlan.References = frozen.Unwrap()
		plan = &frozenPlan
	}

	opts := []builder.CompileOption{
		builder.WithContext(ctx), builder.WithBlockResolver(resolver), builder.WithComponentSet(set),
		builder.WithCompileMode(mode),
		s.publishedActionOptions(ctx, projectID, lang),
	}
	if diags != nil {
		opts = append(opts, builder.WithDegradeCollector(diags))
	}
	opts = append(opts, pipeline.LocaleCompileOptions(lang)...)
	opts = append(opts, pipeline.ClientAssetOptions()...)
	if s.content != nil || s.productDS != nil {
		opts = append(opts, builder.WithCollectionResolver(pipeline.NewCollectionMux(s.content, s.productDS)))
	}

	if s.productDS != nil {
		opts = append(opts, builder.WithRenderAttachment(func(ctx *core.RenderContext) { commerceport.SetProduct(ctx, s.productDS) }))
	}
	if s.entities != nil {
		opts = append(opts, builder.WithEntitySourceRegistry(s.entities))
	}

	if s.checkoutCountries != nil {
		if countries := s.checkoutCountries(ctx, lang); len(countries) > 0 {
			opts = append(opts, builder.WithRenderAttachment(func(ctx *core.RenderContext) { commerceport.SetCheckoutCountries(ctx, countries) }))
		}
	}

	var mediaProbe func(context.Context, string) []mediacontract.VariantRef
	var mediaBatchProbe mediacontract.ImageBatchProbe
	if s.media != nil {
		mediaProbe = s.media.ProbeImageVariants
		mediaBatchProbe = s.media.ProbeImageVariantsBatch
	}
	var scopedPub publish.PublicationStore
	if withPublishScope {
		if pub, perr := s.publicationForSite(site.ID); perr == nil {
			scopedPub = pub
		}
	}
	if mode == builder.CompileModePublish {
		opts = append(opts, builder.WithContext(commerceport.WithCatalogSite(ctx, site.ID)))
	}
	siteOpts, serr := pipeline.SiteCompileOptions(pipeline.SiteCompilePorts{
		Project: s.project, Navigation: s.navigation, MediaProbe: mediaProbe, MediaBatchProbe: mediaBatchProbe, Translator: s.translator,

		RoutePublished: publishScope(withPublishScope, func(accessPath string) bool {
			if scopedPub == nil {
				return false
			}
			state, ierr := scopedPub.Inspect(accessPath)
			return ierr == nil && state != nil && state.Kind != "none"
		}),
	}, pipeline.SiteCompileParams{
		Site: site,
		Ctx:  ctx, ProjectID: projectID, Lang: lang, LogicalPath: currentPath,
		CurrentPath: pipeline.CanonicalPath(plan, l10n.EntityRef{Type: l10n.EntityPage, ID: pageID}, lang,
			pipeline.HighlightPathWithDefault(ctx, s.project, projectID, compileDefaultLang(ctx, s.project, projectID, plan), lang, currentPath)),
		Plan:        plan,
		TargetLangs: targetLangsFromContext(ctx),
		L10nEntity:  l10n.EntityRef{Type: l10n.EntityPage, ID: pageID},
	})
	if serr != nil {
		return nil, fmt.Errorf("%w: %v", errCompileFailed, serr)
	}
	opts = append(opts, siteOpts...)

	if page.Settings.Theme != nil {
		opts = append(opts, builder.WithThemeSettings(page.Settings.Theme))
	}

	slotRes, slotErr := pipeline.BuildStructureSlots(ctx, pipeline.StructureSlotInput{
		Port: structurePort, ProjectID: projectID, Structure: page.Settings.Structure,
		HeaderOverride: page.Settings.StructureOverride,
		Inner:          resolver, Mode: mode, Diagnostics: diags,
	})
	if slotErr != nil {

		return nil, fmt.Errorf("%w: %v", errCompileFailed, slotErr)
	}
	slotList, slotResolver := slotRes.Slots, slotRes.Resolver

	plan, lerr := s.withL10nPlan(ctx, projectID, pageID, lang, plan)
	if lerr != nil {
		return nil, lerr
	}
	if plan != nil && plan.L10n != nil {
		opts = append(opts, builder.WithL10nSnapshot(plan.L10n))
	}
	if provider, ok := s.productDS.(commerceport.CommerceSettingsProvider); ok && provider != nil {
		if commerce, cerr := provider.CommerceSettings(ctx, projectID); cerr == nil {
			opts = append(opts, builder.WithRenderAttachment(func(ctx *core.RenderContext) { commerceport.SetCommerce(ctx, commerce) }))
		}
	}
	opts = append(opts, pipeline.AnalyticsCompileOptions(ctx, s.project, projectID)...)
	if len(slotList) > 0 {

		opts = append(opts, builder.WithBlockResolver(slotResolver))
		opts = append(opts, builder.WithStructureSlots(slotList...))
	}

	if usage != nil {
		opts = append(opts, builder.WithUsageRecorder(pipeline.NewActionUsage(usage)))
	}

	opts = append(opts, extra...)
	compiled, err := builder.Compile(page, opts...)
	if err != nil {

		if isPageValidationFailure(err) {
			logMode := "preview"
			if mode == builder.CompileModePublish {
				logMode = "publish"
			}
			logPageDiagnostics(ctx, page, pageID, lang, logMode)
		}
		if verr := previewValidationProblem(page); verr != nil {
			return nil, fmt.Errorf("%w: %w", errCompileFailed,
				pagecontract.NewPreviewProblem(verr.Error(), errCompileFailed))
		}
		return nil, fmt.Errorf("%w: %w", errCompileFailed, err)
	}

	doc, err := pipeline.RenderCompiledDocument(compiled, mode)
	if err != nil {
		return nil, err
	}
	return []byte(doc), nil
}

type blockResolverAdapter struct {
	s *Service

	projectID string
	ctx       context.Context
	cache     map[string]*builder.Page
	errs      map[string]error
}

func newBlockResolverAdapter(s *Service, ctx context.Context, projectID string) *blockResolverAdapter {
	return &blockResolverAdapter{
		s: s, ctx: ctx, projectID: projectID,
		cache: map[string]*builder.Page{}, errs: map[string]error{},
	}
}

func (a *blockResolverAdapter) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	page, err := a.blockPage(blockID)
	if err != nil {
		return nil, err
	}
	return page.Root, nil
}

func (a *blockResolverAdapter) blockPage(blockID string) (*builder.Page, error) {
	if a.cache != nil {
		if page, ok := a.cache[blockID]; ok {
			return page, nil
		}
	}
	if a.errs != nil {
		if err, ok := a.errs[blockID]; ok {
			return nil, err
		}
	}
	fail := func(err error) (*builder.Page, error) {
		if a.errs != nil {
			a.errs[blockID] = err
		}
		return nil, err
	}
	if a.s == nil || a.s.blocks == nil {
		return fail(fmt.Errorf("全局块 %s 不可用", blockID))
	}
	block, err := a.s.blocks.Detail(a.ctx, &blockcontract.DetailReq{ProjectID: a.projectID, ID: blockID})
	if err != nil || block == nil {
		return fail(fmt.Errorf("全局块 %s 不可用", blockID))
	}
	if block.ReuseMode == "template" {
		return fail(fmt.Errorf("全局块 %s 为一次性复制片段，不能被引用展开", blockID))
	}
	page, err := builder.ParsePage(block.Document)
	if err != nil {
		return fail(err)
	}
	if a.cache != nil {
		a.cache[blockID] = page
	}
	return page, nil
}

// withL10nPlan 冻结本次编译使用的译文快照；发布计划已带快照时直接复用。
func (s *Service) withL10nPlan(ctx context.Context, projectID, pageID, lang string, plan *publish.PublicationPlan) (*publish.PublicationPlan, error) {
	if s == nil || s.l10n == nil {
		return plan, nil
	}
	if plan != nil && plan.L10n != nil {
		return plan, nil
	}
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(pageID) == "" || strings.TrimSpace(lang) == "" {
		return plan, nil
	}
	refs := []l10n.EntityRef{{Type: l10n.EntityPage, ID: pageID}}
	// 引用块的内联文本也走 l10n 槽位，快照必须覆盖递归引用的全部块实体。
	if plan != nil && plan.References != nil {
		ids := make([]string, 0, len(plan.References.Blocks))
		for id := range plan.References.Blocks {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			refs = append(refs, l10n.EntityRef{Type: l10n.EntityBlock, ID: id})
		}
	}
	snap, err := s.l10n.SnapshotFor(ctx, projectID, refs, []string{lang})
	if err != nil {
		return nil, err
	}
	if snap == nil {
		return plan, nil
	}
	frozen := publish.PublicationPlan{}
	if plan != nil {
		frozen = plan.Normalize()
	}
	frozen.L10n = snap
	return &frozen, nil
}

func planDefaultLang(plan *publish.PublicationPlan) string {
	if plan == nil {
		return ""
	}
	return strings.TrimSpace(plan.DefaultLang)
}

func compileDefaultLang(ctx context.Context, project projectcontract.ProjectReader, projectID string, plan *publish.PublicationPlan) string {
	if plan != nil && strings.TrimSpace(plan.DefaultLang) != "" {
		return strings.TrimSpace(plan.DefaultLang)
	}
	return projectcontract.DefaultLocale(ctx, project, projectID)
}

func publishScope(enabled bool, fn func(string) bool) func(string) bool {
	if !enabled {
		return nil
	}
	return fn
}

// previewLocaleOptions 让编辑器预览也带上站点语言链接：语言切换组件在预览里
// 和发布页走同一套 LocaleLink 契约，否则只有发布后才看得见。
func (s *Service) previewLocaleOptions(ctx context.Context, projectID, currentPath, lang string) []builder.CompileOption {
	if s.project == nil {
		return nil
	}
	langs := pipeline.EnabledLangs(ctx, s.project, projectID)
	if len(langs) < 2 {
		return nil
	}
	current := buildLang(lang)
	defaultLang := projectcontract.DefaultLocale(ctx, s.project, projectID)
	known := false
	for _, item := range langs {
		if item == current {
			known = true
			break
		}
	}
	if !known {
		current = defaultLang
	}
	if current == "" {
		current = langs[0]
	}
	rule := pipeline.LangURLRuleForProject(ctx, s.project, projectID)
	links := make([]core.LocaleLink, 0, len(langs))
	for _, item := range langs {
		href := currentPath
		if p, pathErr := rule.Path(item, currentPath); pathErr == nil && p != "" {
			href = p
		}
		links = append(links, core.LocaleLink{Lang: item, Href: href, Current: item == current})
	}
	if len(links) < 2 {
		return nil
	}
	return []builder.CompileOption{builder.WithLocaleLinks(links)}
}

func (s *Service) CompilePreview(ctx context.Context, docJSON []byte, projectID, currentPath, lang string, canvasFrames bool) (html []byte, err error) {
	previewPageID := pagecontract.PreviewPageID(ctx)
	siteID := ""
	if projectID != "" && s.project != nil {
		if previewPageID != "" {
			row, rerr := s.model.GetByID(ctx, previewPageID, projectID)
			if rerr != nil {
				return nil, rerr
			}
			if row == nil {
				return nil, ErrPageNotFound
			}
			siteID = strings.TrimSpace(row.SiteID)
		}
		if siteID == "" {
			siteID = s.defaultSiteIDOf(ctx, projectID)
		}
	}
	site, err := pipeline.ResolveCompileSite(ctx, s.sites, projectID, siteID)
	if err != nil {
		return nil, err
	}
	return s.renderPreview(ctx, docJSON, projectID, site, currentPath, previewPageID, lang, canvasFrames)
}

// CompileDraftPreview 在所选站点上编译未建页的草稿，只返回内存中的预览文档。
// 先校验保存契约，再合入该站点的外观，不创建页面、不发布、不请求页面中的外链。
func (s *Service) CompileDraftPreview(ctx context.Context, docJSON []byte, projectID, siteID, currentPath, lang string) ([]byte, error) {
	if err := s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	path, doc, err := validateDraft(currentPath, docJSON)
	if err != nil {
		return nil, err
	}
	site, err := s.draftSite(ctx, projectID, siteID)
	if err != nil {
		return nil, err
	}
	return s.renderPreview(ctx, doc, projectID, site, path, "", lang, false)
}

func (s *Service) renderPreview(ctx context.Context, docJSON []byte, projectID string, site *projectcontract.SiteResp, currentPath, previewPageID, lang string, canvasFrames bool) (html []byte, err error) {
	if projectID != "" && s.project != nil {
		docJSON, err = pipeline.MergeAppearanceIntoDocument(docJSON, site.Appearance)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", pagecontract.ErrPreviewInvalidDocument, err)
		}
	}
	var page *builder.Page
	if err = json.Unmarshal(docJSON, &page); err != nil || page == nil {
		if err == nil {
			err = errors.New("草稿文档为空")
		}
		logger.Scene("build").With("err", err).Warn("预览文档解析失败")
		return nil, fmt.Errorf("%w: %v", pagecontract.ErrPreviewInvalidDocument, err)
	}

	var extra []builder.CompileOption
	if canvasFrames {
		extra = append(extra, builder.WithCanvasSlotFrames())
	} else {
		// 独立预览页放开触发器工作流交互，仍保持 readonly 禁止真实写请求。
		extra = append(extra, builder.WithInteractivePreview())
	}
	// 画布要按节点维护 <style data-node-style>：预览产物多带一份节点级样式，
	// 局部替换与节点删除时才能只动属于自己的那一段。
	extra = append(extra, builder.WithNodeStyles())
	extra = append(extra, s.previewLocaleOptions(ctx, projectID, currentPath, lang)...)
	html, err = s.compileDocument(ctx, page, projectID, site, currentPath, previewPageID, buildLang(lang), nil, false,
		builder.CompileModePreview, nil, nil, extra...)
	if err != nil {
		if errors.Is(err, errCompileFailed) {
			logger.Scene("build").Error(err, "预览编译失败")

			return nil, fmt.Errorf("%w: %w", pagecontract.ErrPreviewCompileFailed, err)
		}
		logger.Scene("build").Error(err, "预览文档渲染失败")
		return nil, err
	}
	return html, nil
}
