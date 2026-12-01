package infobox_test

import (
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	_ "go_wp/pkg/builder/components"
	"go_wp/pkg/builder/components/infobox"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"golang.org/x/net/html"
	"strings"
	"testing"
)

func TestInfoboxWholeLinkKeepsAuthorLinks(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
		t.Run(string(mode), func(t *testing.T) {
			p, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"info","type":"core.infobox","props":{"title":"整卡导航","link":"#outer","text":"<p>查看<a href='#inner'>作者链接</a></p>"}}]}`))
			if err != nil {
				t.Fatal(err)
			}
			cp, err := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := builder.RenderDocument(cp)
			if err != nil {
				t.Fatal(err)
			}
			root, err := html.Parse(strings.NewReader(doc))
			if err != nil {
				t.Fatal(err)
			}
			roots, primary, inner := 0, 0, 0
			var walk func(*html.Node, bool)
			walk = func(n *html.Node, inRoot bool) {
				if n.Type == html.ElementNode {
					classes, href := "", ""
					for _, a := range n.Attr {
						if a.Key == "class" {
							classes = " " + a.Val + " "
						}
						if a.Key == "href" {
							href = a.Val
						}
					}
					if strings.Contains(classes, " sky-infobox ") {
						roots++
						inRoot = true
						if n.Data == "a" {
							t.Error("信息框根应为非链接容器")
						}
					}
					if n.Data == "a" && href == "#outer" {
						primary++
						if !inRoot {
							t.Error("主链接逸出信息框")
						}
					}
					if n.Data == "a" && href == "#inner" {
						inner++
						if !inRoot {
							t.Error("作者链接逸出信息框")
						}
					}
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c, inRoot)
				}
			}
			walk(root, false)
			if roots != 1 || primary != 1 || inner != 1 {
				t.Fatalf("浏览器解析后根/主链接/作者链接=%d/%d/%d，预期1/1/1", roots, primary, inner)
			}
		})
	}
}

func TestInfoboxWholeLinkName(t *testing.T) {
	cases := []struct {
		name    string
		props   infobox.Props
		want    string
		invalid bool
	}{
		{"标题优先", infobox.Props{Title: " 标题 ", Subtitle: "副标题", Text: "正文"}, "标题", false},
		{"副标题", infobox.Props{Title: " ", Subtitle: " 副标题 ", Text: "正文"}, "副标题", false},
		{"媒体替代文本", infobox.Props{MediaImage: "https://example.com/image.png", MediaAlt: " 图片名称 ", Text: "正文"}, "图片名称", false},
		{"正文实体", infobox.Props{Text: "<p>正文 &amp; <strong>名称</strong></p>"}, "正文 & 名称", false},
		{"非媒体不借用alt", infobox.Props{MediaAlt: "孤立替代文本", Text: "正文名称"}, "正文名称", false},
		{"全空", infobox.Props{}, "", true},
		{"净化后空", infobox.Props{Text: "<p> &nbsp; </p>", MediaAlt: "孤立alt"}, "", true},
		{"独立按钮不要求其他内容", infobox.Props{Label: "按钮"}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.props.Link = "#target"
			before, err := json.Marshal(tc.props)
			if err != nil {
				t.Fatal(err)
			}
			v := infobox.BuildView(&tc.props, nil)
			if v.LinkName != tc.want {
				t.Fatalf("链接名称=%q，预期%q", v.LinkName, tc.want)
			}
			after, _ := json.Marshal(tc.props)
			if string(before) != string(after) {
				t.Fatal("视图派生改写作者Props")
			}
			node := &core.Node{ID: "info", Type: infobox.Type, Props: before}
			err = (&infobox.Component{}).Validate(node, map[string]bool{})
			if (err != nil) != tc.invalid {
				t.Fatalf("Validate=%v，invalid=%v", err, tc.invalid)
			}
		})
	}
}

func TestInfoboxIconControlAndLegacyIcons(t *testing.T) {
	controls, err := core.ParseControls(&infobox.Props{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	var iconCtl *core.Control
	for i := range controls {
		if controls[i].Key == "icon" {
			iconCtl = &controls[i]
			break
		}
	}
	if iconCtl == nil || iconCtl.Kind != core.ControlIcon {
		t.Fatalf("infobox.icon 应升级为 ControlIcon，实际: %+v", iconCtl)
	}

	for _, name := range []string{"check", "star", "arrow", "shield", "truck", "cross", "sparkles"} {
		raw, _ := json.Marshal(infobox.Props{Icon: name, Title: "标题"})
		if err := (&infobox.Component{}).Validate(&core.Node{ID: "ib1", Type: infobox.Type, Props: raw}, map[string]bool{}); err != nil {
			t.Fatalf("图标 %q 未通过校验: %v", name, err)
		}
		v := infobox.BuildView(&infobox.Props{Icon: name, Title: "标题"}, nil)
		if !v.HasIcon || !strings.Contains(v.IconSVG, "<svg") {
			t.Fatalf("图标 %q 未渲染出 SVG: %+v", name, v)
		}
	}
}
