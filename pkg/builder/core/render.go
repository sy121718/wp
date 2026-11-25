package core

import (
	"context"
	"errors"
	"fmt"
	"strings"

	src "go_wp/pkg/builder/source"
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

	Block BlockResolver

	BlockStack []string

	Collection CollectionResolver

	Product ProductDataSource

	Navigation NavigationResolver

	ProjectID string

	usage UsageRecorder

	archiveEntityType string
	archiveEntityID   string

	siteLinkResolver func(logicalPath string) string

	CurrentPath string

	// Forms 只在严格发布编译时接入；派生渲染上下文共享本次实例身份。
	Forms *publish.FormRecorder

	RevealInherit string

	RevealDefaultEntrance string

	ImageDefaults ImageDefaults

	AssetProbe func(url string) []AssetVariant

	Lang string

	Translate func(key, fallback string) string

	ContentTranslate func(sourceText, contentContext string) string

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

type BlockResolver interface {
	ResolveBlockRoot(blockID string) ([]*Node, error)
}

// MaxBlockExpandDepth 是动作解析与渲染共用的块引用深度上限。
const MaxBlockExpandDepth = 32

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

// AssetVariant 是资产探测的中立结果：展示只需要 URL 与宽度。
type AssetVariant struct {
	URL   string
	Width int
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
