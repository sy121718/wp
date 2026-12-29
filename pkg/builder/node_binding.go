package builder

import (
	"fmt"
	"slices"
	"strings"

	"go_wp/pkg/builder/components/globalref"
	"go_wp/pkg/builder/components/text"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// ProductDescriptionBlockID 只展开当前商品的完整描述。摘要、纯文本、
// 指定其他商品的字段继续读富文本。快照和实时渲染共用同一判据。
func ProductDescriptionBlockID(node *core.Node, resolve func() (core.ContentResolver, error)) (string, error) {
	if node == nil || node.Type != text.Type || resolve == nil {
		return "", nil
	}
	b, bound := node.Bindings["text"]
	if !bound && len(node.Props) == 0 {
		return "", nil
	}
	if bound && (strings.TrimSpace(b.Field) != "product.description" || b.EntityID != "" || b.Before != "" || b.After != "") {
		return "", nil
	}
	var props struct {
		Mode    string        `json:"mode"`
		Excerpt int           `json:"excerpt"`
		Binding *text.Binding `json:"binding"`
	}
	if len(node.Props) != 0 {
		if err := json.Unmarshal(node.Props, &props); err != nil {
			return "", err
		}
	}
	if props.Mode == text.ModePlainText || props.Excerpt > 0 {
		return "", nil
	}
	if props.Binding != nil && props.Binding.Field != "" {
		if props.Binding.Field != "product.description" {
			return "", nil
		}
	} else if !bound {
		return "", nil
	}
	content, err := resolve()
	if err != nil || content == nil {
		return "", err
	}
	id, err := content.ResolveString("product.descriptionBlockId")
	return strings.TrimSpace(id), err
}

// 使用副本展开全局块，保留原节点的位置、交互和断点样式。空富文本的
// hideWhenEmpty 不应遮住已排版的描述，也不能把区块内容写回共享模板。
func descriptionReference(node *core.Node, ctx *core.RenderContext) (*core.Node, error) {
	if node.Type != text.Type || ctx == nil || ctx.Content == nil || inItemScope(ctx) {
		return node, nil
	}
	id, err := ProductDescriptionBlockID(node, func() (core.ContentResolver, error) { return ctx.Content, nil })
	if err != nil || id == "" {
		return node, err
	}
	var props struct {
		BlockID  string          `json:"blockId"`
		Advanced json.RawMessage `json:"advanced,omitempty"`
	}
	if len(node.Props) != 0 {
		if err := json.Unmarshal(node.Props, &props); err != nil {
			return nil, err
		}
	}
	props.BlockID = id
	raw, err := json.Marshal(props)
	if err != nil {
		return nil, err
	}
	ref := *node
	ref.Type, ref.Props = globalref.Type, raw
	ref.Bindings = remainingBindings(node.Bindings, []string{"text"})
	return &ref, nil
}

// applyNodeBindings 在编译期将节点级统一动态绑定（node.Bindings）解析并注入到克隆节点的 props 副本。
// 原始文档保持不变；若某绑定勾选了 HideWhenEmpty 且解析结果为空，则将副本节点 Hidden 置为 true。
func applyNodeBindings(node *core.Node, ctx *core.RenderContext) (*core.Node, []core.VariantBinding, error) {
	frozen, variants, _, err := applyNodeBindingsWithFrozen(node, ctx)
	return frozen, variants, err
}

// applyNodeBindingsWithFrozen 与 applyNodeBindings 同源，额外回报真正固化进 props 的键，
// 供「跟随模板 → 独立文档」的固化按需剥离绑定：没写进 props 的绑定不该被丢掉。
func applyNodeBindingsWithFrozen(node *core.Node, ctx *core.RenderContext) (*core.Node, []core.VariantBinding, []string, error) {
	if node == nil || len(node.Bindings) == 0 {
		return node, nil, nil, nil
	}
	keys := make([]string, 0, len(node.Bindings))
	for k := range node.Bindings {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	propsMap := map[string]any{}
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &propsMap); err != nil {
			return nil, nil, nil, fmt.Errorf("节点 %s props 解析失败: %w", node.ID, err)
		}
	}

	copied := *node
	changed := false
	frozenKeys := make([]string, 0, len(keys))
	// variant 联动标记：绑定具体商品实体的价格/划线价/SKU/主图时，渲染出的元素带上 data-sky-variant-*，
	// 访客端收到 sky:variant-change 后原地替换。
	var variants []core.VariantBinding

	for _, propKey := range keys {
		b := node.Bindings[propKey]
		field := strings.TrimSpace(b.Field)
		if field == "" {
			continue
		}
		var (
			val string
			err error
		)
		entityID := strings.TrimSpace(b.EntityID)
		if entityID != "" {
			if ctx == nil {
				return nil, nil, nil, fmt.Errorf("%w，无法解析绑定 %q", core.ErrContentResolverRequired, field)
			}
			val, err = ctx.ResolveEntityField(b.EntityType, entityID, field)
			if err == nil {
				// 绑定属性取被绑定实体的已审译文，组件不重复生成该属性的槽位。
				val = ctx.BindL10n(b.EntityType, entityID, field, val)
			}
		} else {
			if ctx == nil || ctx.Content == nil {
				return nil, nil, nil, fmt.Errorf("%w，无法解析绑定 %q", core.ErrContentResolverRequired, field)
			}
			val, err = ctx.Content.ResolveString(field)
		}
		if err != nil {
			return nil, nil, nil, fmt.Errorf("节点 %s 解析字段 %q 失败: %w", node.ID, field, err)
		}
		// 商品详情页绑定的是当前实体（没有 entityID），字段前缀就是实体类型；
		// 集合项内的绑定不参与页面级联动，否则详情页的相关商品卡片会跟着当前规格一起换价。
		if !inItemScope(ctx) {
			label := field
			if idx := strings.LastIndexByte(field, '.'); idx >= 0 {
				label = field[idx+1:]
			}
			entityType := strings.TrimSpace(b.EntityType)
			if entityType == "" {
				if idx := strings.IndexByte(field, '.'); idx > 0 {
					entityType = field[:idx]
				}
			}
			if vf := core.VariantFieldOf(entityType, label); vf != "" {
				variants = append(variants, core.VariantBinding{Field: vf, Before: b.Before, After: b.After})
			}
		}

		if isKVTableOrListBinding(node.Type, propKey) {
			kvChanged, kvFrozen := applyKVBinding(&copied, propsMap, propKey, b, val)
			if kvChanged {
				changed = true
			}
			if kvFrozen {
				frozenKeys = append(frozenKeys, propKey)
			}
			continue
		}

		if strings.TrimSpace(val) == "" {
			if b.HideWhenEmpty {
				// 空值 + 隐藏：渲染期靠绑定再判一次，所以固化不剥离这条绑定，
				// 否则固化后的文档在下次编译时会被判成「未配置内容」。
				copied.Hidden = true
				continue
			}
			if b.Fallback == "" {
				// 值为空又没有兜底：这一条既不写 props 也不改可见性，
				// 绑定留着，固化时也就不该把它剥掉。
				continue
			}
			setBoundPropValue(propsMap, node.Type, propKey, b.Fallback)
			changed = true
			frozenKeys = append(frozenKeys, propKey)
			continue
		}

		setBoundPropValue(propsMap, node.Type, propKey, b.Before+val+b.After)
		changed = true
		frozenKeys = append(frozenKeys, propKey)
	}

	if changed {
		raw, err := json.Marshal(propsMap)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("节点 %s 注入动态属性失败: %w", node.ID, err)
		}
		copied.Props = raw
	}
	return &copied, variants, frozenKeys, nil
}

