package core

import (
	"context"
	"errors"
	"fmt"
	"strings"

	src "go_wp/pkg/builder/source"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

type RenderContext struct {
	actionResolver ActionResolver
	CSS            *CSSBuckets

	IncompleteNodes map[string]bool

	AllowIncomplete bool

	buildNodeView NodeViewFunc

	renderPanel func(blockID string) (string, error)

	refFailure func(RefFailure) error

	Context context.Context

	Content ContentResolver

	Entities src.EntitySourceRegistry

	entityCache *entityResolverCache

	Block BlockResolver

	BlockStack []string

	// NodeBudget 是本次编译跨分支累计的展开节点预算；所有派生上下文共享同一计数器。
	NodeBudget *NodeBudget

	// HeroImageClaimed 标记本页首个首屏大图是否已经提名（跨子树共享）；nil 表示不启用自动提名。
	HeroImageClaimed *bool

	Collection CollectionResolver

	Product ProductDataSource

	// Commerce 是本次编译的商品展示口径（目录模式 / 新品标天数），零值即旧行为。
	Commerce CommerceSettings

	Navigation NavigationResolver

	ProjectID string

	usage UsageRecorder

	archiveEntityType string
	archiveEntityID   string

	siteLinkResolver func(logicalPath string) string

	// componentTemplate 是构建期主题覆盖链的解析口；nil 表示直接用默认组件模板。
	componentTemplate func(name string) string

	CurrentPath string

	// Forms 只在严格发布编译时接入；派生渲染上下文共享本次实例身份。
	Forms *publish.FormRecorder

	RevealInherit string

	RevealDefaultEntrance string

	ImageDefaults ImageDefaults

	AssetProbe func(url string) []AssetVariant

	Lang string

	// L10n 是发布期冻结的实体译文快照：编译只读 approved 值，草稿不进入渲染。
	L10n *publish.L10nSnapshot

	// EntityStack 是渲染期的实体栈；空栈表示当前节点不属于任何可本地化实体。
	EntityStack []l10n.EntityRef

	Translate func(key, fallback string) string

	Locales []LocaleLink

	Checkout CheckoutInput

	Features *FeatureSet

	CanvasSlotFrames bool

	// 非首份的重复渲染用独立 DOM 身份，作者锚点与编辑器样式类仍属于原节点。
	copy *renderCopy
}

type renderCopy struct {
	parent *renderCopy
	roots  []*Node
	path   string
}

// RepeatedCopy 派生集合行或跑马灯轨道上下文；下标零保留该节点的主实例。
func (c RenderContext) RepeatedCopy(parent *Node, index int) RenderContext {
	if index > 0 {
		c.copy = &renderCopy{parent: c.copy, roots: parent.Children, path: c.DOMID("") + fmt.Sprintf(".%s.%d", parent.ID, index)}
	}
	return c
}

// DOMID 返回实例内部标识；点不属于合法的作者节点 ID，嵌套时路径也不会混淆。
func (c *RenderContext) DOMID(id string) string {
	if c.PrimaryCopy() {
		return id
	}
	return id + c.copy.path
}

// PrimaryCopy 报告这次渲染是否负责输出作者可从页面外引用的锚点。
func (c *RenderContext) PrimaryCopy() bool { return c == nil || c.copy == nil }

type LocaleLink struct {
	Lang string

	Href string

	Current bool
}

func (c *RenderContext) Text(key, fallback string) string {
	// 构建期取词的唯一入口（Jet 的 t 也指向这里）：登记后发布内核可按 key 精准失效。
	c.RecordI18nKey(key)
	if c != nil && c.Translate != nil {
		if text := c.Translate(key, fallback); text != "" {
			return text
		}
	}
	if fallback != "" {
		return fallback
	}
	return key
}

type ImageDefaults struct {
	LazyLoad bool

	Skeleton bool
}

type ContentResolver = src.ContentResolver

type entityResolverCache struct {
	resolvers map[string]ContentResolver
}

// InitEntityCache 初始化编译期共享的指定实体解析缓存（跨 RepeatedCopy 复用）。
func (c *RenderContext) InitEntityCache() {
	if c != nil && c.entityCache == nil {
		c.entityCache = &entityResolverCache{resolvers: map[string]ContentResolver{}}
	}
}

// ResolveEntityField 通过白名单实体数据源按 (entityType, entityID, field) 解析动态字段值。
func (c *RenderContext) ResolveEntityField(entityType, entityID, field string) (string, error) {
	entityType = strings.TrimSpace(entityType)
	entityID = strings.TrimSpace(entityID)
	field = strings.TrimSpace(field)
	if entityID == "" || field == "" {
		return "", nil
	}
	fieldName := field
	if prefix, rest, ok := strings.Cut(field, "."); ok {
		if entityType == "" {
			entityType = prefix
		} else if prefix != entityType {
			return "", fmt.Errorf("绑定字段 %q 与目标实体类型 %q 不符", field, entityType)
		}
		fieldName = rest
	}
	if entityType == "" || fieldName == "" {
		return "", fmt.Errorf("字段绑定格式不完整: %q", field)
	}
	if c == nil || c.Entities == nil {
		return "", fmt.Errorf("%w，无法解析指定实体 %s/%s 的字段 %q", ErrContentResolverRequired, entityType, entityID, field)
	}
	if !c.Entities.IsValidType(entityType) {
		return "", fmt.Errorf("未知的实体类型 %q（绑定 %s.%s）", entityType, entityType, fieldName)
	}
	allowed := false
	for _, f := range c.Entities.FieldWhitelist(entityType) {
		if f == fieldName {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("字段 %s.%s 不在数据源字段白名单内", entityType, fieldName)
	}
	cacheKey := entityType + ":" + entityID
	var resolver ContentResolver
	if c.entityCache != nil {
		resolver = c.entityCache.resolvers[cacheKey]
	}
	if resolver == nil {
		var err error
		resolver, err = c.Entities.ResolverFor(c.Context, entityType, entityID)
		if err != nil {
			return "", err
		}
		if c.entityCache != nil && resolver != nil {
			c.entityCache.resolvers[cacheKey] = resolver
		}
	}
	if resolver == nil {
		return "", nil
	}
	return resolver.ResolveString(entityType + "." + fieldName)
}

type BlockResolver interface {
	ResolveBlockRoot(blockID string) ([]*Node, error)
}

// MaxBlockExpandDepth 是动作解析与渲染共用的块引用深度上限。
const MaxBlockExpandDepth = 6

// MaxDocumentNodes 是单份文档允许的最大节点数（防止超大文档把编译与画布拖垮）。
const MaxDocumentNodes = 1500

// MaxExpandedNodes 是一次渲染/动作解析跨分支累计展开的节点总数上限（防无环 DAG 指数级放大）。
const MaxExpandedNodes = 3000

// NodeBudget 记录一次编译跨分支累计展开的节点数，派生上下文共享同一个计数器。
type NodeBudget struct {
	used int
}

// NewNodeBudget 返回一份新的编译节点预算。
func NewNodeBudget() *NodeBudget { return &NodeBudget{} }

// Take 登记一个即将渲染/展开的节点；超出 MaxExpandedNodes 时返回错误。
func (b *NodeBudget) Take() error {
	if b == nil {
		return nil
	}
	b.used++
	if b.used > MaxExpandedNodes {
		return fmt.Errorf("展开后的节点数超过上限 %d（全局块引用存在组合爆炸风险）", MaxExpandedNodes)
	}
	return nil
}

// CountNodes 统计一棵节点树（含全部子节点）的节点总数。
func CountNodes(nodes []*Node) int {
	total := 0
	var walk func(n *Node)
	walk = func(n *Node) {
		if n == nil {
			return
		}
		total++
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return total
}

const (
	RefReasonResolverMissing = "ref_resolver_missing"

	RefReasonUnavailable = "ref_unavailable"

	RefReasonEmpty = "ref_empty"

	RefReasonTemplateUnavailable = "ref_template_unavailable"

	RefReasonTemplateEmpty = "ref_template_empty"
)

type RefDegradeError struct {
	Reason string

	Err error
}

func (e *RefDegradeError) Error() string {
	switch {
	case e == nil:
		return ""
	case e.Err != nil:
		return e.Err.Error()
	default:
		return e.Reason
	}
}

func (e *RefDegradeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func RefDegradeReason(err error, fallback string) string {
	var de *RefDegradeError
	if errors.As(err, &de) && de.Reason != "" {
		return de.Reason
	}
	return fallback
}

type RefFailure struct {
	NodeID, NodeType string

	BlockID string

	Slot string

	Reason string
}

type NavigationItem struct {
	Label string

	URL string

	Target string

	Children []NavigationItem

	PanelBlockID string

	PanelWidth string
}

type NavigationResolver interface {
	ResolveMenu(projectID, kind string) ([]NavigationItem, error)

	ResolveNavigation(projectID, navigationID string) ([]NavigationItem, error)
}

type UsageRecorder interface {
	UseMenu(kind string)

	UseNavigation(navigationID string)

	UseBlock(blockID string)
}

// I18nKeyUsageRecorder 记录构建期实际取过词的系统词条 key。
//
// 用可选接口而不是往 UsageRecorder 加第四个方法：记录能力属于发布内核的
// 依赖采集，不要求每个渲染桩都实现。实现了就记，没实现就只取词。
type I18nKeyUsageRecorder interface {
	UseI18nKey(key string)
}

// L10nUsageRecorder 记录构建期读过内容槽位的实体（sys_localization）。
//
// 与 I18nKeyUsageRecorder 同理：记录能力属于发布内核的依赖采集，
// 渲染桩不实现就只取译文，不强制。
type L10nUsageRecorder interface {
	UseL10nEntity(entityType, entityID string)
}

// RecordL10nEntity 把一次槽位读取登记成构建依赖事实。
func (c *RenderContext) RecordL10nEntity(entityType, entityID string) {
	if c == nil || c.usage == nil || entityType == "" || entityID == "" {
		return
	}
	if rec, ok := c.usage.(L10nUsageRecorder); ok {
		rec.UseL10nEntity(entityType, entityID)
	}
}

// RecordI18nKey 把一次取词登记成构建依赖事实。
func (c *RenderContext) RecordI18nKey(key string) {
	if c == nil || c.usage == nil || key == "" {
		return
	}
	if rec, ok := c.usage.(I18nKeyUsageRecorder); ok {
		rec.UseI18nKey(key)
	}
}

// SetChildViewBuilder 将子节点接回本次编译的节点入口；派生上下文随值继承它。
func (c *RenderContext) SetChildViewBuilder(buildView NodeViewFunc) {
	c.buildNodeView = buildView
}

// BuildChildren 按顺序构建子节点，并保留当前上下文中的作用域与 DOM 身份。
func (c *RenderContext) BuildChildren(nodes []*Node) ([]*NodeView, error) {
	if c == nil || c.buildNodeView == nil {
		return nil, errors.New("子节点视图入口未装配")
	}
	children := make([]*NodeView, 0, len(nodes))
	for _, node := range nodes {
		view, err := c.buildNodeView(node, false, c)
		if err != nil {
			return nil, err
		}
		children = append(children, view)
	}
	return children, nil
}

func (c *RenderContext) SetPanelRenderer(fn func(blockID string) (string, error)) {
	if c == nil {
		return
	}
	c.renderPanel = fn
}

func (c *RenderContext) RenderPanel(blockID string) (string, error) {
	if c == nil || c.renderPanel == nil {
		return "", nil
	}
	return c.renderPanel(blockID)
}

// SetComponentTemplateResolver 接入构建期主题组件模板覆盖链；传 nil 表示不覆盖。
func (c *RenderContext) SetComponentTemplateResolver(fn func(name string) string) {
	if c == nil {
		return
	}
	c.componentTemplate = fn
}

// ComponentTemplate 返回本次渲染实际使用的组件模板名：
// 未接入覆盖链时原样返回，不产生任何模板探测。
func (c *RenderContext) ComponentTemplate(name string) string {
	if c == nil || c.componentTemplate == nil {
		return name
	}
	return c.componentTemplate(name)
}

func (c *RenderContext) SetRefFailureHandler(fn func(RefFailure) error) {
	if c == nil {
		return
	}
	c.refFailure = fn
}

func (c *RenderContext) RefFailed(f RefFailure) error {
	if c == nil || c.refFailure == nil {
		return nil
	}
	return c.refFailure(f)
}

func (c *RenderContext) SetArchiveEntity(entityType, entityID string) {
	if c == nil {
		return
	}
	c.archiveEntityType = strings.TrimSpace(entityType)
	c.archiveEntityID = strings.TrimSpace(entityID)
}

func (c *RenderContext) ArchiveEntity() (entityType, entityID string) {
	if c == nil {
		return "", ""
	}
	return c.archiveEntityType, c.archiveEntityID
}

func (c *RenderContext) SetSiteLinkResolver(fn func(logicalPath string) string) {
	if c == nil {
		return
	}
	c.siteLinkResolver = fn
}

func (c *RenderContext) ResolveSiteLink(path string) string {
	if c == nil || c.siteLinkResolver == nil {
		return path
	}
	trimmed := strings.TrimSpace(path)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
		return path
	}

	if i := strings.Index(trimmed, ":"); i > 0 && !strings.Contains(trimmed[:i], "/") {
		return path
	}
	if !strings.HasPrefix(trimmed, "/") {
		return path
	}
	return c.siteLinkResolver(trimmed)
}

func SiteLinkOrSame(siteLink func(string) string, href string) string {
	if siteLink == nil {
		return href
	}
	return siteLink(href)
}

func (c *RenderContext) SetUsageRecorder(r UsageRecorder) {
	if c == nil {
		return
	}
	c.usage = r
}

func (c *RenderContext) UseMenu(kind string) {
	if c == nil || c.usage == nil {
		return
	}
	if k := strings.TrimSpace(kind); k != "" {
		c.usage.UseMenu(k)
	}
}

func (c *RenderContext) UseNavigation(navigationID string) {
	if c == nil || c.usage == nil {
		return
	}
	if id := strings.TrimSpace(navigationID); id != "" {
		c.usage.UseNavigation(id)
	}
}

func (c *RenderContext) UseBlock(blockID string) {
	if c == nil || c.usage == nil {
		return
	}
	if id := strings.TrimSpace(blockID); id != "" {
		c.usage.UseBlock(id)
	}
}

const (
	SiteSlotShop     = "shop"
	SiteSlotBlog     = "blog"
	SiteSlotCart     = "cart"
	SiteSlotCheckout = "checkout"
	SiteSlotAccount  = "account"
	SiteSlotLogin    = "login"
	SiteSlotRegister = "register"
	SiteSlotForgot   = "forgot"
	SiteSlotReset    = "reset"
	SiteSlotOrders   = "orders"
)

type CheckoutCountry struct {
	Code string

	Label string
}

type CheckoutInput struct {
	Countries []CheckoutCountry

	DefaultCountry string
}

// ProductDataSource 是商品数据的窄端口：只要求集合解析与字段目录，
// 业务模块在自己的 outbound/装配里适配到它。
type ProductDataSource interface {
	src.CollectionResolver
	src.CollectionSchemaProvider
	src.CollectionFilterOptionsProvider
}

// CommerceSettings 是编译期需要的商品展示口径：目录模式与新品标。
// 它来自工程设置，由商品模块实现，presentation 在已注入的商品数据源上探测；
// 探测不到时为零值（目录模式关、无新品标），与旧行为一致。
type CommerceSettings struct {
	CatalogMode  bool
	NewBadgeDays int
}

// CommerceSettingsProvider 由能提供商品展示口径的数据源实现（可选能力）。
type CommerceSettingsProvider interface {
	CommerceSettings(ctx context.Context, projectID string) (CommerceSettings, error)
}

// AssetVariant 是资产探测的中立结果：展示只需要 URL 与宽度。
type AssetVariant struct {
	URL            string
	Width          int
	Height         int
	OriginalWidth  int
	OriginalHeight int
}

// NodeRenderError 是模板执行失败时携带节点身份的渲染错误。
//
// 它只用于 Jet try/catch 的错误桥接：严格模式在节点包装模板的回调处抛出，
// 外层包装识别到该类型后原样重抛，避免错误被逐层改写成外层节点身份。
type NodeRenderError struct {
	NodeID string

	NodeType string

	Template string

	Err error
}

func (e *NodeRenderError) Error() string {
	if e == nil {
		return ""
	}
	msg := "节点 " + e.NodeID + " 渲染失败"
	if e.Template != "" {
		msg += "（模板 " + e.Template + "）"
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *NodeRenderError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// RenderFailureError 把 Jet catch 到的任意值转成可承载的 error。
func RenderFailureError(caught any) error {
	if err, ok := caught.(error); ok {
		return err
	}
	return fmt.Errorf("%v", caught)
}

// RenderFailureNodeError 识别已经携带节点身份的渲染失败。
func RenderFailureNodeError(caught any) (*NodeRenderError, bool) {
	switch value := caught.(type) {
	case *NodeRenderError:
		return value, true
	case error:
		var nodeErr *NodeRenderError
		if errors.As(value, &nodeErr) {
			return nodeErr, true
		}
	}
	return nil, false
}
