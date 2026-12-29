package collectionloop

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

// View 是模板消费的视图事实：空态判定、分页切分与逐项的子节点视图组。
//
// 子节点已在复制上下文里渲染完，父节点不再带 Children，
// 否则模板会把第一项的绑定数据当成全局数据再渲染一遍。
type View struct {
	Stagger bool
	Empty   bool

	HideEmpty bool

	// EmptyNodes 是 EmptyMode=node 时的空态子节点视图（取第二个子节点）。
	EmptyNodes []*core.NodeView

	EmptyText string

	// Sample 表示当前项是画布样本：没有真实数据集时给作者看的占位结构。
	Sample bool

	// Pages 非空表示按 PageSize 切成多页，页码用 #锚点 切换，无需脚本。
	Pages []LoopPage

	// ItemNodes 是单页模式的循环项；分页模式为 nil。
	ItemNodes [][]*core.NodeView

	// FilterEndpoint / TargetID 仅在作者显式配置外部筛选接口时填充，用于按页增强，浏览器历史由原生锚点负责。
	FilterEndpoint string
	TargetID       string
}

// DeclareFeatures 仅在确实输出动态页码时选择增强脚本。
func (v View) DeclareFeatures() (attrs, classes []string) {
	if len(v.Pages) > 0 {
		classes = []string{"pagination-pages"}
		if v.FilterEndpoint != "" {
			attrs = []string{"data-loop-page"}
		}
	}
	return attrs, classes
}

// LoopPage 是一页的锚点、页码文案与已渲染的项。
type LoopPage struct {
	Anchor string

	Label string

	EndpointURL string

	Nodes [][]*core.NodeView
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, err
	}

	// 约定：第一个子节点是循环体，第二个（可选）是空态模板。
	body := node.Children
	var emptyTemplate []*core.Node
	if len(body) > 1 {
		body, emptyTemplate = body[:1], body[1:]
	}

	items, err := resolveItems(&p, ctx)
	if err != nil {
		return nil, err
	}
	// 画布与预览在数据集为空时给样本项：否则循环体在编辑器里直接是空态，
	// 作者点不到子节点、也看不到重复后的结构。发布模式仍按真实数据（可能为空态）。
	sample := len(items) == 0 && len(body) > 0 && ctx.CanvasSlotFrames
	if sample {
		items = sampleLoopItems()
	}

	itemNodes := make([][]*core.NodeView, 0, len(items))
	if len(body) > 0 {
		prefix := itemPrefixOf(&p)
		for index, item := range items {
			group, berr := ctx.BuildItem(node, body, index, prefix, item)
			if berr != nil {
				return nil, berr
			}
			itemNodes = append(itemNodes, group)
		}
	}

	empty := len(itemNodes) == 0
	view := View{
		Stagger:   ctx.CompileItemStagger(node, p.Advanced.Interaction),
		Empty:     empty,
		HideEmpty: empty && strings.TrimSpace(p.EmptyMode) == EmptyModeHide,
		EmptyText: emptyTextOf(&p),
		Sample:    sample,
	}
	if empty && strings.TrimSpace(p.EmptyMode) == EmptyModeNode && len(emptyTemplate) > 0 {
		nodes, berr := ctx.BuildChildren(emptyTemplate)
		if berr != nil {
			return nil, berr
		}
		view.EmptyNodes = nodes
	}

	// 样本项不分页：画布上要看全「重复结构」，页码条留给真实数据。
	ep := strings.TrimSpace(p.FilterEndpoint)
	var endpoint *url.URL
	if !sample && strings.HasPrefix(ep, "/") && !strings.HasPrefix(ep, "//") && !strings.ContainsAny(ep, "#\\") {
		endpoint, _ = url.ParseRequestURI(ep)
	}
	if endpoint != nil {
		view.FilterEndpoint = ep
		view.TargetID = "sky-loop-" + core.NodeClass(node.ID)
	}
	if pageSize := effectivePageSize(p.PageSize); !empty && !sample && pageSize > 0 && len(itemNodes) > pageSize {
		view.Pages = splitPages(node.ID, itemNodes, pageSize, endpoint)
	} else if !empty {
		view.ItemNodes = itemNodes
	}

	classes := core.AdvancedClasses(node, &p, ctx, func(_ string, props *Props, b *core.CSSBuckets) {
		compileCSS(node.ID, props, b)
	})

	core.DeclareViewFeatures(&view, ctx)

	return &core.NodeView{
		Type:     Type,
		Template: templateName,
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}

