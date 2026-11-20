package builder

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type repeatedWidgetRows struct{}

func (repeatedWidgetRows) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return []map[string]any{{"title": "第一行"}, {"title": "第二行"}}, nil
}

func repeatedTabsPage(t *testing.T, container string) *Page {
	t.Helper()
	tabs := withChildren("tabs", "core.tabs", `{"advanced":{"customId":"tabs-anchor"},"tabs":[{"label":"甲"},{"label":"乙"}]}`,
		probeNode("first", "core.text", `{"text":"甲行","advanced":{"customId":"first-anchor"}}`),
		probeNode("second", "core.text", `{"text":"乙行"}`))
	rating := probeNode("stars", "core.rating", `{"value":2.5,"max":5}`)
	outer := withChildren("stack", "core.cardstack", `{"collectionSource":"content:article","cardTitleField":"title"}`, tabs, rating)
	marquee := withChildren("track", "core.marquee", `{}`, tabs, rating)
	switch container {
	case "marquee":
		outer = marquee
	case "nested":
		outer.Children = []*core.Node{marquee}
	}
	return &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: []*core.Node{outer}}
}

func TestRepeatedWidgetDOMIdentity(t *testing.T) {
	set := frontendComponentSet(t)
	for name, copies := range map[string]int{"collection": 2, "marquee": 2, "nested": 4} {
		t.Run(name, func(t *testing.T) {
			page := repeatedTabsPage(t, name)
			before, err := json.Marshal(page)
			if err != nil {
				t.Fatal(err)
			}
			compile := func() string {
				cp, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish), WithCollectionResolver(repeatedWidgetRows{}))
				if err != nil {
					t.Fatal(err)
				}
				return renderOrFatal(t, cp)
			}
			doc := compile()
			after, err := json.Marshal(page)
			if err != nil || string(before) != string(after) || compile() != doc {
				t.Fatal("重复编译改变了 AST 或产物字节")
			}
			tree, err := html.Parse(strings.NewReader(doc))
			if err != nil {
				t.Fatal(err)
			}
			ids, groups := map[string]bool{}, map[string]int{}
			var instances, inertTracks int
			for n := range tree.Descendants() {
				a := formFieldAttrs(n)
				if id := a["id"]; id != "" {
					if ids[id] {
						t.Fatalf("页面含重复 DOM ID：%s", id)
					}
					ids[id] = true
				}
				if a["data-copy"] == "1" {
					if _, inert := a["inert"]; !inert || a["aria-hidden"] != "true" {
						t.Fatal("装饰轨道仍可交互或朗读")
					}
					inertTracks++
				}
				if !slices.Contains(strings.Fields(a["class"]), "sky-c-tabs") {
					continue
				}
				instances++
				local := map[string]bool{}
				var labels, panels []string
				for el := range n.Descendants() {
					f := formFieldAttrs(el)
					if f["id"] != "" {
						local[f["id"]] = true
					}
					switch el.DataAtom {
					case atom.Label:
						labels = append(labels, f["for"])
					case atom.Input:
						groups[f["name"]]++
						panels = append(panels, f["aria-controls"])
					}
				}
				if len(labels) != 2 || len(panels) != 2 {
					t.Fatal("页签缺少真实控件")
				}
				for _, id := range append(labels, panels...) {
					if !local[id] {
						t.Fatalf("关联 %s 没有指向本实例", id)
					}
				}
			}
			if !ids["first-anchor"] || !ids["tabs-anchor"] || instances != copies || len(groups) != copies || name != "collection" && inertTracks != copies/2 {
				t.Fatalf("作者锚点/原节点类/单选组/装饰轨道不匹配：实例=%d 组=%v 轨道=%d", instances, groups, inertTracks)
			}
			for group, count := range groups {
				if group == "" || count != 2 {
					t.Fatalf("单选组不独立：%q=%d", group, count)
				}
			}
		})
	}
}

