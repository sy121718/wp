package builder

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"maps"
	"regexp"
	"sort"
	"strings"
	"sync"

	"go_wp/pkg/i18n"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/l10n"
	// 节点级工作流与索引联动组的增强块必须在任何一次 Compile 拼接增强脚本之前登记。
	_ "go_wp/pkg/builder/sync"
	_ "go_wp/pkg/builder/workflow"
	"go_wp/pkg/publish"
)

type Page struct {
	Editor   *EditorMetadata `json:"editor,omitempty"`
	Settings PageSettings    `json:"settings"`
	Root     []*core.Node    `json:"root"`
}

func (p *Page) UnmarshalJSON(data []byte) (err error) {
	type pageAlias Page
	var a pageAlias
	if err = json.Unmarshal(data, &a); err != nil {
		return err
	}
	*p = Page(a)
	return nil
}

func ParsePage(data []byte) (p *Page, err error) {
	p = &Page{}
	if err = json.Unmarshal(data, p); err != nil {
		return nil, fmt.Errorf("页面文档解析失败: %w", err)
	}
	return p, nil
}

// pageHasBreadcrumb 判断页面文档是否自带面包屑组件（有则 JSON-LD 不重复拼 URL 面包屑）。
func pageHasBreadcrumb(nodes []*core.Node) bool {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.Type == "core.breadcrumb" || pageHasBreadcrumb(n.Children) {
			return true
		}
	}
	return false
}

type CompiledPage struct {
	PreviewReadOnly bool
	InertPreview    bool
	PreviewState    source.PreviewState
	UIWords         string
	PreviewNotice   string

	Lang string

	SkipLink string

	Title string

	MetaDescription string

	SEOHead string

	BodyClasses []string

	HTML string

	CSS string

	ThemeVarsCSS string

	FontPreloads string

	ThemePrefScript bool

	UISources map[string]string

	UIStyle string

	EnhanceSource string

	MobileToolbarScript string

	TrackSource string

	TrackConfig string

	GA4Head string

	SearchConsoleHead string

	HeadScripts string

	BodyScripts string

	Features *core.FeatureSet

	// NodeStyles 按根节点 ID 收该节点贡献的 CSS（仅 WithNodeStyles 时填充）。
	// 画布局部刷新用它给每个节点单独维护 <style data-node-style>。
	NodeStyles map[string]string
}

type CompileOption func(*compileConfig)

type compileConfig struct {
	content    core.ContentResolver
	article    *source.ArticleMetadata
	entities   core.EntitySourceRegistry
	block      core.BlockResolver
	set        *jet.Set
	action     core.ActionResolver
	collection core.CollectionResolver

	navigation  core.NavigationResolver
	projectID   string
	siteID      string
	currentPath string
	forms       *publish.FormRecorder

	usage core.UsageRecorder

	archiveEntityType string
	archiveEntityID   string

	siteLinkResolver func(string) string

	assetProbe      func(string) []core.AssetVariant
	assetBatchProbe func([]string) (map[string][]core.AssetVariant, error)
	theme           *ThemeSettings
	ctx             context.Context

	alternates []Alternate

	locales []core.LocaleLink

	attachments []func(*core.RenderContext)

	lang string

	translate func(key, fallback string) string

	l10n *publish.L10nSnapshot

	l10nEntity l10n.EntityRef

	uiSources map[string]string
	uiStyle   string

	ga4MeasurementID string

	searchConsoleVerification string

	siteName    string
	siteBaseURL string

	headScripts    string
	bodyScripts    string
	structureSlots []StructureSlot

	canvasSlotFrames bool

	enhanceSource string

	trackSource string

	mode CompileMode

	// interactivePreview 允许草稿预览页（如新标签 /workbench/preview）执行触发器工作流，
	// 但仍保持 PreviewReadOnly=true，阻止真实表单写入与站点数据请求。
	interactivePreview bool
	inertPreview       bool

	degrade *DegradeCollector

	// nodeCache 用于严格发布时复用静态根节点的完整产物。
	nodeCache NodeArtifactCache

	// nodeStyles 让编译额外记录每个根节点贡献的 CSS（画布节点级样式生命周期用）。
	nodeStyles bool
}

func WithCompileMode(mode CompileMode) CompileOption {
	return func(c *compileConfig) { c.mode = mode }
}

// WithInteractivePreview 在非发布编译模式下启用工作流交互（仅用于独立预览页，画布编辑 iframe 勿开）。
func WithInteractivePreview() CompileOption {
	return func(c *compileConfig) { c.interactivePreview = true }
}

// WithInertPreview 为纯展示的预览关闭脚本和文档交互，不影响画布和发布。
func WithInertPreview() CompileOption {
	return func(c *compileConfig) { c.inertPreview = true }
}

func WithActionResolver(resolve core.ActionResolver) CompileOption {
	return func(c *compileConfig) { c.action = resolve }
}