func setBoundPropValue(props map[string]any, nodeType, path, value string) {
	if props == nil || path == "" {
		return
	}
	parts := strings.Split(path, ".")
	cur := props
	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}
		cur = next
	}
	leaf := parts[len(parts)-1]
	// core.image 的 src 字段采用 {desktop, tablet, mobile} 响应式结构；写入 desktop 让三端自然继承。
	if existing, ok := cur[leaf].(map[string]any); ok {
		if _, hasDesktop := existing["desktop"]; hasDesktop || (nodeType == "core.image" && path == "src") {
			existing["desktop"] = value
			return
		}
	}
	if nodeType == "core.image" && path == "src" {
		cur[leaf] = map[string]any{"desktop": value}
		return
	}
	cur[leaf] = value
}

type kvPair struct {
	Label string
	Value string
}

func isKVTableOrListBinding(nodeType, propKey string) bool {
	return (nodeType == "core.table" && propKey == "rows") || (nodeType == "core.list" && propKey == "items")
}

// applyKVBinding 把实体输出的 kv[] JSON（同时兼容 [{"label","value"}] 与 [{"name","values"}]）
// 映射为 core.table 的 [][]string rows 或 core.list 的 items；空数组时遵循 HideWhenEmpty。
func applyKVBinding(copied *core.Node, propsMap map[string]any, propKey string, b core.PropBinding, raw string) (changed, frozen bool) {
	pairs, ok := parseKVRows(raw)
	if !ok || len(pairs) == 0 {
		if b.HideWhenEmpty {
			copied.Hidden = true
		}
		return false, false
	}
	if propKey == "rows" {
		rows := make([][]string, len(pairs))
		for i, p := range pairs {
			rows[i] = []string{p.Label, p.Value}
		}
		propsMap["rows"] = rows
		if !hasNonEmptyStringSlice(propsMap["headers"]) {
			propsMap["headers"] = []string{"属性", "值"}
		}
		return true, true
	}
	defaultIcon := firstListItemIcon(propsMap["items"])
	items := make([]map[string]any, len(pairs))
	for i, p := range pairs {
		text := p.Label
		if p.Value != "" {
			if text != "" {
				text += "：" + p.Value
			} else {
				text = p.Value
			}
		}
		item := map[string]any{
			"id":   fmt.Sprintf("kv-%d", i+1),
			"text": text,
		}
		if defaultIcon != "" {
			item["icon"] = defaultIcon
		}
		items[i] = item
	}
	propsMap["items"] = items
	return true, true
}

