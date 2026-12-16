package globalref_test

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type mapBlockResolver map[string][]*core.Node

func (m mapBlockResolver) ResolveBlockRoot(id string) ([]*core.Node, error) {
	return m[id], nil
}

type recordingUsage struct{ blocks []string }

func (u *recordingUsage) UseMenu(string)       {}
func (u *recordingUsage) UseNavigation(string) {}
func (u *recordingUsage) UseBlock(id string)   { u.blocks = append(u.blocks, id) }

func Raw(s string) json.RawMessage { return json.RawMessage(s) }

// 端到端：含 Variant + 文本/富文本/图片/链接/显隐类型化 Prop + 默认与
// 重复具名 Slot 的全局块，实例参数覆盖变体默认值并注入页面子节点。
func TestGlobalrefComponentInterfaceVariantsPropsSlots(t *testing.T) {
	iface := `{
		"props": [
			{"name":"headingText","type":"text","nodeId":"hd","field":"text","default":"默认标题"},
			{"name":"bodyHtml","type":"html","nodeId":"body","field":"text","default":"<p>默认富文本</p>"},
			{"name":"heroImage","type":"image","nodeId":"hero","field":"src","default":"https://example.test/default.jpg"},
			{"name":"ctaUrl","type":"url","nodeId":"cta","field":"value","default":"https://example.test/old"},
			{"name":"showBanner","type":"visibility","nodeId":"hidden","default":"true"}
		],
		"variants": [
			{"key":"dark","label":"深色","params":{"headingText":"变体标题","heroImage":"https://example.test/variant.jpg"}},
			{"key":"compact","label":"紧凑"}
		],
		"slots": [{"name":"default"},{"name":"title"}]
	}`
	ifaceProps, _ := json.Marshal(map[string]any{
		"name":      core.InterfaceSlotName,
		"interface": json.RawMessage(iface),
	})
	roots := []*core.Node{
		{ID: "iface", Type: "core.slot", Props: ifaceProps},
		{ID: "hd", Type: "core.heading", Props: Raw(`{"text":"默认标题","tag":"h2"}`)},
		{ID: "body", Type: "core.text", Props: Raw(`{"text":"默认正文"}`)},
		{ID: "hero", Type: "core.image", Props: Raw(`{"src":{"desktop":"https://example.test/default.jpg"},"alt":"图"}`)},
		{ID: "cta", Type: "core.button", Props: Raw(`{"text":"按钮","action":"external","value":"https://example.test/old"}`)},
		{ID: "hidden", Type: "core.text", Props: Raw(`{"mode":"plaintext","text":"隐藏分支内容"}`)},
		{ID: "box", Type: "core.container", Props: Raw(`{"tag":"div"}`), Children: []*core.Node{
			{ID: "slot-d", Type: "core.slot", Props: Raw(`{"name":"default"}`)},
			{ID: "slot-t1", Type: "core.slot", Props: Raw(`{"name":"title"}`)},
			{ID: "slot-t2", Type: "core.slot", Props: Raw(`{"name":"title"}`)},
		}},
	}
	ref := &core.Node{
		ID: "ref1", Type: "core.globalref",
		Props: Raw(`{"blockId":"blk-1","variant":"dark","params":{"headingText":"实例标题","bodyHtml":"<p>实例富文本</p>","heroImage":"https://example.test/hero.jpg","ctaUrl":"https://example.test/promo","showBanner":"false"}}`),
		Children: []*core.Node{
			{ID: "page-default", Type: "core.text", Props: Raw(`{"mode":"plaintext","text":"页面默认插槽内容"}`)},
			{ID: "page-title", Name: "title", Type: "core.heading", Props: Raw(`{"text":"具名插槽标题","tag":"h3"}`)},
		},
	}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root:     []*core.Node{ref},
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	usage := &recordingUsage{}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithBlockResolver(mapBlockResolver{"blk-1": roots}),
		builder.WithUsageRecorder(usage))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	html := compiled.HTML
	for _, want := range []string{"实例标题", "<p>实例富文本</p>", "https://example.test/hero.jpg", "https://example.test/promo", "页面默认插槽内容", "具名插槽标题"} {
		if !strings.Contains(html, want) {
			t.Errorf("编译输出缺少 %q:\n%s", want, html)
		}
	}
	for _, bad := range []string{"变体标题", "默认标题", "https://example.test/default.jpg", "https://example.test/old", "隐藏分支内容"} {
		if strings.Contains(html, bad) {
			t.Errorf("编译输出不应出现 %q:\n%s", bad, html)
		}
	}
	if got := strings.Count(html, "具名插槽标题"); got != 2 {
		t.Errorf("两个同名 title 插槽都应注入子节点，实际出现 %d 次:\n%s", got, html)
	}
	if len(usage.blocks) == 0 || usage.blocks[0] != "blk-1" {
		t.Errorf("块依赖应记入 usage recorder: %v", usage.blocks)
	}
}

// 旧文档（没有 ComponentInterface）行为必须保持不变：只应用 Translatable 白名单覆盖。
func TestGlobalrefLegacyBlockStillWorks(t *testing.T) {
	roots := []*core.Node{
		{ID: "hd", Type: "core.heading", Props: Raw(`{"text":"旧主块标题","tag":"h2"}`)},
	}
	ref := &core.Node{ID: "ref1", Type: "core.globalref", Props: Raw(`{"blockId":"blk-old","overrides":{"hd":{"text":"实例覆盖"}}}`)}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root:     []*core.Node{ref},
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithBlockResolver(mapBlockResolver{"blk-old": roots}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(compiled.HTML, "实例覆盖") {
		t.Fatalf("旧覆盖语义应保持:\n%s", compiled.HTML)
	}
}
