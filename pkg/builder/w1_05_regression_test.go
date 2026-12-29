package builder

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestContainerVideoPosterDoesNotCloseContainerEarly(t *testing.T) {
	set := crosscheckSet(t)
	child := probeNode("child-heading", "core.heading", `{"text":"INSIDE-CHILD-MARK","tag":"h2"}`)
	container := withChildren("bg-video-box", "core.container",
		`{"tag":"div","layout":{"engine":"flex","flex":{}},"visual":{"bgType":{"desktop":"video"},"bgVideo":{"desktop":"https://example.test/v.mp4"},"bgVideoPoster":{"desktop":"https://example.test/p.jpg"}}}`,
		child)
	cp := crosscheckCompile(t, set, []*core.Node{container})
	html := cp.HTML
	childIdx := strings.Index(html, "INSIDE-CHILD-MARK")
	if childIdx < 0 {
		t.Fatalf("子节点内容未输出:\n%s", html)
	}
	start := strings.Index(html, "sky-c-bg-video-box")
	if start < 0 {
		t.Fatalf("找不到容器节点类:\n%s", html)
	}
	openStart := strings.LastIndex(html[:start], "<div")
	if openStart < 0 {
		t.Fatal("找不到容器起始标签")
	}
	closeIdx := matchingDivClose(html, openStart)
	if closeIdx < 0 {
		t.Fatalf("容器 div 开闭不平衡:\n%s", html)
	}
	if childIdx > closeIdx {
		t.Fatalf("子节点落在容器闭合之后（视频封面分支多写了 </div>）")
	}
	if openCount, closeCount := strings.Count(html, "<div"), strings.Count(html, "</div>"); openCount != closeCount {
		t.Fatalf("div 开闭不平衡: <div> %d 个，</div> %d 个", openCount, closeCount)
	}
}

var divTagRe = regexp.MustCompile(`</?div\b[^>]*>`)

func matchingDivClose(html string, openStart int) int {
	depth := 0
	for _, loc := range divTagRe.FindAllStringIndex(html, -1) {
		if loc[0] < openStart {
			continue
		}
		if strings.HasPrefix(html[loc[0]:], "</") {
			depth--
			if depth == 0 {
				return loc[1]
			}
			continue
		}
		depth++
	}
	return -1
}

func TestCollectionLoopValidatesChildrenRecursively(t *testing.T) {
	node := &core.Node{
		ID: "loop-1", Type: "core.collectionLoop",
		Props: json.RawMessage(`{"source":"content:product","columns":2,"limit":4}`),
		Children: []*core.Node{
			{ID: "bad-child", Type: "core.noSuchComponent", Props: json.RawMessage(`{}`)},
		},
	}
	if err := core.ValidateNode(node, map[string]bool{}); err == nil {
		t.Fatal("集合循环的子节点必须被递归校验（未实现 ValidateSelf 会让循环体绕过 ValidatePage）")
	}
}

func TestArticleListValidatesChildrenAndAdvanced(t *testing.T) {
	withKid := &core.Node{
		ID: "al-kids", Type: "core.articleList",
		Props:    json.RawMessage(`{"dataMode":"static","staticItems":[]}`),
		Children: []*core.Node{{ID: "kid-1", Type: "core.heading", Props: json.RawMessage(`{"text":"x"}`)}},
	}
	if err := core.ValidateNode(withKid, map[string]bool{}); err != nil {
		t.Fatalf("合法文章卡片模板被拒绝: %v", err)
	}
	withKid.Children[0].ID = withKid.ID
	if err := core.ValidateNode(withKid, map[string]bool{}); err == nil {
		t.Fatal("必须递归校验卡片模板中的重复节点 ID")
	}
	badAdvanced := &core.Node{
		ID: "al-adv", Type: "core.articleList",
		Props: json.RawMessage(`{"dataMode":"static","staticItems":[],"advanced":{"letterSpacing":"1px;}"}}`),
	}
	if err := core.ValidateNode(badAdvanced, map[string]bool{}); err == nil {
		t.Fatal("文章列表必须校验 Advanced 字段")
	}
}

func TestButtonNormalAndHoverStatesValidated(t *testing.T) {
	for id, style := range map[string]string{"normal": `"advanced":{"backgroundColor":{"desktop":"red;}body{display:none"}}`, "hover": `"hoverBg":"red;}body{display:none"`} {
		node := &core.Node{ID: "btn-" + id, Type: "core.button", Props: json.RawMessage(`{"text":"点我","action":"internal","value":"/",` + style + `}`)}
		if err := core.ValidateNode(node, map[string]bool{}); err == nil {
			t.Errorf("按钮 %s 状态注入值必须被拒绝", id)
		}
	}
}