func WithCanvasSlotFrames() CompileOption {
	return func(c *compileConfig) { c.canvasSlotFrames = true }
}

func WithDegradeCollector(collector *DegradeCollector) CompileOption {
	return func(c *compileConfig) { c.degrade = collector }
}

// WithNodeCache 打开节点级产物缓存。
//
// 只复用经核验的纯静态组件和容器子树，命中后回填样式、动效、特征和节点预算。
func WithNodeCache(cache NodeArtifactCache) CompileOption {
	return func(c *compileConfig) { c.nodeCache = cache }
}

// WithNodeStyles 让编译额外输出每个根节点贡献的 CSS（CompiledPage.NodeStyles）。
//
// 只给画布用：局部刷新要按节点维护自己的 <style data-node-style>，节点删掉时
// 对应样式跟着删，避免残留规则继续命中同类选择器。
func WithNodeStyles() CompileOption {
	return func(c *compileConfig) { c.nodeStyles = true }
}

func WithContentResolver(r core.ContentResolver) CompileOption {
	return func(c *compileConfig) { c.content = r }
}

// WithArticleMetadata 只随本次实体编译传递，不写入可复用的模板文档。
func WithArticleMetadata(meta source.ArticleMetadata) CompileOption {
	return func(c *compileConfig) { c.article = &meta }
}

func WithEntitySourceRegistry(reg core.EntitySourceRegistry) CompileOption {
	return func(c *compileConfig) { c.entities = reg }
}

func WithSiteLinkResolver(fn func(logicalPath string) string) CompileOption {
	return func(c *compileConfig) {
		c.siteLinkResolver = fn
	}
}

func WithArchiveEntity(entityType, entityID string) CompileOption {
	return func(c *compileConfig) {
		c.archiveEntityType = entityType
		c.archiveEntityID = entityID
	}
}

func WithUsageRecorder(r core.UsageRecorder) CompileOption {
	return func(c *compileConfig) { c.usage = r }
}

func WithBlockResolver(r core.BlockResolver) CompileOption {
	return func(c *compileConfig) { c.block = r }
}

func WithComponentSet(set *jet.Set) CompileOption {
	return func(c *compileConfig) { c.set = set }
}

func WithCollectionResolver(r core.CollectionResolver) CompileOption {
	return func(c *compileConfig) { c.collection = r }
}

func WithNavigationResolver(r core.NavigationResolver) CompileOption {
	return func(c *compileConfig) { c.navigation = r }
}

func WithProjectID(projectID string) CompileOption {
	return func(c *compileConfig) { c.projectID = projectID }
}

func WithAssetBatchProbe(fn func([]string) (map[string][]core.AssetVariant, error)) CompileOption {
	return func(c *compileConfig) { c.assetBatchProbe = fn }
}

func WithAssetProbe(fn func(string) []core.AssetVariant) CompileOption {
	return func(c *compileConfig) { c.assetProbe = fn }
}

// WithFormRecorder 将表单契约登记到本次发布产物，预览模式不使用它。
func WithFormRecorder(forms *publish.FormRecorder) CompileOption {
	return func(c *compileConfig) { c.forms = forms }
}

func WithCurrentPath(path string) CompileOption {
	return func(c *compileConfig) { c.currentPath = path }
}

// WithSiteID 标识已核验的发布站点，避免不同站点共用节点产物。
func WithSiteID(siteID string) CompileOption {
	return func(c *compileConfig) { c.siteID = siteID }
}

func WithSiteName(name string) CompileOption {
	return func(c *compileConfig) { c.siteName = name }
}

// WithSiteBaseURL 注入工程站点域名对应的基准 URL（canonical/hreflang/og:image 的绝对化基址）。
func WithSiteBaseURL(baseURL string) CompileOption {
	return func(c *compileConfig) { c.siteBaseURL = baseURL }
}

func WithThemeSettings(t *ThemeSettings) CompileOption {
	return func(c *compileConfig) { c.theme = t }
}

func WithEnhanceSource(js string) CompileOption {
	return func(c *compileConfig) { c.enhanceSource = js }
}

func WithTrackSource(js string) CompileOption {
	return func(c *compileConfig) { c.trackSource = js }
}

func WithUISources(sources map[string]string) CompileOption {
	return func(c *compileConfig) { c.uiSources = sources }
}

func WithUIStyle(css string) CompileOption {
	return func(c *compileConfig) { c.uiStyle = css }
}

func WithContext(ctx context.Context) CompileOption {
	return func(c *compileConfig) { c.ctx = ctx }
}

func WithLanguage(lang string) CompileOption {
	return func(c *compileConfig) { c.lang = strings.TrimSpace(lang) }
}

func WithAlternates(alternates []Alternate) CompileOption {
	return func(c *compileConfig) { c.alternates = alternates }
}