func parseKVRows(raw string) ([]kvPair, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false
	}
	var items []struct {
		Label  string   `json:"label"`
		Value  string   `json:"value"`
		Name   string   `json:"name"`
		Values []string `json:"values"`
	}
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, false
	}
	out := make([]kvPair, 0, len(items))
	for _, it := range items {
		label := strings.TrimSpace(it.Label)
		val := strings.TrimSpace(it.Value)
		if label == "" && it.Name != "" {
			label = strings.TrimSpace(it.Name)
		}
		if val == "" && len(it.Values) > 0 {
			parts := make([]string, 0, len(it.Values))
			for _, v := range it.Values {
				if s := strings.TrimSpace(v); s != "" {
					parts = append(parts, s)
				}
			}
			val = strings.Join(parts, " / ")
		}
		if label == "" && val == "" {
			continue
		}
		out = append(out, kvPair{Label: label, Value: val})
	}
	return out, true
}

func hasNonEmptyStringSlice(v any) bool {
	switch s := v.(type) {
	case []string:
		return len(s) > 0
	case []any:
		return len(s) > 0
	default:
		return false
	}
}

func firstListItemIcon(v any) string {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return "check"
	}
	first, ok := arr[0].(map[string]any)
	if !ok {
		return "check"
	}
	icon, _ := first["icon"].(string)
	if strings.TrimSpace(icon) == "" {
		return "check"
	}
	return icon
}

// inItemScope 判断当前渲染上下文是否处在集合项内（ItemScope 由集合循环注入）。
func inItemScope(ctx *core.RenderContext) bool {
	if ctx == nil || ctx.Content == nil {
		return false
	}
	if _, ok := ctx.Content.(core.ItemScope); ok {
		return true
	}
	_, ok := ctx.Content.(*core.ItemScope)
	return ok
}
