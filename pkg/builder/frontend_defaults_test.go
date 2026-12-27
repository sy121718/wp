package builder

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func frontendComponentSet(t *testing.T) *jet.Set {
	t.Helper()
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	return set
}

func frontendPage(t *testing.T, root string) *Page {
	t.Helper()
	page, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":` + root + `}`))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	return page
}

// TestEmptyPropsMatrix 是 T1+T2 共用的最终矩阵：只断言最终状态。
func TestEmptyPropsMatrix(t *testing.T) {
	var passed, incomplete, invalid []string
	for _, typeName := range core.Types() {
		page := frontendPage(t, `[{"id":"n1","type":"`+typeName+`","props":{}}]`)
		ids, err := ValidatePageTolerant(page)
		switch {
		case err == nil && ids["n1"]:
			incomplete = append(incomplete, typeName)
		case err == nil:
			passed = append(passed, typeName)
		case errors.Is(err, core.ErrIncompleteNode):
			incomplete = append(incomplete, typeName)
		default:
			invalid = append(invalid, typeName)
			t.Logf("普通错误 %s: %v", typeName, err)
		}
	}
	// 组件清单与目录的一致性由 cmd/gen-components + 架构门禁保障；这里只守性质：
	// 1. 注册集非空，且空 props 只允许「直接通过」或「incomplete」，不允许普通报错；
	// 2. 必须选填内容的组件（wantIncomplete）不得意外通过空 props 校验。
	if len(core.Types()) == 0 {
		t.Fatal("已注册组件类型数为 0")
	}
	if len(invalid) != 0 {
		t.Errorf("空 props 普通错误 = %d，期望 0: %v", len(invalid), invalid)
	}
	wantIncomplete := []string{"core.accordion", "core.arcgallery", "core.button", "core.compareimage", "core.flowmenu", "core.gallery", "core.globalref", "core.heading", "core.image", "core.imagecarousel", "core.infoboxcarousel", "core.layoutSlot", "core.marquee", "core.slider", "core.tabs", "core.text"}
	incSet := make(map[string]bool, len(incomplete))
	for _, tp := range incomplete {
		incSet[tp] = true
	}
	for _, want := range wantIncomplete {
		if !incSet[want] {
			t.Errorf("组件 %s 空 props 应当落入 incomplete，实际没有（passed=%v）", want, slices.Contains(passed, want))
		}
	}
	t.Logf("已审计组件 %d 个（空 props 通过 %d，incomplete %d）", len(core.Types()), len(passed), len(incomplete))
}

// 内容性默认值只服务编辑器插入：预览不得渲染第三方占位图或示例文案，发布必须被
// incomplete 阻断；编辑器的 Palette 仍保留这些默认值给新节点打底。
func TestContentDefaultsEditorOnly(t *testing.T) {
	set := frontendComponentSet(t)
	cases := []struct {
		typeName, contentKey, placeholder string
	}{
		{"core.image", "src", "placehold.co"},
		{"core.text", "text", "在这里输入正文内容。"},
		{"core.gallery", "items", "图集占位图"},
		{"core.button", "text", "了解更多"},
		{"core.heading", "text", "新标题"},
	}
	for _, tc := range cases {
		t.Run(tc.typeName, func(t *testing.T) {
			meta, ok := core.PaletteOf(tc.typeName)
			if !ok || meta.DefaultProps[tc.contentKey] == nil {
				t.Fatalf("编辑器 Palette 仍应保留内容默认值 %q", tc.contentKey)
			}
			page := frontendPage(t, `[{"id":"n1","type":"`+tc.typeName+`","props":{}}]`)
			preview, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePreview))
			if err != nil {
				t.Fatalf("预览应降级而非失败: %v", err)
			}
			if !strings.Contains(preview.HTML, `data-sky-incomplete="true"`) {
				t.Fatalf("空内容预览必须标记 incomplete，实际 HTML:\n%s", preview.HTML)
			}
			if strings.Contains(preview.HTML, tc.placeholder) {
				t.Fatalf("内容默认值泄漏到预览产物：%q\n%s", tc.placeholder, preview.HTML)
			}
			if _, err = Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish)); !errors.Is(err, core.ErrIncompleteNode) {
				t.Fatalf("发布必须被 incomplete 阻断，实际: %v", err)
			}
		})
	}
}

