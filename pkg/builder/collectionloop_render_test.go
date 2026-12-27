package builder

import (
	"context"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// loopCollectionSource 是只回一组固定项的集合源，用来验证循环体复刻次数与截断。
type loopCollectionSource struct {
	items []map[string]any
	calls int
	// lastFilter 记最后一次收到的筛选条件，用来断言 current 占位已在编译期求值。
	lastFilter map[string]string
}

func (s *loopCollectionSource) ResolveCollection(_ context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	s.calls++
	s.lastFilter = filter
	return s.items, nil
}

func loopPage(props string, field string) *Page {
	return &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{
			{
				ID:       "loop",
				Type:     "core.collectionLoop",
				Props:    json.RawMessage(props),
				Bindings: nil,
				Children: []*core.Node{
					{
						ID:       "t",
						Type:     "core.text",
						Props:    json.RawMessage(`{"mode":"plaintext","text":"占位"}`),
						Bindings: map[string]core.PropBinding{"text": {Field: field}},
					},
				},
			},
		},
	}
}

func TestCollectionLoopRepeatsChildrenPerItem(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	src := &loopCollectionSource{items: []map[string]any{
		{"title": "第一篇"},
		{"title": "第二篇"},
		{"title": "第三篇"},
	}}
	compiled, err := Compile(loopPage(`{"source":"content:article","columns":2,"limit":2}`, "item.title"),
		WithComponentSet(set), WithCollectionResolver(src), WithContentResolver(stubPropResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, "第一篇") || !strings.Contains(compiled.HTML, "第二篇") {
		t.Fatalf("循环体应按项复刻子节点:\n%s", compiled.HTML)
	}
	if strings.Contains(compiled.HTML, "第三篇") {
		t.Fatalf("limit=2 必须截断第三项:\n%s", compiled.HTML)
	}
	if got := strings.Count(compiled.HTML, "sky-loop-item"); got != 2 {
		t.Fatalf("循环项数 = %d，期望 2:\n%s", got, compiled.HTML)
	}
	if !strings.Contains(compiled.CSS, "repeat(2, minmax(0, 1fr))") {
		t.Fatalf("每行条数应写进网格列:\n%s", compiled.CSS)
	}
}

func TestCollectionLoopArrayFieldItems(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	src := &loopCollectionSource{}
	compiled, err := Compile(loopPage(`{"field":"product.images"}`, "item.value"),
		WithComponentSet(set), WithCollectionResolver(src),
		WithContentResolver(stubPropResolver{"product.images": `["甲","乙"]`}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	for _, want := range []string{"甲", "乙"} {
		if !strings.Contains(compiled.HTML, want) {
			t.Fatalf("数组字段应逐项复刻子节点，缺 %q:\n%s", want, compiled.HTML)
		}
	}
	if src.calls != 0 {
		t.Fatalf("配了数组字段时不应再查集合源，calls=%d", src.calls)
	}
}

func TestCollectionLoopEmptyModes(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	src := &loopCollectionSource{}

	compiled, err := Compile(loopPage(`{"source":"content:article","emptyMode":"text","emptyText":"没有商品"}`, "item.title"),
		WithComponentSet(set), WithCollectionResolver(src), WithContentResolver(stubPropResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, "sky-loop-empty") || !strings.Contains(compiled.HTML, "没有商品") {
		t.Fatalf("空集合 + text 应输出空态:\n%s", compiled.HTML)
	}

	compiled, err = Compile(loopPage(`{"source":"content:article","emptyMode":"hide"}`, "item.title"),
		WithComponentSet(set), WithCollectionResolver(src), WithContentResolver(stubPropResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if strings.Contains(compiled.HTML, "sky-loop") {
		t.Fatalf("空集合 + hide 不应输出任何容器:\n%s", compiled.HTML)
	}
}
func loopNode(id string, props string) *core.Node {
	return &core.Node{ID: id, Type: "core.text", Props: json.RawMessage(props)}
}

func loopPageWith(props string, children ...*core.Node) *Page {
	return &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{
			{ID: "loop", Type: "core.collectionLoop", Props: json.RawMessage(props), Children: children},
		},
	}
}

func TestCollectionLoopSortsAndPages(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	src := &loopCollectionSource{items: []map[string]any{
		{"title": "便宜", "price": float64(100)},
		{"title": "最贵", "price": float64(900)},
		{"title": "中间", "price": float64(500)},
	}}
	child := loopNode("t", `{"mode":"plaintext","text":"占位"}`)
	child.Bindings = map[string]core.PropBinding{"text": {Field: "item.title"}}

	compiled, err := Compile(loopPageWith(`{"source":"content:product","sortBy":"price","sortDir":"desc","pageSize":2}`, child),
		WithComponentSet(set), WithCollectionResolver(src), WithContentResolver(stubPropResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, "sky-loop-paged") {
		t.Fatalf("分页模式应输出外壳:\n%s", compiled.HTML)
	}
	if got := strings.Count(compiled.HTML, `class="sky-loop sky-loop-page"`); got != 2 {
		t.Fatalf("3 项 + 每页 2 条应切 2 页，实际 %d:\n%s", got, compiled.HTML)
	}
	for _, want := range []string{"#sky-loop-loop-p1", "#sky-loop-loop-p2"} {
		if !strings.Contains(compiled.HTML, want) {
			t.Fatalf("页码链接缺 %s:\n%s", want, compiled.HTML)
		}
	}
	first, second := strings.Index(compiled.HTML, "最贵"), strings.Index(compiled.HTML, "中间")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("降序排序应让最贵排在前:\n%s", compiled.HTML)
	}
	if strings.Index(compiled.HTML, "便宜") < second {
		t.Fatalf("第三项应按原序排在最后:\n%s", compiled.HTML)
	}
}

func TestCollectionLoopEmptyNodeTemplate(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	body := loopNode("body", `{"mode":"plaintext","text":"占位"}`)
	empty := loopNode("empty", `{"mode":"plaintext","text":"空态子节点"}`)

	compiled, err := Compile(loopPageWith(`{"source":"content:article","emptyMode":"node"}`, body, empty),
		WithComponentSet(set), WithCollectionResolver(&loopCollectionSource{}), WithContentResolver(stubPropResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, "空态子节点") || strings.Contains(compiled.HTML, "sky-loop-empty") {
		t.Fatalf("空态子节点模式应渲染第二个子节点:\n%s", compiled.HTML)
	}
}

func TestCollectionLoopItemEntityPrefix(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	child := loopNode("t", `{"mode":"plaintext","text":"占位"}`)
	child.Bindings = map[string]core.PropBinding{"text": {Field: "product.name"}}

	compiled, err := Compile(loopPageWith(`{"source":"content:product"}`, child),
		WithComponentSet(set), WithCollectionResolver(&loopCollectionSource{items: []map[string]any{{"name": "循环里的商品"}}}),
		WithContentResolver(stubPropResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, "循环里的商品") {
		t.Fatalf("循环内应能用 product.name 取当前项:\n%s", compiled.HTML)
	}
}
func TestCollectionLoopFilterCurrentResolvesAndExcludesSelf(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	child := loopNode("t", `{"mode":"plaintext","text":"占位"}`)
	child.Bindings = map[string]core.PropBinding{"text": {Field: "item.name"}}

	src := &loopCollectionSource{items: []map[string]any{
		{"id": "p1", "name": "当前商品"},
		{"id": "p2", "name": "关联商品"},
	}}
	compiled, err := Compile(loopPageWith(`{"source":"content:product","filter":{"relatedTo":"current"}}`, child),
		WithComponentSet(set), WithCollectionResolver(src),
		WithContentResolver(stubPropResolver{"product.id": "p1"}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if got := src.lastFilter["relatedTo"]; got != "p1" {
		t.Fatalf("current 应解析成当前实体 id，实际 %q（filter=%v）", got, src.lastFilter)
	}
	if strings.Contains(compiled.HTML, "当前商品") {
		t.Fatalf("关联推荐不该把当前实体算进结果:\n%s", compiled.HTML)
	}
	if !strings.Contains(compiled.HTML, "关联商品") {
		t.Fatalf("关联项应照常渲染:\n%s", compiled.HTML)
	}
}

func TestCollectionLoopFilterTakesPrecedenceOverShortcut(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	child := loopNode("t", `{"mode":"plaintext","text":"占位"}`)
	child.Bindings = map[string]core.PropBinding{"text": {Field: "item.name"}}
	src := &loopCollectionSource{}

	_, err = Compile(loopPageWith(`{"source":"content:article","filter":{"category":"c1"},"filterKey":"category","filterValue":"c9"}`, child),
		WithComponentSet(set), WithCollectionResolver(src),
		WithContentResolver(stubPropResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if got := src.lastFilter["category"]; got != "c1" {
		t.Fatalf("Filter 应压过 filterKey 快捷形式，实际 %q（filter=%v）", got, src.lastFilter)
	}
}

func TestCollectionLoopCanvasShowsSampleItems(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	child := loopNode("t", `{"mode":"plaintext","text":"占位"}`)
	child.Bindings = map[string]core.PropBinding{"text": {Field: "item.name"}}

	compiled, err := Compile(loopPageWith(`{"source":"content:product"}`, child),
		WithComponentSet(set), WithCollectionResolver(&loopCollectionSource{}),
		WithContentResolver(stubPropResolver{}), WithCanvasSlotFrames())
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, `data-sky-loop-sample="1"`) {
		t.Fatalf("画布空集合应标记样本项:\n%s", compiled.HTML)
	}
	if got := strings.Count(compiled.HTML, "sky-loop-item"); got != 3 {
		t.Fatalf("画布应给 3 个样本项，实际 %d:\n%s", got, compiled.HTML)
	}
	for _, want := range []string{"样本商品 1", "样本商品 3"} {
		if !strings.Contains(compiled.HTML, want) {
			t.Fatalf("样本项应能被 item.name 取到，缺 %q:\n%s", want, compiled.HTML)
		}
	}
}

func TestCollectionLoopProgressivePagination(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	src := &loopCollectionSource{items: []map[string]any{
		{"name": "A 商品"},
		{"name": "B 商品"},
	}}
	staticCP, err := Compile(
		loopPage(`{"source":"content:product","pageSize":1}`, "product.name"),
		WithComponentSet(set), WithCollectionResolver(src), WithContentResolver(stubPropResolver{}),
	)
	if err != nil {
		t.Fatalf("静态分页 Compile 失败: %v", err)
	}
	if strings.Contains(staticCP.HTML, "hx-get=") || strings.Contains(staticCP.HTML, "hx-push-url=") {
		t.Fatalf("未配置 filterEndpoint 时不应输出 HTMX 属性:\n%s", staticCP.HTML)
	}
	if !strings.Contains(staticCP.HTML, "A 商品") {
		t.Fatalf("静态页首屏内容缺失:\n%s", staticCP.HTML)
	}

	liveCP, err := Compile(
		loopPage(`{"source":"content:product","pageSize":1,"filterEndpoint":"/_fragments/catalog"}`, "product.name"),
		WithComponentSet(set), WithCollectionResolver(src), WithContentResolver(stubPropResolver{}),
	)
	if err != nil {
		t.Fatalf("动态集合 Compile 失败: %v", err)
	}
	for _, want := range []string{
		"A 商品",
		"B 商品",
		`id="sky-loop-sky-c-loop"`,
		`data-sky-loop-endpoint="/_fragments/catalog"`,
		`data-loop-page="/_fragments/catalog?page=1"`,
		`data-loop-page="/_fragments/catalog?page=2"`,
		`href="#sky-loop-loop-p2"`,
	} {
		if !strings.Contains(liveCP.HTML, want) {
			t.Fatalf("动态集合产物缺少 %q:\n%s", want, liveCP.HTML)
		}
	}

	for _, tc := range []struct {
		html     string
		enhanced bool
	}{{staticCP.HTML, false}, {liveCP.HTML, true}} {
		script := uiScriptForTest(t, tc.html, uiSrcForTest())
		if strings.Contains(script, "/* site-loop */") != tc.enhanced || strings.Contains(script, "htmx") || strings.Contains(tc.html, "hx-") {
			t.Fatalf("集合分页选取了错误的脚本 %q", script)
		}
	}

	for _, preview := range []bool{false, true} {
		_, script, err := uiAssetsForScan(liveCP.featureScan(), templates.UICSS(), uiSrcForTest(), preview)
		if err != nil || strings.Contains(script, "/* site-loop */") == preview || strings.Contains(script, "htmx") {
			t.Fatalf("预览=%v 发布脚本不符合预期 %q %v", preview, script, err)
		}
	}
}