func TestMobileToolbarRegistersSiteReadAndAlwaysPadsBottom(t *testing.T) {
	theme := DefaultThemeSettings()
	theme.MobileToolbar.Enabled = "mobile"
	theme.MobileToolbar.Items = "home,shop,cart,account"
	theme.MobileToolbar.AutoHide = "on"
	doc, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h","type":"core.heading","props":{"text":"首页"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	cp, err := Compile(doc,
		WithComponentSet(i18nTestComponentSet(t)),
		WithCompileMode(CompileModePublish),
		WithThemeSettings(theme),
		WithProjectID("proj-1"),
		WithTranslator(func(key, fallback string) string { return fallback }),
	)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if _, ok := cp.Features.Attrs()["data-site-read"]; !ok {
		t.Fatal("移动底栏购物车角标必须登记 data-site-read 特征（同页无其他读组件时漏注入 site-data.js）")
	}
	cart := strings.Index(cp.HTML, `id="mobile-cart-count"`)
	refresh := strings.Index(cp.HTML, "data-cart-refresh")
	if cart < 0 || refresh <= cart || !strings.Contains(cp.HTML[cart:refresh], "</a>") {
		t.Fatal("购物车刷新按钮必须位于购物车链接之外")
	}
	if strings.Contains(mobileToolbarCSSSrc, ":not(.sky-has-mobile-bar--autohide)") {
		t.Fatal("AutoHide 启用时也必须恒留底部安全内边距，不得用 :not(autohide) 排除")
	}
	if !strings.Contains(cp.CSS, "body.sky-has-mobile-bar") || !strings.Contains(cp.CSS, "padding-block-end") {
		t.Fatalf("编译样式缺少底栏安全内边距:\n%s", cp.CSS)
	}
}

type explodeBlockResolver struct{}

func (explodeBlockResolver) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	level := 0
	if _, err := fmt.Sscanf(blockID, "B%d", &level); err != nil {
		return nil, err
	}
	if level >= 5 {
		roots := make([]*core.Node, 0, 10)
		for i := range 10 {
			roots = append(roots, &core.Node{ID: fmt.Sprintf("%s-leaf-%d", blockID, i), Type: "core.text", Props: json.RawMessage(`{"mode":"plaintext","text":"leaf"}`)})
		}
		return roots, nil
	}
	roots := make([]*core.Node, 0, 10)
	for i := range 10 {
		roots = append(roots, &core.Node{
			ID: fmt.Sprintf("%s-ref-%d", blockID, i), Type: "core.globalref",
			Props: json.RawMessage(fmt.Sprintf(`{"blockId":"B%d"}`, level+1)),
		})
	}
	return roots, nil
}

func TestBlockExpansionLimits(t *testing.T) {
	if core.MaxBlockExpandDepth != 6 {
		t.Fatalf("MaxBlockExpandDepth 应收紧为 6，实际 %d", core.MaxBlockExpandDepth)
	}
	// 文档节点数上限：1501 个节点直接拒绝。
	nodes := make([]*core.Node, 0, core.MaxDocumentNodes+1)
	for i := range core.MaxDocumentNodes + 1 {
		nodes = append(nodes, &core.Node{ID: fmt.Sprintf("n%d", i), Type: "core.text", Props: json.RawMessage(`{"mode":"plaintext","text":"x"}`)})
	}
	p := &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: nodes}
	if err := ValidatePage(p); err == nil || !strings.Contains(err.Error(), "超过上限") {
		t.Fatalf("超过 MaxDocumentNodes 必须被 ValidatePage 拒绝，实际 %v", err)
	}

	// 跨分支累计展开节点上限：10 叉 × 6 层远超 MaxExpandedNodes。
	doc, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"root-ref","type":"core.globalref","props":{"blockId":"B0"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = Compile(doc, WithComponentSet(crosscheckSet(t)), WithCompileMode(CompileModePublish), WithBlockResolver(explodeBlockResolver{}))
	if err == nil {
		t.Fatal("指数级全局块展开必须被 MaxExpandedNodes 截停")
	}
	if !strings.Contains(err.Error(), "超过上限") && !strings.Contains(err.Error(), "嵌套超过") {
		t.Fatalf("错误应指明节点/深度上限，实际 %v", err)
	}
}
