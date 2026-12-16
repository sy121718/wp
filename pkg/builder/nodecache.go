package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/cache"
	"go_wp/pkg/i18n"
	jsonx "go_wp/pkg/jsonx"
)

// CompiledNodeArtifact 封存一个根节点的**全部**编译副作用。
//
// 只缓存 HTML 是不够的：组件渲染同时会往 CSS 桶里加规则、往特征集里登记
// data-* 事实、往依赖采集器里记录菜单/导航/区块/词条，命中缓存时必须把这
// 四类副作用一并回填，否则会出现「HTML 命中了但 CSS/JS 丢了」。
type CompiledNodeArtifact struct {
	HTML     string
	CSS      []core.CSSRule
	Features []core.FeatureEntry
	Usage    []NodeUsageFact
	Tag      string
	IsSlot   bool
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

// nodeArtifactKey 由节点身份与编译上下文共同决定。
//
// nodeID 必须进键：带唯一 DOM ID 的产物不能在两个节点之间共用。
// themeDigest / lang / projectID 同样进键：换了主题、语言或工程就是另一份产物。
func nodeArtifactKey(node *core.Node, cfg *compileConfig, lang, themeDigest, blockDigest, contextDigest string) string {
	if node == nil {
		return ""
	}
	h := sha256.New()
	write := func(parts ...string) {
		for _, p := range parts {
			h.Write([]byte(p))
			h.Write([]byte{0})
		}
	}
	write("v2", node.Type, node.ID, themeDigest, lang, cfg.projectID, blockDigest, contextDigest)
	write(strconv.FormatBool(cfg.mode == CompileModePublish))
	write(string(node.Props))
	if len(node.Actions) > 0 {
		write("actions", actionDigest(node))
	}
	if len(node.Bindings) > 0 {
		write("bindings", bindingDigest(node))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// actionDigest 用稳定顺序把动作表折成一行。动作目标里的 URL/参数变化会改变产物。
func actionDigest(node *core.Node) string {
	keys := make([]string, 0, len(node.Actions))
	for key := range node.Actions {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, key := range keys {
		target := node.Actions[key]
		sb.WriteString(key)
		sb.WriteByte('=')
		sb.WriteString(string(target.Kind))
		sb.WriteByte('|')
		sb.WriteString(target.PageID)
		sb.WriteByte('|')
		sb.WriteString(target.InstanceID)
		sb.WriteByte('|')
		sb.WriteString(target.NodeID)
		sb.WriteByte('|')
		sb.WriteString(target.PartKey)
		sb.WriteByte('|')
		sb.WriteString(target.URL)
		sb.WriteByte('|')
		sb.WriteString(strconv.FormatBool(target.NewTab))
		sb.WriteByte(';')
	}
	return sb.String()
}

// bindingDigest 同理：绑定目标变了，渲染结果就变了。
func bindingDigest(node *core.Node) string {
	keys := make([]string, 0, len(node.Bindings))
	for key := range node.Bindings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, key := range keys {
		b := node.Bindings[key]
		sb.WriteString(key)
		sb.WriteByte('=')
		sb.WriteString(b.Field)
		sb.WriteByte('|')
		sb.WriteString(b.EntityType)
		sb.WriteByte('|')
		sb.WriteString(b.EntityID)
		sb.WriteByte('|')
		sb.WriteString(b.Before)
		sb.WriteByte('|')
		sb.WriteString(b.After)
		sb.WriteByte('|')
		sb.WriteString(b.Fallback)
		sb.WriteByte('|')
		sb.WriteString(strconv.FormatBool(b.HideWhenEmpty))
		sb.WriteByte(';')
	}
	return sb.String()
}

// themeDigestOf 把主题设置折成摘要：主题改一个色值也必须换键。
func themeDigestOf(theme *ThemeSettings) string {
	if theme == nil {
		return ""
	}
	raw, err := jsonx.Marshal(theme)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

// themeDigestOfNode 按节点实际消费的主题事实取摘要：模板覆盖主题 ID、图片默认值与
// 滚动入场默认值；颜色/字体/按钮等经全局 CSS 变量输出，不导致节点产物失效。
func themeDigestOfNode(theme *ThemeSettings, node *core.Node) string {
	if theme == nil {
		return ""
	}
	h := sha256.New()
	write := func(parts ...string) {
		for _, p := range parts {
			h.Write([]byte(p))
			h.Write([]byte{0})
		}
	}
	write("theme-node-v1", theme.GetThemeID(), strconv.FormatBool(theme.LazyLoadEnabled()),
		strconv.FormatBool(theme.SkeletonEnabled()), theme.RevealInheritOf(), theme.RevealDefaultEntranceOf())
	if node != nil {
		write(node.Type)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// replayNodeArtifact 把缓存条目里的副作用回填到本次编译的累积器上。
//
// CSS 走 AddRule 而非直接拼接：这样去重表 seen 与真渲染保持同一套语义，
// 顺序也落在同一位置，最终字节与未命中缓存的路径一致。
func replayNodeArtifact(b *core.CSSBuckets, features *core.FeatureSet, ctx *core.RenderContext, artifact *CompiledNodeArtifact) {
	for _, rule := range artifact.CSS {
		b.AddRule(rule)
	}
	for _, entry := range artifact.Features {
		features.AddEntry(entry)
	}
	for _, fact := range artifact.Usage {
		replayUsageFact(ctx, fact)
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

// nodeCacheEligible 判断根节点是否可进节点级缓存：
// 显式 Cacheable 组件，或纯静态（无绑定/动作、子树全部可缓存）的 container 子树。
func nodeCacheEligible(node *core.Node) bool {
	if node == nil || len(node.Bindings) > 0 || len(node.Actions) > 0 {
		return false
	}
	if core.CachePolicyOf(node.Type).Cacheable {
		return true
	}
	if node.Type != "core.container" {
		return false
	}
	for _, child := range node.Children {
		if !nodeCacheEligible(child) {
			return false
		}
	}
	return true
}

// nodeCacheContextDigest 把当前编译上下文里会影响节点结果的动态事实折进缓存键：
// 已审译文快照摘要、系统词条版本，以及节点动态绑定字段解析出的真实值。
func nodeCacheContextDigest(ctx *core.RenderContext, node *core.Node, cfg *compileConfig, lang string) string {
	h := sha256.New()
	write := func(v string) { h.Write([]byte(v)); h.Write([]byte{0}) }
	if cfg != nil && cfg.l10n != nil {
		write(cfg.l10n.Digest)
	}
	write(i18n.Revision())
	write(lang)
	if node != nil && len(node.Bindings) > 0 {
		keys := make([]string, 0, len(node.Bindings))
		for key := range node.Bindings {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			b := node.Bindings[key]
			write(key)
			write(b.Field)
			write(b.EntityType)
			write(b.EntityID)
			if ctx != nil && ctx.Content != nil && strings.TrimSpace(b.Field) != "" {
				if value, err := ctx.Content.ResolveString(b.Field); err == nil {
					write(value)
				} else {
					write("\x00err:" + err.Error())
				}
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// renderRootCached 在 NodeViewOf + CompileCSS + renderView 的完整截点上做节点级缓存：
// 未命中采集全部副作用并封存；命中回填 HTML、CSS、特征、依赖事实与根标签。
func renderRootCached(
	cfg *compileConfig,
	ctx *core.RenderContext,
	node *core.Node,
	themeDigest string,
	buckets *core.CSSBuckets,
	features *core.FeatureSet,
	lang string,
) (rootView, string, *CompiledNodeArtifact, string, error) {
	if node == nil {
		return rootView{}, "", nil, "", nil
	}
	cacheable := cfg != nil && cfg.nodeCache != nil && nodeCacheEligible(node)
	var key string
	if cacheable {
		key = nodeArtifactKey(node, cfg, lang, themeDigest, "", nodeCacheContextDigest(ctx, node, cfg, lang))
		if artifact, ok := cfg.nodeCache.Get(key); ok && artifact != nil {
			replayNodeArtifact(buckets, features, ctx, artifact)
			rv := rootView{tag: artifact.Tag, isSlot: artifact.IsSlot}
			return rv, artifact.HTML, artifact, key, nil
		}
	}

	cssMark := buckets.Mark()
	featureMark := features.Mark()
	var recorder *nodeUsageRecorder
	if cacheable {
		recorder = newNodeUsageRecorder(cfg.usage)
		ctx.SetUsageRecorder(recorder)
	}
	view, err := NodeViewOf(node, true, ctx)
	if err != nil {
		if recorder != nil {
			ctx.SetUsageRecorder(cfg.usage)
		}
		return rootView{}, "", nil, key, err
	}
	var buf strings.Builder
	renderErr := renderView(cfg.set, ctx, view, &buf)
	if recorder != nil {
		ctx.SetUsageRecorder(cfg.usage)
	}
	if renderErr != nil {
		return rootView{}, "", nil, key, renderErr
	}
	tag := strings.ToLower(strings.TrimSpace(view.Tag))
	isSlot := isLayoutSlotNode(node)
	html := buf.String()
	var artifact *CompiledNodeArtifact
	if cacheable {
		artifact = &CompiledNodeArtifact{
			HTML: html, CSS: buckets.RulesSince(cssMark), Features: features.EntriesSince(featureMark),
			Usage: recorder.Captured(), Tag: tag, IsSlot: isSlot,
		}
		cfg.nodeCache.Put(key, artifact)
	}
	return rootView{view: view, tag: tag, isSlot: isSlot}, html, artifact, key, nil
}
