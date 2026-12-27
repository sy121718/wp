package builder

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// SkeletonFieldKind 描述用于生成中立模板骨架的字段语义类别。
type SkeletonFieldKind string

const (
	SkeletonFieldTitle    SkeletonFieldKind = "title"
	SkeletonFieldSubtitle SkeletonFieldKind = "subtitle"
	SkeletonFieldPrice    SkeletonFieldKind = "price"
	SkeletonFieldImage    SkeletonFieldKind = "image"
	SkeletonFieldRichText SkeletonFieldKind = "richText"
	SkeletonFieldKV       SkeletonFieldKind = "kv"
	SkeletonFieldAction   SkeletonFieldKind = "action"
	SkeletonFieldText     SkeletonFieldKind = "text"
)

// SkeletonField 描述一个待排版的实体绑定字段（业务中立：由上游模块从白名单注入）。
type SkeletonField struct {
	Field string
	Kind  SkeletonFieldKind
	Label string
}

// InferSkeletonFields 按通用命名约定把实体类型和字段白名单归类为可排版字段清单，
// 保持引擎层业务中立，不耦合具体业务模块类型。
func InferSkeletonFields(entityType string, whitelist []string) []SkeletonField {
	prefix := strings.TrimSpace(entityType)
	if prefix == "" || len(whitelist) == 0 {
		return nil
	}
	seen := make(map[SkeletonFieldKind]bool, 8)
	var out []SkeletonField
	add := func(raw string, kind SkeletonFieldKind, label string) {
		if seen[kind] {
			return
		}
		seen[kind] = true
		out = append(out, SkeletonField{
			Field: prefix + "." + raw,
			Kind:  kind,
			Label: label,
		})
	}
	for _, f := range whitelist {
		key := strings.TrimSpace(f)
		switch key {
		case "title", "name":
			add(key, SkeletonFieldTitle, "标题")
		case "subtitle", "excerpt", "summary":
			add(key, SkeletonFieldSubtitle, "副标题")
		case "price", "priceRange":
			add(key, SkeletonFieldPrice, "价格")
		case "defaultImage", "featuredImage", "cover", "image", "logo":
			add(key, SkeletonFieldImage, "主图")
		case "description", "content", "body":
			add(key, SkeletonFieldRichText, "详情内容")
		case "attributes", "specs":
			add(key, SkeletonFieldKV, "参数表")
		case "url", "link":
			add(key, SkeletonFieldAction, "详情链接")
		}
	}
	if !seen[SkeletonFieldText] {
		for _, f := range whitelist {
			key := strings.TrimSpace(f)
			switch key {
			case "sku", "author", "brandName", "categoryName", "publishedAt":
				add(key, SkeletonFieldText, key)
			}
			if seen[SkeletonFieldText] {
				break
			}
		}
	}
	return out
}