func TestIncompleteInvalidPrecedence(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want string
	}{
		{name: "手风琴未填优先非法枚举", doc: `[{"id":"n1","type":"core.accordion","props":{"titleAlign":"bad"}}]`, want: "invalid"},
		{name: "跑马灯未填优先非法方向", doc: `[{"id":"n1","type":"core.marquee","props":{"direction":"sideways"}}]`, want: "invalid"},
		{name: "页签未填优先非法枚举", doc: `[{"id":"n1","type":"core.tabs","props":{"navAlign":"bad"}}]`, want: "invalid"},
		{name: "全局块超长引用", doc: `[{"id":"n1","type":"core.globalref","props":{"blockId":"` + strings.Repeat("a", 65) + `"}}]`, want: "invalid"},
		{name: "结构槽位未知值", doc: `[{"id":"n1","type":"core.layoutSlot","props":{"slot":"bogus"}}]`, want: "invalid"},
		{name: "结构槽位空值", doc: `[{"id":"n1","type":"core.layoutSlot","props":{}}]`, want: "incomplete"},
		{name: "标题空文本加非法字重", doc: `[{"id":"n1","type":"core.heading","props":{"text":"","advanced":{"fontWeight":{"desktop":"bad"}}}}]`, want: "invalid"},
		{name: "页签未完成但动作非法", doc: `[{"id":"n1","type":"core.tabs","props":{},"actions":{"click":{"kind":"page","pageId":"p1"}}}]`, want: "invalid"},
		{name: "手风琴有子节点但标题数不匹配", doc: `[{"id":"n1","type":"core.accordion","props":{"items":[]},"children":[{"id":"c1","type":"core.text","props":{"text":"内容"}}]}]`, want: "invalid"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := frontendPage(t, tc.doc)
			ids, err := ValidatePageTolerant(page)
			switch tc.want {
			case "incomplete":
				if err != nil {
					t.Fatalf("期望未完成，得到错误: %v", err)
				}
				if !ids["n1"] {
					t.Fatal("期望标记为未完成节点")
				}
			default:
				if err == nil {
					t.Fatal("期望普通错误，得到通过")
				}
				if errors.Is(err, core.ErrIncompleteNode) {
					t.Fatalf("非法配置不得降级为未完成: %v", err)
				}
			}
		})
	}
}

func TestClearedFieldMatrix(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want string
	}{
		{name: "标题清空为空串", doc: `[{"id":"n1","type":"core.heading","props":{"text":""}}]`, want: "incomplete"},
		{name: "标题清空为 null", doc: `[{"id":"n1","type":"core.heading","props":{"text":null}}]`, want: "incomplete"},
		{name: "标题文本写成数组", doc: `[{"id":"n1","type":"core.heading","props":{"text":[]}}]`, want: "invalid"},
		{name: "标题合法绑定", doc: `[{"id":"n1","type":"core.heading","props":{"text":"","binding":{"field":"article.title"}}}]`, want: "pass"},
		{name: "标题非法绑定", doc: `[{"id":"n1","type":"core.heading","props":{"text":"","binding":{"field":"bad path"}}}]`, want: "invalid"},
		{name: "页签显式空数组", doc: `[{"id":"n1","type":"core.tabs","props":{"tabs":[]}}]`, want: "incomplete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := frontendPage(t, tc.doc)
			ids, err := ValidatePageTolerant(page)
			switch tc.want {
			case "incomplete":
				if err != nil || !ids["n1"] {
					t.Fatalf("期望未完成: err=%v ids=%v", err, ids)
				}
			case "pass":
				if err != nil || ids["n1"] {
					t.Fatalf("期望通过: err=%v ids=%v", err, ids)
				}
			default:
				if err == nil || errors.Is(err, core.ErrIncompleteNode) {
					t.Fatalf("期望普通错误，得到 %v", err)
				}
			}
		})
	}
}