// splitPages 按每页条数切块，锚点用节点 id 保证同页多个循环互不串页。
func splitPages(nodeID string, itemNodes [][]*core.NodeView, pageSize int, endpoint *url.URL) []LoopPage {
	pages := make([]LoopPage, 0, (len(itemNodes)+pageSize-1)/pageSize)
	var q url.Values
	if endpoint != nil {
		q = endpoint.Query()
	}
	for start := 0; start < len(itemNodes); start += pageSize {
		end := start + pageSize
		if end > len(itemNodes) {
			end = len(itemNodes)
		}
		index := len(pages) + 1
		label := strconv.Itoa(index)
		epURL := ""
		if endpoint != nil {
			u := *endpoint
			q.Set("page", label)
			u.RawQuery = q.Encode()
			epURL = u.String()
		}
		pages = append(pages, LoopPage{
			Anchor:      "sky-loop-" + nodeID + "-p" + label,
			Label:       label,
			EndpointURL: epURL,
			Nodes:       itemNodes[start:end],
		})
	}
	return pages
}

// resolveItems 先看数组字段，再看集合源：两者都空表示还没配置，渲染空态。
// 商品集合优先走 ProductDataSource（商品模块的标准列表上下文），
// 文章等其余集合走 CollectionResolver；两条都在 core 窄端口内，不引入业务模块 import。
func resolveItems(p *Props, ctx *core.RenderContext) ([]map[string]any, error) {
	if field := strings.TrimSpace(p.Field); field != "" {
		if ctx.Content == nil {
			return nil, nil
		}
		raw, err := ctx.Content.ResolveString(field)
		if err != nil {
			return nil, err
		}
		return sortItems(arrayItems(raw), p), nil
	}

	sourceID := strings.TrimSpace(p.Source)
	if sourceID == "" {
		return nil, nil
	}
	// CollectionResolver 已由编译装配合并商品/文章等全部来源。
	resolver := ctx.Collection
	if resolver == nil {
		return nil, nil
	}
	filter, currentID := filterOf(p, ctx, sourceID)
	items, err := resolver.ResolveCollection(ctx.Context, sourceID, filter)
	if err != nil {
		return nil, err
	}
	items = normalizeCollectionItems(SourceName(sourceID), items)
	items = excludeItemByID(items, currentID)
	if limit := effectiveLimit(p.Limit); len(items) > limit {
		items = items[:limit]
	}
	return sortItems(items, p), nil
}

// SourceName 去掉集合源前缀（content:product → product）。
func SourceName(sourceID string) string {
	_, name, ok := strings.Cut(strings.TrimSpace(sourceID), ":")
	if !ok {
		return strings.TrimSpace(sourceID)
	}
	return strings.TrimSpace(name)
}

// normalizeCollectionItems 补齐标准列表上下文的常用字段别名：
//   - 文章：title / url / excerpt / image（featuredImage 或缺省取首图）/ date（publishedAt/updatedAt）；
//   - 商品：title / url / image（defaultImage 或 images[0]）/ price（priceRange/minPrice）/ comparePrice / date。
//
// 原始字段全部保留，别名只在缺失或为空时补齐，集合服务端返回的数据形状不变。
func normalizeCollectionItems(sourceName string, items []map[string]any) []map[string]any {
	if len(items) == 0 {
		return items
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		copied := make(map[string]any, len(item)+6)
		for k, v := range item {
			copied[k] = v
		}
		switch sourceName {
		case "article":
			setAliasIfEmpty(copied, "title", "name")
			setAliasIfEmpty(copied, "image", "featuredImage")
			if text := core.ItemFieldText(copied, "image"); text == "" {
				if img := firstSliceValue(copied["images"]); img != "" {
					copied["image"] = img
				}
			}
			setAliasIfEmpty(copied, "date", "publishedAt")
			if text := core.ItemFieldText(copied, "date"); text == "" {
				setAliasIfEmpty(copied, "date", "updatedAt")
			}
			if text := core.ItemFieldText(copied, "date"); text == "" {
				setAliasIfEmpty(copied, "date", "createdAt")
			}
		case "product", "category":
			setAliasIfEmpty(copied, "title", "name")
			setAliasIfEmpty(copied, "name", "title")
			setAliasIfEmpty(copied, "image", "defaultImage")
			if text := core.ItemFieldText(copied, "image"); text == "" {
				if img := firstSliceValue(copied["images"]); img != "" {
					copied["image"] = img
				}
			}
			setAliasIfEmpty(copied, "price", "priceRange")
			if text := core.ItemFieldText(copied, "price"); text == "" {
				setAliasIfEmpty(copied, "price", "minPrice")
			}
			setAliasIfEmpty(copied, "date", "createdAt")
		}
		out = append(out, copied)
	}
	return out
}

