package unit

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"

	xhtml "golang.org/x/net/html"
)

func a11yChild(i int) string {
	return fmt.Sprintf(`{"id":"c%d","type":"core.heading","props":{"text":"小节 %d","tag":"h3"}}`, i, i)
}

var a11yProps = map[string]string{
	"core.accordion":  `{"items":[{"title":"问题一"}]}`,
	"core.badge":      `{"text":"新"}`,
	"core.barlist":    `{"title":"来源","items":[{"label":"搜索","value":60},{"label":"直接","value":40}]}`,
	"core.button":     `{"action":"external","text":"按钮","value":"https://example.com/x"}`,
	"core.card":       `{"title":"标题","text":"正文"}`,
	"core.container":  `{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column"}}}`,
	"core.countdown":  `{"targetDate":"2030-01-01 00:00:00"}`,
	"core.datalist":   `{"title":"参数","items":[{"label":"材质","text":"铝合金"}]}`,
	"core.faq":        `{"items":[{"question":"问题一","answer":"答案一"}]}`,
	"core.form":       `{"submitLabel":"提交","fields":[{"type":"text","label":"姓名","name":"name"},{"type":"email","label":"邮箱","name":"email"},{"type":"textarea","label":"留言","name":"msg"},{"type":"select","label":"城市","name":"city","options":["北京"]},{"type":"checkbox","label":"同意","name":"agree"}]}`,
	"core.gallery":    `{"items":[{"url":"https://media.example.test/a.jpg","alt":"示例图"}]}`,
	"core.heading":    `{"text":"标题","tag":"h2"}`,
	"core.image":      `{"src":"https://media.example.test/a.jpg","alt":"示例图"}`,
	"core.list":       `{"items":[{"text":"条目一"}]}`,
	"core.nav":        `{"items":[{"label":"首页","url":"/"},{"label":"关于","url":"/about"}]}`,
	"core.progress":   `{"value":60}`,
	"core.quote":      `{"text":"引用内容","author":"作者"}`,
	"core.rating":     `{"value":4}`,
	"core.statcard":   `{"label":"月活","value":"24,800","delta":"+12%","sparkline":"10,14,20"}`,
	"core.tabs":       `{"tabs":[{"label":"一"},{"label":"二"}]}`,
	"core.text":       `{"text":"正文"}`,
	"core.video":      `{"url":"https://media.example.test/a.mp4"}`,
	"core.globalref":  `{"blockId":"shared"}`,
	"core.layoutSlot": `{"slot":"header","blockId":"shared"}`,
}

var a11yChildCount = map[string]int{
	"core.accordion": 1, "core.container": 1, "core.marquee": 1, "core.slider": 1, "core.tabs": 2,
}

type auditBlocks struct{}

// ResolveBlockRoot 为引用类组件提供实际可审计的子树。
func (auditBlocks) ResolveBlockRoot(id string) ([]*core.Node, error) {
	if id != "shared" {
		return nil, fmt.Errorf("未知区块 %q", id)
	}
	return []*core.Node{{ID: "section-title", Type: "core.heading", Props: []byte(`{"tag":"h2","text":"配送与退换"}`)}}, nil
}