func TestClearedFieldPreviewAndPublish(t *testing.T) {
	set := frontendComponentSet(t)
	for _, doc := range []string{
		`[{"id":"bad-node","type":"core.heading","props":{"text":""}}]`,
		`[{"id":"bad-node","type":"core.tabs","props":{}}]`,
	} {
		page := frontendPage(t, doc)
		preview, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePreview))
		if err != nil {
			t.Fatalf("清空字段应可预览: %v", err)
		}
		if !strings.Contains(preview.HTML, `data-sky-incomplete="true"`) || !strings.Contains(preview.HTML, `data-sky-id="bad-node"`) {
			t.Fatalf("预览缺少节点占位: %s", preview.HTML)
		}
		_, err = Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
		if !errors.Is(err, core.ErrIncompleteNode) || !strings.Contains(err.Error(), "bad-node") {
			t.Fatalf("发布应拒绝并定位节点: %v", err)
		}
	}
}

func TestDefaultsPartialNestedObject(t *testing.T) {
	page := frontendPage(t, `[{"id":"box","type":"core.container","props":{"layout":{"flex":{"gap":"24px"}}}}]`)
	work, err := ClonePageWithDefaults(page)
	if err != nil {
		t.Fatalf("ClonePageWithDefaults: %v", err)
	}
	var props map[string]any
	if err = json.Unmarshal(work.Root[0].Props, &props); err != nil {
		t.Fatalf("解析工作副本失败: %v", err)
	}
	layout, _ := props["layout"].(map[string]any)
	flex, _ := layout["flex"].(map[string]any)
	// 默认值形状是三端对象；显式提供的 gap 原样保留（默认值只补缺失键）。
	direction, _ := flex["direction"].(map[string]any)
	if layout["engine"] != "flex" || flex["gap"] != "24px" || direction["desktop"] != "column" {
		t.Fatalf("嵌套默认值合并错误: layout=%v flex=%v", layout, flex)
	}
	box, _ := props["advanced"].(map[string]any)
	padding, _ := box["padding"].(map[string]any)
	if padding["desktop"].(map[string]any)["top"] != "32px" {
		t.Fatalf("缺失嵌套对象未补默认值: %v", padding)
	}
	if props["tag"] != "section" {
		t.Fatalf("顶层缺键未补默认值: %v", props)
	}
}

func TestValidateDoesNotMutatePage(t *testing.T) {
	page := frontendPage(t, `[
		{"id":"box","type":"core.container","props":{},"children":[
			{"id":"h1","type":"core.heading","props":{"text":"标题"}},
			{"id":"btn","type":"core.button","props":{"text":"按钮"}}
		]}
	]`)
	before, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidatePage(page); err != nil {
		t.Fatalf("ValidatePage: %v", err)
	}
	if _, err = ValidatePageTolerant(page); err != nil {
		t.Fatalf("ValidatePageTolerant: %v", err)
	}
	after, _ := json.Marshal(page)
	if string(before) != string(after) {
		t.Fatalf("校验修改了原始文档:\nbefore=%s\nafter=%s", before, after)
	}
	if string(page.Root[0].Props) != `{}` || string(page.Root[0].Children[1].Props) != `{"text":"按钮"}` {
		t.Fatalf("原始 props 被补值: %s / %s", page.Root[0].Props, page.Root[0].Children[1].Props)
	}
}

