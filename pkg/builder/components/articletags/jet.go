package articletags

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"net/url"
	"strings"

	"go_wp/pkg/builder/core"
)

type TagLink struct {
	Name string
	Href string
}

type View struct {
	TagsLabel    string
	Tags         []TagLink
	ShowShare    bool
	ShowCopyLink bool
	Empty        bool
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		TagsLabel:    strings.TrimSpace(p.TagsLabel),
		ShowShare:    p.ShowShare,
		ShowCopyLink: p.ShowCopyLink,
	}
	var raw string
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将文章标签栏放在文章详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		if s, err := content.ResolveString("article.tags"); err == nil {
			raw = s
		}
	} else {
		raw = p.DemoTags
	}
	for _, name := range parseTagNames(raw) {
		view.Tags = append(view.Tags, TagLink{
			Name: name,
			Href: "/articles?tag=" + url.QueryEscape(name),
		})
	}
	if len(view.Tags) == 0 && !view.ShowShare && !view.ShowCopyLink {
		view.Empty = true
	}
	return view, nil
}

func parseTagNames(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "[") {
		var list []string
		if json.Unmarshal([]byte(raw), &list) == nil {
			return cleanStrings(list)
		}
	}
	raw = strings.ReplaceAll(raw, "，", ",")
	return cleanStrings(strings.Split(raw, ","))
}

func cleanStrings(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if !v.ShowCopyLink {
		return nil, nil
	}
	return []string{"data-article-tags"}, []string{"btn", "btn-secondary", "btn-sm", "form-input"}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "article_tags", CompileCSS, BuildView)
}
