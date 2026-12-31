package builder

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"
	"sync/atomic"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/cache"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	jet "go_wp/pkg/view/engine"
)

// CompiledNodeArtifact 封存一个根节点的**全部**编译副作用。
//
// 只缓存 HTML 是不够的：组件渲染同时会往 CSS 桶里加规则、往特征集里登记
// data-* 事实、往依赖采集器里记录菜单/导航/区块/词条，命中缓存时必须把这
// 四类副作用一并回填，否则会出现「HTML 命中了但 CSS/JS 丢了」。
type CompiledNodeArtifact struct {
	HTML      string
	CSS       []core.CSSRule
	Keyframes []string
	Features  []core.FeatureEntry
	Usage     []NodeUsageFact
	Tag       string
	IsSlot    bool
}

// NodeUsageFact 是一条构建依赖事实（菜单 / 导航 / 区块 / 词条 / 内容槽位）。
type NodeUsageFact struct {
	Kind string
	Name string
}

// NodeUsageFact 的 Kind 取值。
const (
	NodeUsageMenu       = "menu"
	NodeUsageNavigation = "navigation"
	NodeUsageBlock      = "block"
	NodeUsageI18nKey    = "i18n"
	NodeUsageL10nEntity = "l10n"
	NodeUsageAction     = "action"
)

// NodeArtifactCache 是节点级产物缓存的最小契约（便于注入真实缓存或测试桩）。
type NodeArtifactCache interface {
	Get(key string) (*CompiledNodeArtifact, bool)
	Put(key string, artifact *CompiledNodeArtifact)
}

// NodeCacheCounters 暴露命中统计（可选实现）。
type NodeCacheCounters interface {
	Hits() int64
	Misses() int64
	Stores() int64
}

// NewMemoryNodeCache 用进程内 LocalCache 建一个节点产物缓存。
//
// capacity 是条目上限；0 或负数按 1024 处理。
func NewMemoryNodeCache(capacity int) NodeArtifactCache {
	if capacity <= 0 {
		capacity = 1024
	}
	return &localNodeCache{
		store: cache.NewLocalCache[string, *CompiledNodeArtifact](
			cache.LocalOptions[string, *CompiledNodeArtifact]{Capacity: capacity},
		),
	}
}

type localNodeCache struct {
	store  *cache.LocalCache[string, *CompiledNodeArtifact]
	hits   atomic.Int64
	misses atomic.Int64
	stores atomic.Int64
}

func (c *localNodeCache) Get(key string) (*CompiledNodeArtifact, bool) {
	artifact, ok := c.store.Get(key)
	if !ok || artifact == nil {
		c.misses.Add(1)
		return nil, false
	}
	c.hits.Add(1)
	return artifact, true
}

func (c *localNodeCache) Put(key string, artifact *CompiledNodeArtifact) {
	if artifact == nil {
		return
	}
	c.stores.Add(1)
	c.store.Set(key, artifact)
}

// Hits 返回命中次数。
func (c *localNodeCache) Hits() int64 { return c.hits.Load() }

// Misses 返回未命中次数。
func (c *localNodeCache) Misses() int64 { return c.misses.Load() }

// Stores 返回写入次数。
func (c *localNodeCache) Stores() int64 { return c.stores.Load() }

// 页面级上下文只算一次。仅内嵌模板集在进程内固定，外部模板可能随请求值或磁盘文件变化。
func nodeCacheScope(cfg *compileConfig, ctx *core.RenderContext, css *core.CSSBuckets, features *core.FeatureSet) []byte {
	if cfg.nodeCache == nil || cfg.mode != CompileModePublish || ctx.L10n != nil || ctx.AllowIncomplete ||
		ctx.CanvasSlotFrames || inItemScope(ctx) || !ctx.PrimaryCopy() || len(ctx.BlockStack) != 0 || ctx.CSS != css || ctx.Features != features ||
		len(ctx.IncompleteNodes) != 0 {
		return nil
	}
	if _, ok := cfg.set.LookupGlobal(core.EmbeddedComponentSetKey); !ok {
		return nil
	}
	entity := ctx.CurrentEntity()
	return appendNodeKeyFields(make([]byte, 0, 1024), "static-node-v3",
		cfg.projectID, ctx.ProjectID, cfg.siteID, cfg.siteName, cfg.siteBaseURL, ctx.CurrentPath,
		ctx.Lang, i18n.Revision(), entity.Type, entity.ID,
		cfg.theme.GetThemeID(), ctx.RevealInherit, ctx.RevealDefaultEntrance, ctx.MotionDefaults.Profile, ctx.MotionDefaults.Hover, ctx.MotionDefaults.Active,
		strconv.FormatBool(ctx.ImageDefaults.LazyLoad), strconv.FormatBool(ctx.ImageDefaults.Skeleton))
}