// GenerateSkeleton 根据字段清单生成一套可直接进入可视化编辑器的双栏响应式文档骨架。
func GenerateSkeleton(entityType string, fields []SkeletonField) (*Page, json.RawMessage, error) {
	if len(fields) == 0 {
		return nil, nil, fmt.Errorf("实体类型 %q 缺少可用于生成骨架的字段", entityType)
	}
	var leftNodes []*core.Node
	var rightNodes []*core.Node
	var extraNodes []*core.Node

	for _, f := range fields {
		fieldRef := strings.TrimSpace(f.Field)
		if fieldRef == "" {
			continue
		}
		switch f.Kind {
		case SkeletonFieldImage:
			props, _ := json.Marshal(map[string]any{
				"src": map[string]any{"desktop": "/static/brand/placeholder.png"},
				"alt": defaultStr(f.Label, "主图"),
			})
			leftNodes = append(leftNodes, &core.Node{
				ID:    "sk-image",
				Type:  "core.image",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"src": {Field: fieldRef, HideWhenEmpty: true},
				},
			})
		case SkeletonFieldTitle:
			props, _ := json.Marshal(map[string]any{
				"text": defaultStr(f.Label, "标题"),
				"tag":  "h1",
			})
			rightNodes = append(rightNodes, &core.Node{
				ID:    "sk-title",
				Type:  "core.heading",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"text": {Field: fieldRef},
				},
			})
		case SkeletonFieldSubtitle:
			props, _ := json.Marshal(map[string]any{
				"mode":     "plaintext",
				"plainTag": "p",
				"text":     "",
			})
			rightNodes = append(rightNodes, &core.Node{
				ID:    "sk-subtitle",
				Type:  "core.text",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"text": {Field: fieldRef, HideWhenEmpty: true},
				},
			})
		case SkeletonFieldPrice:
			props, _ := json.Marshal(map[string]any{
				"mode":     "plaintext",
				"plainTag": "p",
				"text":     "0.00",
				"advanced": map[string]any{"fontSize": core.ResponsiveString{Desktop: "1.5rem"}, "fontWeight": core.ResponsiveString{Desktop: "600"}},
			})
			rightNodes = append(rightNodes, &core.Node{
				ID:    "sk-price",
				Type:  "core.text",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"text": {Field: fieldRef, Before: "¥", HideWhenEmpty: true},
				},
			})
		case SkeletonFieldText:
			props, _ := json.Marshal(map[string]any{
				"mode":     "plaintext",
				"plainTag": "p",
				"text":     "",
			})
			rightNodes = append(rightNodes, &core.Node{
				ID:    "sk-meta",
				Type:  "core.text",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"text": {Field: fieldRef, HideWhenEmpty: true},
				},
			})
		case SkeletonFieldAction:
			props, _ := json.Marshal(map[string]any{
				"text":   "查看详情",
				"action": "internal",
				"value":  "/",
			})
			rightNodes = append(rightNodes, &core.Node{
				ID:    "sk-action",
				Type:  "core.button",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"value": {Field: fieldRef},
				},
			})
		case SkeletonFieldRichText:
			props, _ := json.Marshal(map[string]any{
				"mode": "richtext",
				"text": "",
			})
			extraNodes = append(extraNodes, &core.Node{
				ID:    "sk-richtext",
				Type:  "core.text",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"text": {Field: fieldRef, HideWhenEmpty: true},
				},
			})
		case SkeletonFieldKV:
			props, _ := json.Marshal(map[string]any{
				"caption": defaultStr(f.Label, "参数信息"),
				"headers": []string{"属性", "值"},
				"rows":    [][]string{{"示例项", "示例值"}},
			})
			extraNodes = append(extraNodes, &core.Node{
				ID:    "sk-kv-table",
				Type:  "core.table",
				Props: props,
				Bindings: map[string]core.PropBinding{
					"rows": {Field: fieldRef, HideWhenEmpty: true},
				},
			})
		}
	}

	rootChildren := make([]*core.Node, 0, 2+len(extraNodes))
	if len(leftNodes) > 0 && len(rightNodes) > 0 {
		leftCol := &core.Node{
			ID:       "sk-left-col",
			Type:     "core.container",
			Props:    json.RawMessage(`{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem"}}}`),
			Children: leftNodes,
		}
		rightCol := &core.Node{
			ID:       "sk-right-col",
			Type:     "core.container",
			Props:    json.RawMessage(`{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem"}}}`),
			Children: rightNodes,
		}
		grid := &core.Node{
			ID:       "sk-main-grid",
			Type:     "core.container",
			Props:    json.RawMessage(`{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":2,"mobile":1},"columnGap":"2rem","rowGap":"1.5rem"}}}`),
			Children: []*core.Node{leftCol, rightCol},
		}
		rootChildren = append(rootChildren, grid)
	} else {
		rootChildren = append(rootChildren, leftNodes...)
		rootChildren = append(rootChildren, rightNodes...)
	}
	rootChildren = append(rootChildren, extraNodes...)

	page := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{
			{
				ID:       "sk-section",
				Type:     "core.container",
				Props:    json.RawMessage(`{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}}`),
				Children: rootChildren,
			},
		},
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return nil, nil, fmt.Errorf("序列化骨架文档失败: %w", err)
	}
	return page, raw, nil
}

func defaultStr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