func WithLocaleLinks(links []core.LocaleLink) CompileOption {
	return func(c *compileConfig) { c.locales = links }
}

// WithRenderAttachment 注入业务扩展上下文（键与值由应用层定义，core 不认识业务概念）。
func WithRenderAttachment(apply func(*core.RenderContext)) CompileOption {
	return func(c *compileConfig) {
		if apply != nil {
			c.attachments = append(c.attachments, apply)
		}
	}
}

func WithTranslator(fn func(key, fallback string) string) CompileOption {
	return func(c *compileConfig) { c.translate = fn }
}

// l10nValue 取主体实体在冻结快照里的译文；未命中时回退源文。
// l10nValue 取实体在指定语言下的已审译文；无已审值才回退主语言原文。
// 源文改动只影响后台 stale 判定，不影响正式构建输出（契约 2 第 3 条）。
func l10nValue(cfg *compileConfig, lang, slotPath, fallback string) string {
	if cfg == nil || cfg.l10n == nil || cfg.l10nEntity.Empty() {
		return fallback
	}
	if rec, ok := cfg.usage.(core.L10nUsageRecorder); ok {
		rec.UseL10nEntity(cfg.l10nEntity.Type, cfg.l10nEntity.ID)
	}
	if v := cfg.l10n.Text(cfg.l10nEntity.Type, cfg.l10nEntity.ID, slotPath, lang); v != "" {
		return v
	}
	return fallback
}

// WithL10nSnapshot 注入发布期冻结的实体译文；草稿永不进入编译。
func WithL10nSnapshot(s *publish.L10nSnapshot) CompileOption {
	return func(c *compileConfig) { c.l10n = s }
}

// WithL10nEntity 声明本次编译的主体实体（页面 / 呈现实例），
// 组件槽位按该实体寻址；引用区块展开时由渲染栈压入自己的实体。
func WithL10nEntity(ref l10n.EntityRef) CompileOption {
	return func(c *compileConfig) { c.l10nEntity = ref }
}

func resolveCompileI18n(cfg *compileConfig) (string, func(key, fallback string) string) {
	var lang string
	var fn func(key, fallback string) string
	if cfg != nil {
		lang = strings.TrimSpace(cfg.lang)
		fn = cfg.translate
	}
	if lang == "" {
		lang = i18n.GetDefaultLang()
	}
	if fn == nil {
		fn = i18n.TranslateFunc(lang)
	}
	return lang, fn
}

// MaxNodeDepth 含根节点及末端组件。允许页眉、内嵌菜单和组合区块，整页节点预算另行校验。
const MaxNodeDepth = 16

// ValidatePage 在整页工作副本上做严格校验，不修改调用方持有的文档。
func ValidatePage(p *Page) error {
	work, err := ClonePageWithDefaults(p)
	if err != nil {
		return err
	}
	return validatePageNodes(context.Background(), work, nil)
}

// ValidatePageTolerant 在整页工作副本上做宽容校验，不修改调用方持有的文档。
func ValidatePageTolerant(p *Page) (incompleteIDs map[string]bool, err error) {
	work, err := ClonePageWithDefaults(p)
	if err != nil {
		return nil, err
	}
	incompleteIDs = map[string]bool{}
	if err = validatePageNodes(context.Background(), work, incompleteIDs); err != nil {
		return nil, err
	}
	return incompleteIDs, nil
}

func validatePageNodes(ctx context.Context, p *Page, incompleteIDs map[string]bool) error {
	if p == nil {
		return ErrPageDocumentEmpty
	}
	if err := validateEditorMetadata(p.Editor); err != nil {
		return err
	}
	if err := validateSettings(&p.Settings); err != nil {
		return &PageSettingsError{Err: err}
	}
	if total := core.CountNodes(p.Root); total > core.MaxDocumentNodes {
		return fmt.Errorf("页面节点数 %d 超过上限 %d", total, core.MaxDocumentNodes)
	}
	for i, n := range p.Root {
		if d := nodeDepth(n); d > MaxNodeDepth {
			return &NodeDepthError{Index: i, Depth: d, Max: MaxNodeDepth}
		}
	}
	ids := map[string]bool{}
	for i, n := range p.Root {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		if incompleteIDs == nil {
			err = core.ValidateNode(n, ids)
		} else {
			err = core.ValidateNodeTolerant(n, ids, incompleteIDs)
		}
		if err != nil {
			nodeID, field, expected := validationLocation(n, err)
			return &NodeInvalidError{Index: i, NodeID: nodeID, Field: field, Expected: expected, Err: err}
		}
	}
	// 工作流的目标节点要等全部节点校验完才有完整 id 集合：这里补一轮页面级校验，
	// 让编辑器保存时就能指出「指向不存在的节点」，而不是发布时才炸。
	//
	// 只有严格校验（发布）才判悬空目标：宽松校验是编辑中途用的，作者此刻可能正在
	// 改名或刚删掉目标节点，画布不该因此整页变红。
	if incompleteIDs == nil {
		if err := core.ValidateWorkflowTargets(p.Root); err != nil {
			return err
		}
	}
	return nil
}