func appendNodeKeyFields(buf []byte, values ...string) []byte {
	for _, value := range values {
		buf = binary.AppendUvarint(buf, uint64(len(value)))
		buf = append(buf, value...)
	}
	return buf
}

// 静态根按有序树编码。每项变长字段都有长度，子节点个数界定树形，避免分隔符与树形歧义。
// 只接受已核对过模板与视图的组件。旧式 props.binding 不在 node.Bindings 中，也必须排除。
func appendStaticNode(buf []byte, node *core.Node, ctx *core.RenderContext) ([]byte, int) {
	if node == nil || len(node.Bindings) != 0 || len(node.Actions) != 0 || len(buf)+len(node.Props) > maxNodeArtifactSize {
		return nil, 0
	}
	switch node.Type {
	case "core.container", "core.heading", "core.text":
		var inputs struct {
			Advanced struct {
				Interaction struct {
					Tracks []struct {
						Stagger int `json:"staggerMs"`
					} `json:"animationTracks"`
				} `json:"interaction"`
			} `json:"advanced"`
			Text    string    `json:"text"`
			Binding *struct{} `json:"binding"`
			LinkURL string    `json:"linkUrl"`
			Drawer  struct {
				Enabled bool `json:"enabled"`
			} `json:"drawer"`
			Visual struct {
				Image  *struct{} `json:"bgImage"`
				Video  *struct{} `json:"bgVideo"`
				Poster *struct{} `json:"bgVideoPoster"`
				Slides *struct{} `json:"bgSlides"`
			} `json:"visual"`
		}
		if len(node.Props) != 0 {
			if err := json.Unmarshal(node.Props, &inputs); err != nil {
				return nil, 0
			}
		}
		// 普通根仍可在重排后复用。子节点的顺序已经在有序树缓存键中。
		for _, track := range inputs.Advanced.Interaction.Tracks {
			if track.Stagger > 0 {
				buf = appendNodeKeyFields(buf, "stagger", strconv.Itoa(ctx.MotionIndex))
				break
			}
		}
		// 富文本的链接与媒体在构建时按站点和上传域名归一，保留实时解析。
		if node.Type == "core.text" && strings.Contains(inputs.Text, "<") {
			return nil, 0
		}
		v := inputs.Visual
		if inputs.Binding != nil || inputs.LinkURL != "" || inputs.Drawer.Enabled || v.Image != nil || v.Video != nil || v.Poster != nil || v.Slides != nil {
			return nil, 0
		}
	case "core.divider", "core.spacer":
	default:
		return nil, 0
	}
	if node.Type != "core.container" && (len(node.Children) != 0 || !core.CachePolicyOf(node.Type).Cacheable) {
		return nil, 0
	}
	name := strings.TrimPrefix(node.Type, "core.")
	if ctx.ComponentTemplate(name) != name {
		return nil, 0
	}
	buf = appendNodeKeyFields(buf, node.Type, node.ID, node.Name, strconv.FormatBool(node.Hidden), strconv.FormatBool(node.Locked))
	buf = binary.AppendUvarint(buf, uint64(len(node.Props)))
	buf = append(buf, node.Props...)
	buf = binary.AppendUvarint(buf, uint64(len(node.Children)))
	count := 1
	for _, child := range node.Children {
		var added int
		buf, added = appendStaticNode(buf, child, ctx)
		if added == 0 {
			return nil, 0
		}
		count += added
	}
	return buf, count
}

const maxNodeArtifactSize = 64 << 10