func TestCompileDoesNotMutatePage(t *testing.T) {
	page := frontendPage(t, `[
		{"id":"box","type":"core.container","props":{},"children":[
			{"id":"h1","type":"core.heading","props":{}},
			{"id":"txt","type":"core.text","props":{}}
		]}
	]`)
	before, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	set := frontendComponentSet(t)
	first, err := Compile(page, WithComponentSet(set))
	if err != nil {
		t.Fatalf("预览编译: %v", err)
	}
	second, err := Compile(page, WithComponentSet(set))
	if err != nil {
		t.Fatalf("第二次预览编译: %v", err)
	}
	if first.HTML != second.HTML || first.CSS != second.CSS {
		t.Fatal("同一输入与同一冻结依赖的编译产物不一致")
	}
	after, _ := json.Marshal(page)
	if string(before) != string(after) {
		t.Fatalf("编译修改了原始文档:\nbefore=%s\nafter=%s", before, after)
	}
}

func TestDefaultsIsolation(t *testing.T) {
	page := frontendPage(t, `[{"id":"box","type":"core.container","props":{}}]`)
	work, err := ClonePageWithDefaults(page)
	if err != nil {
		t.Fatal(err)
	}
	var props map[string]any
	if err = json.Unmarshal(work.Root[0].Props, &props); err != nil {
		t.Fatal(err)
	}
	layout := props["layout"].(map[string]any)
	flex := layout["flex"].(map[string]any)
	flex["gap"] = "99px"
	patched, _ := json.Marshal(props)
	work.Root[0].Props = patched
	work.Root[0].Actions = map[string]core.ActionTarget{"click": {Kind: core.ActionPage, PageID: "p1"}}
	work.Root[0].Children = append(work.Root[0].Children, &core.Node{ID: "c1", Type: "core.text"})

	if string(page.Root[0].Props) != `{}` {
		t.Fatalf("修改副本 props 影响了原对象: %s", page.Root[0].Props)
	}
	if page.Root[0].Actions != nil {
		t.Fatal("修改副本 actions 影响了原对象")
	}
	if len(page.Root[0].Children) != 0 {
		t.Fatal("修改副本 children 影响了原对象")
	}

	fresh, err := ClonePageWithDefaults(page)
	if err != nil {
		t.Fatal(err)
	}
	var freshProps map[string]any
	_ = json.Unmarshal(fresh.Root[0].Props, &freshProps)
	freshFlex := freshProps["layout"].(map[string]any)["flex"].(map[string]any)
	freshGap, _ := freshFlex["gap"].(map[string]any)
	if freshGap["desktop"] != "16px" {
		t.Fatalf("默认值源被副本修改污染: %v", freshFlex)
	}
	meta, _ := core.PaletteOf("core.container")
	box := meta.DefaultProps["advanced"].(map[string]any)
	padding := box["padding"].(map[string]any)
	if padding["desktop"].(map[string]any)["top"] != "32px" {
		t.Fatalf("注册期默认值源被修改: %v", meta.DefaultProps)
	}
}

func cachedBlockRoots() map[string][]*core.Node {
	return map[string][]*core.Node{
		"shared": {
			{ID: "bh", Type: "core.heading", Props: json.RawMessage(`{"text":"新标题"}`)},
			{ID: "bct", Type: "core.container", Props: json.RawMessage(`{"layout":{"flex":{"gap":"24px"}}}`), Children: []*core.Node{
				{ID: "bct-h", Type: "core.heading", Props: json.RawMessage(`{"text":"新标题"}`)},
			}},
		},
	}
}

