package core

import (
	"strings"

	json "go_wp/pkg/jsonx"
)

// MediaURL 是实体数组字段里的一个媒体项。
type MediaURL struct {
	URL string

	Alt string

	Caption string
}

// ParseMediaURLs 把数组字段的原始值解析成媒体列表。
//
// 支持三种落库形态：JSON 字符串数组（product.images 的当前形态）、
// JSON 对象数组（{url, alt, caption} 这类媒体对象）、逗号或换行分隔的纯文本串。
// 通用画廊组件靠它把「当前实体的图集字段」直接当数据源，不再各写一份解析。
func ParseMediaURLs(raw string) []MediaURL {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil
	}

	var list []any
	if err := json.Unmarshal([]byte(text), &list); err == nil {
		out := make([]MediaURL, 0, len(list))
		for _, one := range list {
			if m, ok := mediaURLOf(one); ok {
				out = append(out, m)
			}
		}
		return out
	}

	var one any
	if err := json.Unmarshal([]byte(text), &one); err == nil {
		if m, ok := mediaURLOf(one); ok {
			return []MediaURL{m}
		}
	}

	// 10 与 13 是换行与回车的码点：这里用码点比较，避免源码转义带来的歧义。
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == 10 || r == 13 })
	out := make([]MediaURL, 0, len(parts))
	for _, part := range parts {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, MediaURL{URL: v})
		}
	}
	return out
}

func mediaURLOf(v any) (MediaURL, bool) {
	switch val := v.(type) {
	case string:
		u := strings.TrimSpace(val)
		return MediaURL{URL: u}, u != ""
	case map[string]any:
		var m MediaURL
		for _, key := range []string{"url", "src", "mediaUrl", "image"} {
			if s, ok := val[key].(string); ok && strings.TrimSpace(s) != "" {
				m.URL = strings.TrimSpace(s)
				break
			}
		}
		if m.URL == "" {
			return MediaURL{}, false
		}
		for _, key := range []string{"alt", "altText"} {
			if s, ok := val[key].(string); ok && strings.TrimSpace(s) != "" {
				m.Alt = strings.TrimSpace(s)
				break
			}
		}
		for _, key := range []string{"caption", "title"} {
			if s, ok := val[key].(string); ok && strings.TrimSpace(s) != "" {
				m.Caption = strings.TrimSpace(s)
				break
			}
		}
		return m, true
	default:
		return MediaURL{}, false
	}
}

// WithMediaItems 把数组字段解析出的媒体写回节点 props 的 items 键，返回克隆节点。
//
// 组件据此把手填图集换成「当前实体的图集字段」，Props 结构与校验都不变：
// 克隆不落盘，原文档的 items 仍是作者在编辑器里看到的占位。
func WithMediaItems(node *Node, items any) (*Node, error) {
	if node == nil {
		return nil, nil
	}
	props := map[string]any{}
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &props); err != nil {
			return nil, err
		}
	}
	props["items"] = items
	buf, err := json.Marshal(props)
	if err != nil {
		return nil, err
	}
	copied := *node
	copied.Props = buf
	return &copied, nil
}