// invalidFieldRe 匹配组件校验里带字段名的首错（如「节点 b1: 字段 value …」）。
// 校验本身仍由组件负责，这里只从错误事实里抽出字段名，不替组件重写判定。
var invalidFieldRe = regexp.MustCompile(`字段 ([A-Za-z][A-Za-z0-9_.]*)`)

// validationLocation 给保存失败补上可定位事实：节点 id、字段名与期望格式。
// 期望格式只取几类已知契约，别的错误保留空串，避免把内部原文当成用户文案。
func validationLocation(node *core.Node, err error) (nodeID, field, expected string) {
	if node == nil {
		return "", "", ""
	}
	nodeID = node.ID
	if m := invalidFieldRe.FindStringSubmatch(err.Error()); len(m) == 2 {
		field = m[1]
	}
	raw := err.Error()
	switch {
	case strings.Contains(raw, "链接协议非法"), strings.Contains(raw, "协议非法"),
		strings.Contains(raw, "外部链接非法"), strings.Contains(raw, "内部页面必须提供站内路径"):
		field, expected = firstNonEmpty(field, "value"), "完整的 http(s) 地址或站内路径（以 / 开头）"
	case strings.Contains(raw, "锚点"), strings.Contains(raw, "弹窗绑定"):
		field, expected = firstNonEmpty(field, "value"), "页内元素 ID（字母开头，不含 #）"
	case strings.Contains(raw, "媒体值非法"):
		expected = "完整媒体地址，不含空格与引号"
	}
	return nodeID, field, expected
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func nodeDepth(n *core.Node) int {
	if n == nil || len(n.Children) == 0 {
		return 1
	}
	max := 0
	for _, c := range n.Children {
		if d := nodeDepth(c); d > max {
			max = d
		}
	}
	return max + 1
}

func ComponentSchemas() (map[string]json.RawMessage, error) {
	componentSchemasOnce.Do(func() {
		componentSchemas, componentSchemasErr = buildComponentSchemas()
	})
	out := maps.Clone(componentSchemas)
	if out == nil {
		out = map[string]json.RawMessage{}
	}
	return out, componentSchemasErr
}

var (
	componentSchemasOnce sync.Once
	componentSchemas     map[string]json.RawMessage
	componentSchemasErr  error
)

func buildComponentSchemas() (map[string]json.RawMessage, error) {
	out := make(map[string]json.RawMessage, 8)
	for _, typeName := range core.Types() {
		comp, err := core.Lookup(typeName)
		if err != nil {
			continue
		}
		sp, ok := comp.(core.SpecProvider)
		if !ok {
			continue
		}
		schema, err := core.SchemaJSON(sp.PropsSpec())
		if err != nil {
			return nil, fmt.Errorf("组件 %s schema 生成失败: %w", typeName, err)
		}
		out[typeName] = schema
	}
	return out, nil
}

type rootView struct {
	tag string

	isSlot bool
}

func Compile(p *Page, opts ...CompileOption) (res *CompiledPage, err error) {
	cfg := &compileConfig{}
	for _, opt := range opts {
		opt(cfg)
	}

	if cfg.ctx == nil {
		cfg.ctx = context.Background()
	}
	if err := cfg.ctx.Err(); err != nil {
		return nil, err
	}
	// 编译只在自己的工作副本上构建：默认值、渲染与失败诊断都不能写回调用方文档。
	work, err := ClonePageWithDefaults(p)
	if err != nil {
		return nil, err
	}
	var incompleteIDs map[string]bool
	if cfg.mode == CompileModePublish {
		err = validatePageNodes(cfg.ctx, work, nil)
	} else {
		incompleteIDs = map[string]bool{}
		err = validatePageNodes(cfg.ctx, work, incompleteIDs)
	}
	if err != nil {
		return nil, err
	}
	if cfg.set == nil {
		return nil, errors.New("编译缺少组件模板 Set：请通过 WithComponentSet 注入（templates.NewComponentSet）")
	}

	if err = ValidateThemeSettings(cfg.theme); err != nil {
		return nil, fmt.Errorf("主题设置: %w", err)
	}

	var b core.CSSBuckets
	if cfg.mode != CompileModePublish {
		// 预览才会渲染失败占位；落到最低层 @layer sky-reset，避免插在组件规则之间破坏相邻合并。
		b.AddReset(core.BreakpointDesktop, ".sky-render-failed", []string{
			"min-height: 72px", "width: 100%", "box-sizing: border-box",
			"display: flex", "align-items: center", "justify-content: center",
			"padding: 16px", "border: 1px dashed var(--sky-c-border, #e5e7eb)",
			"border-radius: 8px", "background: var(--sky-c-surface-muted, #f3f4f6)",
			"color: var(--sky-c-text-muted, #6b7280)", "font: 13px/1.5 sans-serif",
		})
	}
	compileSettingsCSS(&work.Settings, &b)

	features := core.NewFeatureSet()

	lang, translate := resolveCompileI18n(cfg)

	buildCtx := core.WithBuildProjectID(core.WithBuildLang(cfg.ctx, lang), cfg.projectID)
	if cfg.siteID != "" {
		buildCtx = core.WithBuildSiteID(buildCtx, cfg.siteID)
	}

	var htmlBuf strings.Builder
	ctx := &core.RenderContext{
		CSS: &b, Context: buildCtx, Content: cfg.content, Entities: cfg.entities, Block: cfg.block,
		IncompleteNodes: incompleteIDs,
		AllowIncomplete: cfg.mode != CompileModePublish,
		Collection:      cfg.collection,
		Navigation:      cfg.navigation, ProjectID: cfg.projectID, CurrentPath: cfg.currentPath, SiteBaseURL: cfg.siteBaseURL,
		Lang: lang, Translate: translate, Locales: cfg.locales,
		L10n: cfg.l10n,
		ImageDefaults: core.ImageDefaults{
			LazyLoad: cfg.theme.LazyLoadEnabled(),
			Skeleton: cfg.theme.SkeletonEnabled(),
		},
		MotionDefaults:        cfg.theme.motionDefaults(),
		RevealInherit:         cfg.theme.RevealInheritOf(),
		RevealDefaultEntrance: cfg.theme.RevealDefaultEntranceOf(),

		AssetProbe:       newAssetProbeMemo(cfg.assetProbe),
		AssetBatchProbe:  newAssetBatchMemo(cfg.assetBatchProbe),
		Features:         features,
		CanvasSlotFrames: cfg.canvasSlotFrames,
		NodeBudget:       core.NewNodeBudget(),
		HeroImageClaimed: new(bool),
	}
	for _, apply := range cfg.attachments {
		apply(ctx)
	}
	if cfg.mode == CompileModePublish {
		ctx.Forms = cfg.forms
	}
	// 先接用量记录器，再登记主体实体：登记发生在编译开始前，
	// 记录器晚接会丢掉这次依赖事实。
	ctx.SetUsageRecorder(cfg.usage)
	ctx.SetChildViewBuilder(nodeViewOf)
	if !cfg.l10nEntity.Empty() {
		ctx.EntityStack = append(ctx.EntityStack, cfg.l10nEntity)
		// 主体实体无条件登记为依赖：即使当前没有任何已审译文，
		// 首次审核译文时也要能精准失效这页（否则只能整站重建）。
		ctx.RecordL10nEntity(cfg.l10nEntity.Type, cfg.l10nEntity.ID)
	}
	ctx.Block = snapshotBlockReads(ctx.Block)
	ctx.InitEntityCache()

	ctx.SetRefFailureHandler(refFailureHandler(cfg))
	ctx.SetArchiveEntity(cfg.archiveEntityType, cfg.archiveEntityID)
	ctx.SetSiteLinkResolver(cfg.siteLinkResolver)

	ctx.SetPanelRenderer(panelRenderer(ctx, ctx.Block, cfg.set))
	// 主题组件模板覆盖链：只有声明了 ThemeID 才构造解析器，否则为 nil（不探测任何模板）。
	ctx.SetComponentTemplateResolver(componentTemplateResolver(cfg.set, cfg.theme))

	rootNodes := expandStructureSlots(work.Root, cfg.structureSlots)
	if err := configureActions(rootNodes, ctx, cfg.action); err != nil {
		return nil, err
	}
	cacheScope := nodeCacheScope(cfg, ctx, &b, features)
	roots := make([]rootView, 0, len(rootNodes))
	renderedHTMLs := make([]string, 0, len(rootNodes))
	var nodeStyles map[string]string
	if cfg.nodeStyles {
		nodeStyles = map[string]string{}
	}
	firstContent := true
	for i, n := range rootNodes {
		ctx.MotionIndex = i
		if err := buildCtx.Err(); err != nil {
			return nil, err
		}
		ctx.FirstContentRoot = firstContent
		styleMark := b.Mark()
		rv, html, err := renderRoot(cfg, ctx, n, cacheScope)
		if err != nil {
			return nil, err
		}
		if !rv.isSlot && rv.tag != "header" && rv.tag != "footer" && rv.tag != "nav" {
			firstContent = false
		}
		roots = append(roots, rv)
		renderedHTMLs = append(renderedHTMLs, html)
		if nodeStyles != nil {
			if css := core.RenderRules(b.RulesSince(styleMark)); css != "" {
				nodeStyles[n.ID] = css
			}
		}
	}

	ctx.FirstContentRoot = false
	if err := buildCtx.Err(); err != nil {
		return nil, err
	}
	mainStart, mainEnd := -1, -1
	if work.Settings.Layout.MainLandmark && len(roots) > 0 {
		mainStart, mainEnd = 0, len(roots)
		for mainStart < mainEnd && (roots[mainStart].isSlot || roots[mainStart].tag == "header" || roots[mainStart].tag == "footer") {
			mainStart++
		}
		for mainEnd > mainStart && (roots[mainEnd-1].isSlot || roots[mainEnd-1].tag == "footer" || roots[mainEnd-1].tag == "header") {
			mainEnd--
		}
	}
	for i := range roots {
		if i == mainStart {
			htmlBuf.WriteString("<main id=\"main-content\">")
		}
		if i == mainEnd {
			htmlBuf.WriteString("</main>")
		}
		htmlBuf.WriteString(renderedHTMLs[i])
	}
	if mainStart >= 0 && mainStart < mainEnd && mainEnd == len(roots) {
		htmlBuf.WriteString("</main>")
	}

	// 节点级条件工作流：把 JSON 规则、目标标记与 lazy 初始隐藏落到最终 HTML 上。
	// 画布编辑态禁用执行（data-wb-wf-preview=1）且不隐藏 load 目标；
	// 独立交互预览页放开工作流执行，同时保留草稿阶段允许目标暂缺的宽容校验。
	allowMissingTargets := cfg.mode != CompileModePublish
	disableWorkflowRuntime := cfg.mode != CompileModePublish && !cfg.interactivePreview
	pageHTML, wfErr := applyWorkflowMarkupWithOptions(rootNodes, htmlBuf.String(), allowMissingTargets, disableWorkflowRuntime)
	if wfErr != nil {
		return nil, wfErr
	}
	var hasSync bool
	pageHTML, hasSync, wfErr = applySyncMarkup(rootNodes, pageHTML)
	if wfErr != nil {
		return nil, wfErr
	}
	if hasSync {
		features.UseAttr("data-sync-group")
	}
	if core.HasWorkflow(rootNodes) {
		// 增强脚本由 data-* 特征触发；工作流没有组件身份，这条特征只能编译端补。
		features.UseAttr("data-wb-wf")
		// 作者常把容器/卡片设为 display:flex/grid，原生 [hidden] 的 UA 声明会被类选择器盖掉；
		// 放进最高层 @layer sky-local + !important 确保对任意层组件都真能隐藏。
		b.AddLocal(core.BreakpointDesktop, "[data-wb-wf-target][hidden]", []string{"display: none !important"})
	}

	if lazyTargets := core.WorkflowLazyTargets(rootNodes); len(lazyTargets) > 0 && cfg.mode == CompileModePublish {
		// load 目标在脚本接管前必须不可见：放在最高层样式表里才不会先闪一下内容。
		// 关闭 JS 时由页尾 noscript 用 display:revert!important 撤回这条规则。
		b.AddLocal(core.BreakpointDesktop, "[data-wb-wf-lazy]", []string{"display: none !important"})
	}

	classes := []string{bodyClassPage}
	if work.Settings.Layout.Mode == LayoutBoxed {
		classes = append(classes, bodyClassBoxed)
	} else {
		classes = append(classes, bodyClassFull)
	}
	classes = append(classes, work.Settings.BodyClasses...)

	breadcrumbHome := "Home"
	if cfg.translate != nil {
		breadcrumbHome = cfg.translate("crumbHome", "首页")
	}

	seoTitle := l10nValue(cfg, lang, SEOTitleSlot, work.Settings.SEO.Title)
	seoDescription := l10nValue(cfg, lang, SEODescriptionSlot, work.Settings.SEO.Description)
	seoPageURL := cfg.currentPath
	if seoPageURL == "" {
		seoPageURL = work.Settings.SEO.Canonical
	}
	// og:image 走同一份冻结快照：本地化值优先，缺译回退主语言原文。
	seo := work.Settings.SEO
	seo.OGImage = l10nValue(cfg, lang, SEOOGImageSlot, seo.OGImage)
	seoHead := BuildSEOHeadWithOptions(seo, seoPageURL, seoTitle, seoDescription, breadcrumbHome, cfg.alternates, SEOHeadOptions{
		SiteName: cfg.siteName, Lang: lang, BaseURL: cfg.siteBaseURL, HasBreadcrumb: pageHasBreadcrumb(work.Root),
		Article: cfg.article, RoutePublished: ctx.RoutePublished,
	})

	css := b.LayeredCSS()

	// 把同族规则的选择器列表折叠成内容寻址的共享类，避免实例数增长导致样式线性膨胀。
	// 列表里的成员本来就共用同一份声明与同一个位置，换成单个类不改变层叠结果，
	// 但选择器文本不再随实例数线性增长。
	css, pageHTML, _ = core.ShareScopeRuleLists(css, pageHTML)

	if rm := cfg.theme.ReducedMotionCSS(); rm != "" {
		css = css + "\n\n" + rm
	}

	if vt := cfg.theme.ViewTransitionsCSS(); vt != "" {
		css = css + "\n\n" + vt
	}

	if cfg.theme.ScrollProgressEnabled() {
		pageHTML = `<div class="sky-scroll-progress" aria-hidden="true"></div>` + "\n" + pageHTML
		css = css + "\n\n" + cfg.theme.ScrollProgressCSS()
	}

	mbHTML, mbCSS, mbJS, mbBodyCls, mbErr := compileMobileToolbar(cfg, ctx, features)
	if mbErr != nil {
		return nil, mbErr
	}
	if mbHTML != "" {
		pageHTML += "\n" + mbHTML
		css = css + "\n\n" + mbCSS
		classes = append(classes, mbBodyCls...)
	}

	if err := verifyAnimationRefs(css); err != nil {
		return nil, err
	}

	// 规格联动标记是绑定解析后才写到元素上的，编译期特征表看不到；
	// 这里按最终 HTML 补一条特征，site-variant.js 才会随产物注入。
	if strings.Contains(pageHTML, "data-sky-variant-field") {
		features.UseAttr("data-sky-variant-field")
	}

	if cfg.mode == CompileModePreview {
		pageHTML = previewMediaMarkup(pageHTML)
	}

	compiled := &CompiledPage{
		PreviewNotice:       ctx.Text("wbPrevReadonly", "模拟预览：不会提交真实数据，请在发布页面中操作。"),
		PreviewReadOnly:     cfg.mode != CompileModePublish,
		InertPreview:        cfg.mode == CompileModePreview && cfg.inertPreview,
		PreviewState:        source.PreviewStateFrom(cfg.ctx),
		Lang:                lang,
		SkipLink:            ctx.Text("skipLink", "跳到主要内容"),
		Title:               seoTitle,
		MetaDescription:     seoDescription,
		SEOHead:             seoHead,
		GA4Head:             buildGA4Head(cfg.ga4MeasurementID),
		SearchConsoleHead:   buildSearchConsoleHead(cfg.searchConsoleVerification),
		HeadScripts:         buildHeadScripts(cfg.headScripts),
		BodyScripts:         buildBodyScripts(cfg.bodyScripts),
		TrackConfig:         buildTrackConfig(cfg.projectID, lang),
		BodyClasses:         classes,
		HTML:                pageHTML,
		CSS:                 css,
		ThemeVarsCSS:        ThemeVarsCSS(cfg.theme),
		FontPreloads:        ThemeFontPreloadLinks(cfg.theme),
		ThemePrefScript:     ThemePrefScriptEnabled(cfg.theme),
		EnhanceSource:       cfg.enhanceSource,
		MobileToolbarScript: mbJS,
		TrackSource:         cfg.trackSource,
		UISources:           cfg.uiSources,
		UIStyle:             cfg.uiStyle,
		Features:            features,
		NodeStyles:          nodeStyles,
	}
	if !compiled.InertPreview {
		compiled.UIWords, err = siteWords(ctx, compiled)
		if err != nil {
			return nil, fmt.Errorf("渲染访客控件词条失败: %w", err)
		}
	}
	if err := buildCtx.Err(); err != nil {
		return nil, err
	}
	return compiled, nil
}

// nodeStyleViews 把节点样式表转成保序切片（按节点 ID 排序，同输入同输出）。
func nodeStyleViews(styles map[string]string) []nodeStyleView {
	if len(styles) == 0 {
		return nil
	}
	ids := make([]string, 0, len(styles))
	for id := range styles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]nodeStyleView, 0, len(ids))
	for _, id := range ids {
		out = append(out, nodeStyleView{ID: id, CSS: styles[id]})
	}
	return out
}