func (a *CompiledNodeArtifact) canStore() bool {
	// 严格发布也会预取错误占位词，只有渲染失败时才可能用到，成功页照常回放这条依赖。
	for _, fact := range a.Usage {
		if fact.Kind != NodeUsageI18nKey || fact.Name != "wbPrevIncomp" {
			return false
		}
	}
	size := cap(a.Usage)*32 + len(a.HTML) + len(a.Tag) + cap(a.CSS)*48 + cap(a.Features)*32 + cap(a.Keyframes)*16
	for _, rule := range a.CSS {
		size += len(rule.Rule) + len(rule.Name)
	}
	for _, feature := range a.Features {
		size += len(feature.Name)
	}
	return size <= maxNodeArtifactSize
}

// replayNodeVisuals 将独立采集的样式和特征回填到页面。
//
// CSS 走 AddRule 而非直接拼接：这样去重表 seen 与真渲染保持同一套语义，
// 顺序也落在同一位置，最终字节与未命中缓存的路径一致。
func replayNodeVisuals(b *core.CSSBuckets, features *core.FeatureSet, artifact *CompiledNodeArtifact) {
	for _, name := range artifact.Keyframes {
		b.NeedKeyframes(name)
	}
	for _, rule := range artifact.CSS {
		b.AddRule(rule)
	}
	for _, entry := range artifact.Features {
		features.AddEntry(entry)
	}

}

// replayUsageFact 把一条依赖事实交回页面级采集器。
func replayUsageFact(ctx *core.RenderContext, fact NodeUsageFact) {
	if ctx == nil {
		return
	}
	switch fact.Kind {
	case NodeUsageMenu:
		ctx.UseMenu(fact.Name)
	case NodeUsageNavigation:
		ctx.UseNavigation(fact.Name)
	case NodeUsageBlock:
		ctx.UseBlock(fact.Name)
	case NodeUsageI18nKey:
		ctx.RecordI18nKey(fact.Name)
	case NodeUsageL10nEntity:
		entityType, entityID, ok := strings.Cut(fact.Name, "\x00")
		if ok {
			ctx.RecordL10nEntity(entityType, entityID)
		}
	case NodeUsageAction:
		kind, id, ok := strings.Cut(fact.Name, "\x00")
		if ok {
			ctx.UseActionTarget(core.ActionKind(kind), id)
		}
	}
}

// nodeUsageRecorder 为一个节点录制依赖事实，并把事实照旧转发给页面级采集器。
//
// 只截取不转发会让页面级依赖清单缺条目（发布后无法精准失效）；
// 只转发不截取则缓存命中时这份清单整段丢失。两者必须同时做。
type nodeUsageRecorder struct {
	page  core.UsageRecorder
	facts []NodeUsageFact
}

func newNodeUsageRecorder(page core.UsageRecorder) *nodeUsageRecorder {
	return &nodeUsageRecorder{page: page}
}

// UseMenu 记录并转发菜单依赖。
func (r *nodeUsageRecorder) UseMenu(kind string) {
	if kind = strings.TrimSpace(kind); kind == "" {
		return
	}
	r.facts = append(r.facts, NodeUsageFact{Kind: NodeUsageMenu, Name: kind})
	if r.page != nil {
		r.page.UseMenu(kind)
	}
}

// UseNavigation 记录并转发导航依赖。
func (r *nodeUsageRecorder) UseNavigation(navigationID string) {
	if navigationID = strings.TrimSpace(navigationID); navigationID == "" {
		return
	}
	r.facts = append(r.facts, NodeUsageFact{Kind: NodeUsageNavigation, Name: navigationID})
	if r.page != nil {
		r.page.UseNavigation(navigationID)
	}
}

// UseBlock 记录并转发全局区块依赖。
func (r *nodeUsageRecorder) UseBlock(blockID string) {
	if blockID = strings.TrimSpace(blockID); blockID == "" {
		return
	}
	r.facts = append(r.facts, NodeUsageFact{Kind: NodeUsageBlock, Name: blockID})
	if r.page != nil {
		r.page.UseBlock(blockID)
	}
}

// UseI18nKey 记录并转发词条依赖（页面级采集器未实现该能力时只记录）。
func (r *nodeUsageRecorder) UseI18nKey(key string) {
	if key = strings.TrimSpace(key); key == "" {
		return
	}
	r.facts = append(r.facts, NodeUsageFact{Kind: NodeUsageI18nKey, Name: key})
	if rec, ok := r.page.(core.I18nKeyUsageRecorder); ok {
		rec.UseI18nKey(key)
	}
}