// 动作图仍按作者节点解析；同一副本内的动作命中本份，跳出副本则命中真实的外部目标。
func TestRepeatedWidgetActionTargets(t *testing.T) {
	source := &core.Node{ID: "entry", Actions: map[string]core.ActionTarget{
		"self": {Kind: core.ActionLocal}, "sibling": {Kind: core.ActionInstance, NodeID: "sibling"},
		"outer": {Kind: core.ActionInstance, NodeID: "outer"}, "outside": {Kind: core.ActionInstance, NodeID: "outside"},
	}}
	inner := &core.Node{ID: "inner", Children: []*core.Node{source, {ID: "sibling"}}}
	outer := &core.Node{ID: "stack", Children: []*core.Node{inner, {ID: "outer"}}}
	ctx := core.RenderContext{}
	ctx.SetActionResolver(func(n *core.Node, key string) (core.ResolvedAction, error) {
		target := n.Actions[key]
		id := target.NodeID
		if target.Kind == core.ActionLocal {
			id = n.ID
		}
		return core.ResolvedAction{Kind: target.Kind, InstanceID: id}, nil
	})
	row := ctx.RepeatedCopy(outer, 1)
	copy := row.RepeatedCopy(inner, 1)
	for key, want := range map[string]string{"self": copy.DOMID("entry"), "sibling": copy.DOMID("sibling"), "outer": row.DOMID("outer"), "outside": "outside"} {
		got, err := copy.ResolveAction(source, key)
		if err != nil || got.InstanceID != want {
			t.Errorf("%s: 得到 %s，期望 %s；err=%v", key, got.InstanceID, want, err)
		}
	}
}

func TestPublishedWidgetIdentityBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置 GOWP_JET_BROWSER=1，使用本机 Playwright 与 Chromium 离线验收")
	}
	pages := map[string]*Page{"collection": repeatedTabsPage(t, "collection"), "marquee": repeatedTabsPage(t, "marquee")}
	pages["lightbox"] = frontendPage(t, `[{"id":"photo","type":"core.image","props":{"src":"http://shop.test/photo.svg","alt":"示例图","clickAction":"lightbox","advanced":{"customId":"author-photo"}}}]`)
	pages["drawer"] = frontendPage(t, `[
		{"id":"trigger","type":"core.button","props":{"text":"开启抽屉","value":"drawer-trigger","action":"anchor","advanced":{"customId":"drawer-trigger"}}},
		{"id":"panel","type":"core.container","props":{"tag":"div","position":{"type":"drawer","drawerSide":"right","drawerTriggerId":"drawer-trigger","drawerOverlay":true}},"children":[{"id":"txt","type":"core.text","props":{"text":"面板内容"}}]},
		{"id":"trigger2","type":"core.button","props":{"text":"第二抽屉","value":"side-button","action":"anchor","advanced":{"customId":"side-button"}}},
		{"id":"other","type":"core.container","props":{"tag":"div","position":{"type":"drawer","drawerSide":"left","drawerTriggerId":"side-button"}},"children":[{"id":"other-text","type":"core.text","props":{"text":"第二面板"}}]}
	]`)
	dir := t.TempDir()
	set, src := frontendComponentSet(t), realUISources(t)
	for name, page := range pages {
		cp, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish), WithCollectionResolver(repeatedWidgetRows{}), WithUIStyle(templates.UICSS()), WithUISources(src))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(renderOrFatal(t, cp)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/widget_identity_browser.py", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("离线浏览器验收失败：%v\n%s", err, out)
	}
}

func TestComponentAuthorAnchorOnElement(t *testing.T) {
	set := frontendComponentSet(t)
	cases := map[string]string{"accordion": "div", "counter-prefix": "div", "infobox": "div", "infobox-media-link": "div", "list": "ul", "marquee": "div", "nav": "nav", "slider": "div", "social-buttons": "div", "tabs": "div", "video-local": "div", "image-lightbox": "a", "divider-icon": "div"}
	for _, f := range templateFieldFixtures {
		tag, ok := cases[f.name]
		if !ok {
			continue
		}
		delete(cases, f.name)
		t.Run(f.name, func(t *testing.T) {
			page := frontendPage(t, "["+fixtureDoc(f)+"]")
			node := page.Root[0]
			var props map[string]any
			if err := json.Unmarshal(node.Props, &props); err != nil {
				t.Fatal(err)
			}
			props["advanced"] = map[string]string{"customId": "author-point"}
			raw, err := json.Marshal(props)
			if err != nil {
				t.Fatal(err)
			}
			node.Props = raw
			v, err := NodeViewOf(node, true, fieldContractContext())
			if err != nil {
				t.Fatal(err)
			}
			s, err := executeComponentTemplate(t, set, v)
			if err != nil {
				t.Fatal(err)
			}
			tree, err := html.Parse(strings.NewReader(s))
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			for n := range tree.Descendants() {
				if formFieldAttrs(n)["id"] == "author-point" {
					count++
					if n.Data != tag {
						t.Errorf("锚点落在 %s，而非 %s", n.Data, tag)
					}
				}
			}
			if count != 1 {
				t.Fatalf("作者锚点出现 %d 次", count)
			}
		})
	}
	if len(cases) != 0 {
		t.Fatalf("遗漏夹具：%v", cases)
	}
}
