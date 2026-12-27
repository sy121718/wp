package builder

import (
	"strings"

	"golang.org/x/net/html"

	"go_wp/pkg/builder/core"
)

// applySyncMarkup 将配置了 advanced.syncGroup 的节点注入 data-sync-group（及可选 data-sync-role）。
// 只有当至少一个 data-sync-group 真正写入 HTML 标签时才返回 hasSync=true，
// 确保特征登记表与最终 HTML 属性严格一致。
func applySyncMarkup(roots []*core.Node, markup string) (string, bool, error) {
	attrByClass := map[string]string{}
	var walk func(nodes []*core.Node) error
	walk = func(nodes []*core.Node) error {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			cfg, err := core.NodeSyncConfig(n)
			if err != nil {
				return err
			}
			if cfg.Group != "" {
				attrs := ` data-sync-group="` + cfg.Group + `"`
				if cfg.Role != "" {
					attrs += ` data-sync-role="` + cfg.Role + `"`
				}
				attrByClass[nodeClassPrefix+n.ID] = attrs
			}
			if err := walk(n.Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(roots); err != nil {
		return "", false, err
	}
	if len(attrByClass) == 0 {
		return markup, false, nil
	}

	var out strings.Builder
	out.Grow(len(markup) + len(attrByClass)*48)
	injected := false
	z := html.NewTokenizer(strings.NewReader(markup))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		raw := string(z.Raw())
		if tt == html.StartTagToken || tt == html.SelfClosingTagToken {
			_, hasAttr := z.TagName()
			var class string
			for hasAttr {
				key, val, more := z.TagAttr()
				if strings.EqualFold(string(key), "class") {
					class = string(val)
				}
				hasAttr = more
			}
			attrs := ""
			for _, token := range strings.Fields(class) {
				if !strings.HasPrefix(token, nodeClassPrefix) {
					continue
				}
				if extra, ok := attrByClass[token]; ok {
					attrs += extra
				}
			}
			if attrs != "" {
				out.WriteString(injectStartTagAttrs(raw, attrs))
				injected = true
				continue
			}
		}
		out.WriteString(raw)
	}
	return out.String(), injected, nil
}
