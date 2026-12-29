package editlog

import (
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	json "go_wp/pkg/jsonx"
	"golang.org/x/net/html"
)

// Summary 只对明确允许的短字段保留前后值。无论摘要是否相同，调用方都以原值判断变更。
func Summary(key, before, after string) Field {
	f := Field{Field: key, Mode: "changed"}
	switch key {
	case "bodyCanvas":
		f.Mode = "canvas"
		f.After = canvasTypes(before, after)
	case "body", "description", "description_html":
		a, b := visibleLength(before, key == "description"), visibleLength(after, key == "description")
		if a >= 0 && b >= 0 {
			f.Mode, f.Before, f.After = "text", strconv.Itoa(a), strconv.Itoa(b)
		}
	case "images", "featuredImage", "defaultImage":
		a, b := imageCount(before), imageCount(after)
		if a >= 0 && b >= 0 {
			f.Mode, f.Before, f.After = "images", strconv.Itoa(a), strconv.Itoa(b)
		}
	case "metadata", "meta", "item":
		f.Mode = "hidden"
	case "name", "title", "subtitle", "status", "sort", "unit", "weight", "skuCode", "slug", "productType", "defaultPrice", "defaultComparePrice", "price", "compare_price", "default_price", "brand_id", "brandId", "bodyMode", "descriptionMode", "category", "categoryIds", "categorySlugs", "targetSiteIds", "primaryCategoryId", "tagIds", "relatedIds", "related_ids", "author", "seoTitle", "publishedAt", "updatedAt", "readingMinutes", "wordCount", "focusKeyword", "featuredImageAlt", "excerpt", "seoDescription", "tags":
		a, b := utf8.RuneCountInString(before), utf8.RuneCountInString(after)
		if max(a, b) > 128 || strings.ContainsAny(before+after, "<>") {
			f.Mode, f.Before, f.After = "text", strconv.Itoa(a), strconv.Itoa(b)
		} else {
			f.Mode, f.Before, f.After = "", before, after
		}
	default:
		key = strings.ToLower(key)
		for _, secret := range []string{"password", "token", "secret", "key", "phone", "email", "address", "credential", "auth", "cookie", "salt", "passcode"} {
			if strings.Contains(key, secret) {
				f.Mode = "hidden"
				break
			}
		}
	}
	return f
}

func imageCount(value string) int {
	v := strings.TrimSpace(value)
	if v == "" || v == "null" {
		return 0
	}
	if !strings.HasPrefix(v, "[") {
		return 1
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(v), &items); err != nil {
		return -1
	}
	return len(items)
}

// 旧数据可能用 JSON 字符串或含 html 的对象存储。无法识别的格式只标记变更。
func visibleLength(v string, wrapped bool) int {
	if wrapped {
		switch s := strings.TrimSpace(v); {
		case s == "" || s == "null":
			return 0
		case strings.HasPrefix(s, "{"):
			var desc struct {
				HTML string `json:"html"`
			}
			if err := json.Unmarshal([]byte(s), &desc); err != nil {
				return -1
			}
			v = desc.HTML
		case strings.HasPrefix(s, `"`):
			if err := json.Unmarshal([]byte(s), &v); err != nil {
				return -1
			}
		}
	}
	z := html.NewTokenizer(strings.NewReader(v))
	n := 0
	hidden := false
	for {
		token := z.Next()
		switch token {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return -1
			}
			return n
		case html.StartTagToken, html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style":
				hidden = token == html.StartTagToken
			}
		case html.TextToken:
			if !hidden {
				n += utf8.RuneCount(z.Text())
			}
		}
	}
}

var typeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,47}$`)

// 根据节点 ID 对比自身属性、位置和类型。属性只用于比较，绝不进入记录。
func canvasTypes(before, after string) string {
	type node struct {
		ID       string          `json:"id"`
		Type     string          `json:"type"`
		Children []node          `json:"children"`
		Props    json.RawMessage `json:"props"`
		Bindings json.RawMessage `json:"bindings"`
		Actions  json.RawMessage `json:"actions"`
		Name     string          `json:"name"`
		Hidden   bool            `json:"hidden"`
		Locked   bool            `json:"locked"`
	}
	type signature struct {
		kind, parent, props, bindings, actions, name string
		hidden, locked                               bool
		index                                        int
	}
	index := func(raw string) map[string]signature {
		var tree struct {
			Root []node `json:"root"`
		}
		if err := json.Unmarshal([]byte(raw), &tree); err != nil {
			return nil
		}
		out := map[string]signature{}
		var walk func([]node, string)
		walk = func(nodes []node, parent string) {
			for i, n := range nodes {
				out[n.ID] = signature{
					kind: n.Type, parent: parent, index: i, props: string(n.Props), bindings: string(n.Bindings),
					actions: string(n.Actions), name: n.Name, hidden: n.Hidden, locked: n.Locked,
				}
				walk(n.Children, n.ID)
			}
		}
		walk(tree.Root, "")
		return out
	}
	old, cur := index(before), index(after)
	if old == nil || cur == nil {
		return ""
	}
	kinds := map[string]bool{}
	for _, pair := range [][2]map[string]signature{{old, cur}, {cur, old}} {
		for id, n := range pair[0] {
			if pair[1][id] != n && typeName.MatchString(n.kind) {
				kinds[n.kind] = true
			}
		}
	}
	names := slices.Sorted(maps.Keys(kinds))
	return strings.Join(names[:min(6, len(names))], ", ")
}