func TestReferencedNodeDefaults(t *testing.T) {
	page := frontendPage(t, `[
		{"id":"ref","type":"core.globalref","props":{"blockId":"shared"}},
		{"id":"slot","type":"core.layoutSlot","props":{"slot":"header","blockId":"shared"}}
	]`)
	resolver := &mockBlockResolver{roots: cachedBlockRoots()}
	before, _ := json.Marshal(resolver.roots)
	set := frontendComponentSet(t)
	opts := []CompileOption{WithComponentSet(set), WithBlockResolver(resolver)}

	compiled, err := Compile(page, opts...)
	if err != nil {
		t.Fatalf("引用块编译: %v", err)
	}
	if strings.Count(compiled.HTML, "新标题") != 4 {
		t.Fatalf("引用块/槽位默认值未生效，实际 HTML:\n%s", compiled.HTML)
	}
	if !strings.Contains(compiled.CSS, "gap: 24px") {
		t.Fatalf("引用块部分嵌套对象覆盖丢失:\n%s", compiled.CSS)
	}
	after, _ := json.Marshal(resolver.roots)
	if string(before) != string(after) {
		t.Fatalf("resolver 缓存树被修改:\nbefore=%s\nafter=%s", before, after)
	}
	if _, err = Compile(page, opts...); err != nil {
		t.Fatalf("resolver 复用同一树第二次编译: %v", err)
	}
	after2, _ := json.Marshal(resolver.roots)
	if string(before) != string(after2) {
		t.Fatalf("resolver 复用同一树多次时内容被修改:\nbefore=%s\nafter=%s", before, after2)
	}
}

func TestStructureSlotReferencedDefaults(t *testing.T) {
	page := frontendPage(t, `[]`)
	resolver := &mockBlockResolver{roots: cachedBlockRoots()}
	before, _ := json.Marshal(resolver.roots)
	compiled, err := Compile(page,
		WithComponentSet(frontendComponentSet(t)),
		WithBlockResolver(resolver),
		WithStructureSlots(StructureSlot{Slot: SlotHeader, BlockID: "shared"}),
	)
	if err != nil {
		t.Fatalf("结构槽位编译: %v", err)
	}
	if !strings.Contains(compiled.HTML, "新标题") {
		t.Fatalf("结构槽位引用的块没有默认值:\n%s", compiled.HTML)
	}
	after, _ := json.Marshal(resolver.roots)
	if string(before) != string(after) {
		t.Fatal("结构槽位编译修改了 resolver 缓存树")
	}
}

func TestMenuPanelReferencedDefaults(t *testing.T) {
	resolver := &mockBlockResolver{roots: cachedBlockRoots()}
	before, _ := json.Marshal(resolver.roots)
	ctx := &core.RenderContext{
		Context:         context.Background(),
		CSS:             core.NewCSSBuckets(),
		Features:        core.NewFeatureSet(),
		IncompleteNodes: map[string]bool{},
		AllowIncomplete: true,
		Block:           resolver,
	}
	render := panelRenderer(ctx, resolver, frontendComponentSet(t))
	html, err := render("shared")
	if err != nil {
		t.Fatalf("菜单悬浮面板渲染: %v", err)
	}
	if !strings.Contains(html, "新标题") {
		t.Fatalf("菜单面板引用的块没有默认值:\n%s", html)
	}
	after, _ := json.Marshal(resolver.roots)
	if string(before) != string(after) {
		t.Fatal("菜单面板渲染修改了 resolver 缓存树")
	}
}

func TestMetricUnitsAndPlanCurrency(t *testing.T) {
	set := frontendComponentSet(t)
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		page := frontendPage(t, `[
			{"id":"m","type":"core.glassmetrics","props":{"items":[{"title":"水温","value":"92 ℃"},{"title":"流量","value":"40 m³/h"}]}},
			{"id":"a","type":"core.pricingtoggle","props":{"plans":[{"name":"个人","monthlyPrice":"¥19","yearlyPrice":"¥190"}]}},
			{"id":"b","type":"core.pricingtoggle","props":{"pricePrefix":"€","plans":[{"name":"团队","monthlyPrice":"79","yearlyPrice":"790"}]}}
		]`)
		out, err := Compile(page, WithComponentSet(set), WithCompileMode(mode))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"92 ℃", "40 m³/h", "¥19", "¥190", `class="sky-pt-currency">€`} {
			if !strings.Contains(out.HTML, want) {
				t.Errorf("模式 %v 缺少 %q", mode, want)
			}
		}
		if strings.Contains(out.HTML, `class="sky-pt-currency">¥`) {
			t.Error("重复补入了默认货币符号")
		}
	}
}