func RenderDocument(c *CompiledPage) (string, error) {
	return RenderDocumentWithRuntime(c, nil)
}

// RenderDocumentWithRuntime 只组装一次脚本与内联样式。传入发布函数时，将非空脚本替换为其返回的外链；只读预览始终内联。
func RenderDocumentWithRuntime(c *CompiledPage, publishRuntime func(string) (string, error)) (string, error) {
	if c == nil {
		return "", fmt.Errorf("编译产物为空")
	}
	scan := c.featureScan()
	publishing := publishRuntime != nil && !c.PreviewReadOnly
	uiCSS, uiScript, err := documentUIAssets(scan, c.UIStyle, c.UISources, c.PreviewReadOnly, publishing)
	if err != nil {
		return "", fmt.Errorf("组装文档控件资源失败: %w", err)
	}

	lang := strings.TrimSpace(c.Lang)
	if lang == "" {
		lang = i18n.GetDefaultLang()
	}
	tracking := ""
	if !c.PreviewReadOnly && strings.TrimSpace(c.TrackSource) != "" {
		tracking = c.TrackConfig + c.TrackSource
	}
	ga4Head := c.GA4Head
	headScripts := c.HeadScripts
	bodyScripts := c.BodyScripts
	if c.PreviewReadOnly {
		// 后台预览与画布同源渲染，站点级自定义脚本必须彻底剥离，避免低权限运营写入的脚本在超管预览时执行。
		ga4Head = ""
		headScripts = ""
		bodyScripts = ""
	}
	fullCSS := c.CSS
	if uiCSS != "" {
		if !strings.Contains(fullCSS, "@layer ") {
			if fullCSS != "" {
				fullCSS = core.LayerOrderDecl + "\n\n" + fullCSS
			} else {
				fullCSS = core.LayerOrderDecl
			}
		}
		if fullCSS != "" {
			fullCSS += "\n\n"
		}
		// 公共控件是组件默认外观。子层优先级低于同层的组件规则，作者的尺寸与配色仍可覆盖。
		fullCSS += "@layer sky-base.controls {\n" + uiCSS + "\n}"
	}
	skipLink := c.SkipLink
	if skipLink == "" {
		// 仅使用静态兜底，不在 RenderDocument 阶段回查全局词库以保持确定性构建。
		skipLink = "跳到主要内容"
	}
	script := ""
	if !c.InertPreview {
		enhance, err := enhanceScriptFor(scan.attrs, c.EnhanceSource, publishing)
		if err != nil {
			return "", err
		}
		script = tracking + enhance + c.MobileToolbarScript + uiScript
	}
	runtimeURL := ""
	if publishing && script != "" {
		runtimeURL, err = publishRuntime(script)
		if err != nil {
			return "", err
		}
		if runtimeURL == "" {
			return "", fmt.Errorf("运行时脚本发布未返回地址")
		}
		script = ""
	}
	v := documentView{
		UIWords:           c.UIWords,
		PreviewNotice:     c.PreviewNotice,
		PreviewReadOnly:   c.PreviewReadOnly,
		InertPreview:      c.InertPreview,
		PreviewState:      c.PreviewState,
		Lang:              lang,
		Dir:               DirAttr(lang),
		Title:             c.Title,
		SkipLink:          skipLink,
		MetaDescription:   c.MetaDescription,
		SEOHead:           c.SEOHead,
		GA4Head:           ga4Head,
		SearchConsoleHead: c.SearchConsoleHead,

		HeadScripts:     headScripts,
		BodyScripts:     bodyScripts,
		BodyClass:       strings.Join(c.BodyClasses, " "),
		HTML:            c.HTML,
		CSS:             fullCSS,
		ThemeVarsCSS:    c.ThemeVarsCSS,
		FontPreloads:    c.FontPreloads,
		ThemePrefScript: c.ThemePrefScript && !c.InertPreview,

		EnhanceScript:    script,
		RuntimeScriptURL: runtimeURL,
		NodeStyles:       nodeStyleViews(c.NodeStyles),
	}
	var sb strings.Builder
	if err := documentTemplate().Execute(&sb, nil, v); err != nil {

		return "", fmt.Errorf("渲染 document.html 失败: %w", err)
	}
	return sb.String(), nil
}