func setAliasIfEmpty(target map[string]any, alias, source string) {
	if strings.TrimSpace(core.ItemFieldText(target, alias)) != "" {
		return
	}
	if v, ok := target[source]; ok && v != nil {
		if strings.TrimSpace(core.FieldValueText(v)) != "" {
			target[alias] = v
		}
	}
}

func firstSliceValue(v any) string {
	switch list := v.(type) {
	case []any:
		for _, one := range list {
			if text := strings.TrimSpace(core.FieldValueText(one)); text != "" {
				return text
			}
		}
	case []string:
		for _, one := range list {
			if text := strings.TrimSpace(one); text != "" {
				return text
			}
		}
	}
	return core.FieldValueText(v)
}

// excludeItemByID 去掉当前实体自身：上下文筛选（关联推荐 / 同分类延伸）都不该把它自己算进结果。
func excludeItemByID(items []map[string]any, id string) []map[string]any {
	if id == "" || len(items) == 0 {
		return items
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(core.ItemFieldText(item, "id")), id) {
			continue
		}
		out = append(out, item)
	}
	return out
}

// filterOf 合并 Filter 与单键快捷形式：Filter 里的键优先，快捷形式只在未重复时补进去。
// 值写成 current 表示「取当前实体的同名字段」（relatedTo 特指当前实体 id），
// 由构建上下文的内容解析器在编译期求值 —— 静态发布没有请求期参数可用。
func filterOf(p *Props, ctx *core.RenderContext, source string) (map[string]string, string) {
	merged := map[string]string{}
	for k, v := range p.Filter {
		key, value := strings.TrimSpace(k), strings.TrimSpace(v)
		if key != "" && value != "" {
			merged[key] = value
		}
	}
	key := strings.TrimSpace(p.FilterKey)
	value := strings.TrimSpace(p.FilterValue)
	if key != "" && value != "" {
		if _, exists := merged[key]; !exists {
			merged[key] = value
		}
	}
	if ctx != nil {
		if source == "content:article" {
			if _, hasCatID := merged["categoryId"]; !hasCatID {
				if _, hasCat := merged["category"]; !hasCat {
					if archType, archID := ctx.ArchiveEntity(); archType == "article_category" && strings.TrimSpace(archID) != "" {
						merged["categoryId"] = strings.TrimSpace(archID)
					}
				}
			}
		} else if source == "content:product" {
			archType, archID := ctx.ArchiveEntity()
			archID = strings.TrimSpace(archID)
			if archID != "" {
				switch archType {
				case "product_category", "category":
					if _, ok := merged["categoryId"]; !ok {
						if _, ok2 := merged["categoryIds"]; !ok2 {
							merged["categoryId"] = archID
						}
					}
				case "product_brand", "brand":
					if _, ok := merged["brandId"]; !ok {
						if _, ok2 := merged["brandIds"]; !ok2 {
							merged["brandId"] = archID
						}
					}
				case "product_tag", "tag":
					if _, ok := merged["tagId"]; !ok {
						if _, ok2 := merged["tagIds"]; !ok2 {
							merged["tagId"] = archID
						}
					}
				}
			}
		}
	}
	if len(merged) == 0 {
		return nil, ""
	}
	return resolveCurrentFilter(merged, ctx, source)
}