// 两项审计共用装配。新组件不能靠编译失败绕过检查。
func compileAuditComponent(t *testing.T, typeName string) *builder.CompiledPage {
	t.Helper()
	props := a11yProps[typeName]
	if props == "" {
		props = "{}"
	}
	var children []string
	for i := 0; i < a11yChildCount[typeName]; i++ {
		children = append(children, a11yChild(i))
	}
	doc := fmt.Sprintf(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"n1","type":%q,"props":%s,"children":[%s]}]}`,
		typeName, props, strings.Join(children, ","))
	compiled, err := compile(t, mustParse(t, doc), builder.WithCollectionResolver(galleryCollection{}), builder.WithBlockResolver(auditBlocks{}))
	if err != nil {
		t.Fatalf("%s 无法编译审计样本：%v", typeName, err)
	}
	return compiled
}

func TestComponentA11yAudit(t *testing.T) {
	types := core.Types()
	if len(types) == 0 {
		t.Fatal("组件类型列表为空")
	}
	violations := map[string][]string{}
	for _, typeName := range types {
		compiled := compileAuditComponent(t, typeName)
		for _, v := range auditHTML(compiled.HTML) {
			violations[typeName] = append(violations[typeName], v)
		}
	}

	keys := make([]string, 0, len(violations))
	for k := range violations {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Errorf("%s：%s", k, strings.Join(violations[k], "；"))
	}
	t.Logf("已审计组件 %d 个", len(types))
}

func auditHTML(htmlText string) []string {
	root, err := xhtml.Parse(strings.NewReader(htmlText))
	if err != nil {
		return []string{"HTML 解析失败: " + err.Error()}
	}

	labeled := map[string]bool{}
	seenID := map[string]bool{}
	var problems []string
	var collect func(*xhtml.Node)
	collect = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			if n.Data == "label" {
				if id := attr(n, "for"); id != "" {
					labeled[id] = true
				}
			}
			if id := attr(n, "id"); id != "" {
				if seenID[id] {
					problems = append(problems, "重复 id="+id)
				}
				seenID[id] = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collect(c)
		}
	}
	collect(root)

	var check func(*xhtml.Node)
	check = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "img":
				if !hasAttr(n, "alt") {
					problems = append(problems, "<img> 缺少 alt 属性")
				}
			case "button":
				if !hasAttr(n, "aria-label") && !hasAttr(n, "aria-labelledby") && strings.TrimSpace(textOf(n)) == "" {
					problems = append(problems, "<button> 没有可访问名")
				}
			case "label":
				if bad := innerInteractive(n); bad != "" {
					problems = append(problems, "<label> 内出现交互式内容 <"+bad+">")
				}

				if attr(n, "for") != "" && attr(n, "aria-hidden") == "true" && strings.TrimSpace(textOf(n)) != "" {
					problems = append(problems, "label[for] 带 aria-hidden=true（隐藏了控件的可访问名来源）")
				}
			case "input":
				switch strings.ToLower(attr(n, "type")) {
				case "checkbox", "radio", "hidden", "submit", "button", "file", "range", "color":
				default:
					// aria-label / aria-labelledby 是 HTML-AAM 认可的可访问名来源，
					// 与 label 元素、label[for] 等价；判据只认前两者会误报已经标好的控件。
					if !inLabel(n) && !labeled[attr(n, "id")] &&
						!hasAttr(n, "aria-label") && !hasAttr(n, "aria-labelledby") {
						problems = append(problems, "<input> 没有关联 label")
					}
				}
			case "textarea", "select":
				if !inLabel(n) && !labeled[attr(n, "id")] &&
					!hasAttr(n, "aria-label") && !hasAttr(n, "aria-labelledby") {
					problems = append(problems, "<"+n.Data+"> 没有关联 label")
				}
			case "ul", "ol":

				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == xhtml.ElementNode && c.Data != "li" && c.Data != "template" && c.Data != "script" {
						problems = append(problems, "<"+n.Data+"> 的直接子元素出现 <"+c.Data+">（只能是 li）")
					}
				}
			case "a":

				if !hasAttr(n, "href") && !hasAttr(n, "role") {
					problems = append(problems, "<a> 没有 href（不可聚焦、语义不明）")
				}
			}

			if attr(n, "aria-hidden") == "true" && hasFocusable(n) {
				problems = append(problems, "aria-hidden=true 的 <"+n.Data+"> 子树里有可聚焦元素")
			}

			if ti := attr(n, "tabindex"); ti != "" && ti != "0" && ti != "-1" {
				problems = append(problems, "tabindex="+ti+" 为正值（打乱 Tab 顺序）")
			}
			if attr(n, "role") == "tab" && n.Data != "button" && n.Data != "input" && !hasAttr(n, "tabindex") {
				problems = append(problems, "role=tab 挂在不可聚焦的 <"+n.Data+"> 上")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			check(c)
		}
	}
	check(root)
	return problems
}

func hasAttr(n *xhtml.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func innerInteractive(n *xhtml.Node) string {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			switch c.Data {
			case "a", "button":
				return c.Data
			}
			if bad := innerInteractive(c); bad != "" {
				return bad
			}
		}
	}
	return ""
}

func hasFocusable(n *xhtml.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			switch c.Data {
			case "a":
				if hasAttr(c, "href") {
					return true
				}
			case "button", "input", "select", "textarea":
				return true
			}
			if ti := attr(c, "tabindex"); ti != "" && ti != "-1" {
				return true
			}
			if hasFocusable(c) {
				return true
			}
		}
	}
	return false
}

func inLabel(n *xhtml.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == xhtml.ElementNode && p.Data == "label" {
			return true
		}
	}
	return false
}

func textOf(n *xhtml.Node) string {
	var sb strings.Builder
	var walk func(*xhtml.Node)
	walk = func(x *xhtml.Node) {
		if x.Type == xhtml.TextNode {
			sb.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}
