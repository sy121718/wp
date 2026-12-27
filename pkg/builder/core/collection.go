package core

import (
	"go_wp/pkg/builder/source"
	"strings"
)

type CollectionResolver = source.CollectionResolver

type CollectionSchema = source.CollectionSchema

type CollectionSchemaProvider = source.CollectionSchemaProvider

type CollectionQuery = source.CollectionQuery
type CollectionPage = source.CollectionPage
type CollectionPager = source.CollectionPager

const ItemFieldPrefix = "item."

// ItemScope 是循环项的局部作用域：item.xxx 与 <Prefix>.xxx 都取当前项，
// 其余字段仍回落到外层 Content（页面级实体上下文）。
//
// Prefix 让作者在循环里沿用实体前缀写法（如 product.name / article.title）：
// 云端模板的卡片既能放进集合循环，也能放在商品详情页当静态绑定用，绑定字段不用改。
type ItemScope struct {
	Inner  ContentResolver
	Item   map[string]any
	Prefix string
}

func (s ItemScope) ResolveString(field string) (string, error) {
	if name, ok := strings.CutPrefix(field, ItemFieldPrefix); ok {
		return ItemFieldText(s.Item, name), nil
	}
	if prefix := strings.TrimSpace(s.Prefix); prefix != "" {
		if name, ok := strings.CutPrefix(field, prefix+"."); ok {
			// 集合项既可能是扁平字段（product.name），也可能是嵌套对象
			// （product.title 落在 item["product"]["title"]）；后者优先，再回退扁平。
			if text := ItemFieldText(s.Item, prefix+"."+name); text != "" {
				return text, nil
			}
			return ItemFieldText(s.Item, name), nil
		}
	}
	if s.Inner == nil {
		return "", nil
	}
	return s.Inner.ResolveString(field)
}

func ItemFieldText(item map[string]any, field string) string {
	if field == "" || item == nil {
		return ""
	}
	// 嵌套路径（item.product.title）与切片下标（item.images.0 / item.images[0]）
	// 统一交给分路径解析；字段名本身保持点分兼容，不再把整段当单个 map 键。
	v, ok := ResolvePathValue(item, field)
	if !ok || v == nil {
		return ""
	}
	return FieldValueText(v)
}

// BuildItem 在独立的行作用域渲染同一份模板，沿用父级的资源、预算与实例身份。
func (c *RenderContext) BuildItem(parent *Node, body []*Node, index int, prefix string, item map[string]any) ([]*NodeView, error) {
	row := c.RepeatedCopy(parent, index)
	row.Content = ItemScope{Inner: c.Content, Item: item, Prefix: prefix}
	return row.BuildChildren(body)
}

// CardSource 给手工录入与集合取数的同一份卡片声明一致的字段作用域。
type CardSource interface{ CardSource() string }

type CollectionSource struct {
	Name string `json:"name"`

	Source string `json:"source"`

	Fields []string `json:"fields"`

	Filters []CollectionFilter `json:"filters,omitempty"`

	OrderBy []string `json:"orderBy,omitempty"`
}

type CollectionFilter = source.CollectionFilter