// resolveCurrentFilter 把 current 占位替换成当前实体字段值，并返回当前实体 id 供调用方排除自身。
func resolveCurrentFilter(filter map[string]string, ctx *core.RenderContext, source string) (map[string]string, string) {
	prefix := strings.TrimSpace(strings.TrimPrefix(source, sourcePrefix))
	if prefix == "" || ctx == nil || ctx.Content == nil {
		return filter, ""
	}
	currentID := ""
	for key, value := range filter {
		if !strings.EqualFold(strings.TrimSpace(value), "current") {
			continue
		}
		field := key
		if field == filterKeyRelated {
			field = "id"
		}
		resolved, err := ctx.Content.ResolveString(prefix + "." + field)
		if err != nil || strings.TrimSpace(resolved) == "" {
			delete(filter, key)
			continue
		}
		filter[key] = strings.TrimSpace(resolved)
	}
	if id, err := ctx.Content.ResolveString(prefix + ".id"); err == nil {
		currentID = strings.TrimSpace(id)
	}
	return filter, currentID
}

// sortItems 在构建期排序：countable 字段按数值比较，其余按文本比较，稳定排序保留原序。
func sortItems(items []map[string]any, p *Props) []map[string]any {
	field := strings.TrimSpace(p.SortBy)
	dir := strings.TrimSpace(p.SortDir)
	if field == "" || dir == "" || len(items) < 2 {
		return items
	}
	less := func(a, b map[string]any) bool {
		avRaw, _ := core.ResolvePathValue(a, field)
		bvRaw, _ := core.ResolvePathValue(b, field)
		av, aok := numberValue(avRaw)
		bv, bok := numberValue(bvRaw)
		if aok && bok {
			return av < bv
		}
		return core.ItemFieldText(a, field) < core.ItemFieldText(b, field)
	}
	out := make([]map[string]any, len(items))
	copy(out, items)
	sort.SliceStable(out, func(i, j int) bool {
		if dir == "desc" {
			return less(out[j], out[i])
		}
		return less(out[i], out[j])
	})
	return out
}

func numberValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

// arrayItems 把数组字段解析成逐项数据。
//
// 字段可能是 JSON 数组（product.images 是对象数组），也可能是逗号分隔的简单串
// （老数据里的 article.tags）；字符串数组按 {"value": "..."} 包装，
// 模板写 item.value 就能取到标量本身。
func arrayItems(raw string) []map[string]any {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil
	}

	var list []any
	if err := json.Unmarshal([]byte(text), &list); err == nil {
		out := make([]map[string]any, 0, len(list))
		for _, one := range list {
			out = append(out, itemOf(one))
		}
		return out
	}

	parts := strings.Split(text, ",")
	out := make([]map[string]any, 0, len(parts))
	for _, part := range parts {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, map[string]any{"value": v, "text": v})
		}
	}
	return out
}

func itemOf(v any) map[string]any {
	switch val := v.(type) {
	case map[string]any:
		return val
	case string:
		return map[string]any{"value": val, "text": val}
	case nil:
		return map[string]any{"value": ""}
	default:
		return map[string]any{"value": val, "text": fmt.Sprint(val)}
	}
}

func effectivePageSize(v int) int {
	if v <= 0 || v > maxPageSize {
		return 0
	}
	return v
}

// sampleLoopItems 是画布占位项：字段名覆盖商品与文章两套常用绑定，
// 让作者在编辑器里就能看到「这份卡片重复三次」的真实结构。
func sampleLoopItems() []map[string]any {
	out := make([]map[string]any, 0, 3)
	for i := 1; i <= 3; i++ {
		n := strconv.Itoa(i)
		out = append(out, map[string]any{
			"id":           "sample-" + n,
			"slug":         "sample-" + n,
			"name":         "样本商品 " + n,
			"title":        "样本标题 " + n,
			"price":        "¥199",
			"priceRange":   "¥199",
			"comparePrice": "¥299",
			"sku":          "SKU-00" + n,
			"excerpt":      "样本摘要",
			"defaultImage": "",
			"image":        "",
			"url":          "#",
			"value":        "样本值 " + n,
		})
	}
	return out
}