func DirAttr(lang string) string {
	if LocaleDirection(lang) == "rtl" {
		return "rtl"
	}
	return ""
}

// nodeStyleView 是画布用的单节点样式块（顺序由节点 ID 决定，构建确定性要求）。
type nodeStyleView struct {
	ID  string
	CSS string
}

type documentView struct {
	UIWords           string
	PreviewNotice     string
	PreviewReadOnly   bool
	InertPreview      bool
	PreviewState      source.PreviewState
	Lang              string
	Dir               string
	Title             string
	SkipLink          string
	MetaDescription   string
	SEOHead           string
	GA4Head           string
	SearchConsoleHead string
	HeadScripts       string
	BodyScripts       string
	BodyClass         string
	HTML              string
	CSS               string
	ThemeVarsCSS      string
	FontPreloads      string
	ThemePrefScript   bool
	EnhanceScript     string
	RuntimeScriptURL  string
	NodeStyles        []nodeStyleView
}

var (
	documentTplOnce sync.Once
	documentTpl     *jet.Template
)

func documentTemplate() *jet.Template {
	documentTplOnce.Do(func() {
		loader := jet.NewInMemLoader()
		loader.Set("document", documentJetSrc)
		t, err := viewjet.NewJetSetFromLoader(loader).GetTemplate("document")
		if err != nil {
			panic(fmt.Sprintf("加载 document.html 失败: %v", err))
		}
		documentTpl = t
	})
	return documentTpl
}

//go:embed document.html
var documentJetSrc string