// UseL10nEntity 记录并转发内容槽位依赖。
func (r *nodeUsageRecorder) UseL10nEntity(entityType, entityID string) {
	if entityType == "" || entityID == "" {
		return
	}
	r.facts = append(r.facts, NodeUsageFact{Kind: NodeUsageL10nEntity, Name: entityType + "\x00" + entityID})
	if rec, ok := r.page.(core.L10nUsageRecorder); ok {
		rec.UseL10nEntity(entityType, entityID)
	}
}

// UseActionTarget 记录并转发动作目标依赖。
func (r *nodeUsageRecorder) UseActionTarget(kind core.ActionKind, id string) {
	if id = strings.TrimSpace(id); id == "" {
		return
	}
	r.facts = append(r.facts, NodeUsageFact{Kind: NodeUsageAction, Name: string(kind) + "\x00" + id})
	if rec, ok := r.page.(core.ActionTargetUsageRecorder); ok {
		rec.UseActionTarget(kind, id)
	}
}

// Captured 返回录制到的依赖事实（调用方不应修改切片内容）。
func (r *nodeUsageRecorder) Captured() []NodeUsageFact {
	if r == nil {
		return nil
	}
	return r.facts
}

// 每棵静态子树单独收集副作用。页面桶可能已由前一个根登记相同的规则或特征，
// 直接截取页面增量会导致前一个根被删除后，命中的静态子树缺少公共样式或特征。
func renderRoot(cfg *compileConfig, ctx *core.RenderContext, node *core.Node, scope []byte) (rootView, string, error) {
	if scope == nil {
		return renderRootView(cfg.set, ctx, node)
	}
	if ctx.MotionDefaults.Profile != "" {
		scope = appendNodeKeyFields(scope, strconv.Itoa(min(ctx.MotionIndex, 3)))
	}
	raw, count := appendStaticNode(scope, node, ctx)
	if count == 0 {
		return renderRootView(cfg.set, ctx, node)
	}
	sum := sha256.Sum256(raw)
	key := hex.EncodeToString(sum[:])
	if artifact, ok := cfg.nodeCache.Get(key); ok && artifact != nil {
		for range count {
			if err := ctx.NodeBudget.Take(); err != nil {
				return rootView{}, "", err
			}
		}
		replayNodeVisuals(ctx.CSS, ctx.Features, artifact)
		for _, fact := range artifact.Usage {
			replayUsageFact(ctx, fact)
		}
		return rootView{tag: artifact.Tag, isSlot: artifact.IsSlot}, artifact.HTML, nil
	}

	local := *ctx
	local.CSS = core.NewCSSBuckets()
	local.Features = core.NewFeatureSet()
	usage := newNodeUsageRecorder(cfg.usage)
	local.SetUsageRecorder(usage)
	claimed := ctx.HeroImageClaimed != nil && *ctx.HeroImageClaimed
	root, html, err := renderRootView(cfg.set, &local, node)
	if err != nil {
		return rootView{}, "", err
	}
	artifact := &CompiledNodeArtifact{
		HTML: html, CSS: local.CSS.RulesSince(core.CSSMark{}), Keyframes: local.CSS.RequiredKeyframes(),
		Features: local.Features.EntriesSince(core.FeatureMark{}), Usage: usage.Captured(),
		Tag: root.tag, IsSlot: root.isSlot,
	}
	replayNodeVisuals(ctx.CSS, ctx.Features, artifact)
	// 将来组件改为消费动态依赖或参与首屏提名时，仍然沿实际路径逐次渲染。
	if (ctx.HeroImageClaimed == nil || claimed == *ctx.HeroImageClaimed) && artifact.canStore() {
		cfg.nodeCache.Put(key, artifact)
	}
	return root, html, nil
}

func renderRootView(set *jet.Set, ctx *core.RenderContext, node *core.Node) (rootView, string, error) {
	view, err := NodeViewOf(node, true, ctx)
	if err != nil {
		return rootView{}, "", err
	}
	var buf strings.Builder
	if err := renderView(set, ctx, view, &buf); err != nil {
		return rootView{}, "", err
	}
	return rootView{tag: strings.ToLower(strings.TrimSpace(view.Tag)), isSlot: isLayoutSlotNode(node)}, buf.String(), nil
}
