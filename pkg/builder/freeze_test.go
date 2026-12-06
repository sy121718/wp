package builder

import (
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

const freezeDoc = `{"settings":{"layout":{"mode":"full"}},"root":[
 {"id":"t","type":"core.heading","props":{"tag":"h1"},"bindings":{"text":{"field":"product.name"}}},
 {"id":"loop","type":"core.collectionLoop","props":{"source":"content:product"},"children":[
   {"id":"c","type":"core.text","props":{"mode":"plaintext"},"bindings":{"text":{"field":"item.name"}}}]},
 {"id":"e","type":"core.text","props":{"mode":"plaintext"},"bindings":{"text":{"field":"item.missing"}}}
]}`

func TestFreezeNodeBindingsFillsPropsAndDropsBindings(t *testing.T) {
	ctx := &core.RenderContext{Content: stubPropResolver{"product.name": "夏季衬衫"}}
	out, err := FreezeNodeBindings([]byte(freezeDoc), ctx)
	if err != nil {
		t.Fatalf("固化失败: %v", err)
	}
	page, err := ParsePage(out)
	if err != nil {
		t.Fatalf("固化后的文档解析失败: %v", err)
	}
	if len(page.Root) != 3 {
		t.Fatalf("节点数 = %d，期望 3", len(page.Root))
	}

	title := page.Root[0]
	if len(title.Bindings) != 0 {
		t.Fatalf("固化后应剥离绑定，实际 %v", title.Bindings)
	}
	var props map[string]any
	if err := json.Unmarshal(title.Props, &props); err != nil {
		t.Fatal(err)
	}
	if got, _ := props["text"].(string); got != "夏季衬衫" {
		t.Fatalf("固化后的 text = %q，期望真实值", got)
	}
	if got, _ := props["tag"].(string); got != "h1" {
		t.Fatalf("固化不该丢未绑定属性，tag = %q", got)
	}
}

func TestFreezeNodeBindingsKeepsLoopAndUnresolved(t *testing.T) {
	out, err := FreezeNodeBindings([]byte(freezeDoc), &core.RenderContext{Content: stubPropResolver{}})
	if err != nil {
		t.Fatalf("固化失败: %v", err)
	}
	page, err := ParsePage(out)
	if err != nil {
		t.Fatal(err)
	}
	loop := page.Root[1]
	if len(loop.Bindings) != 0 || len(loop.Children) != 1 {
		t.Fatalf("集合循环节点应原样保留，实际 bindings=%v children=%d", loop.Bindings, len(loop.Children))
	}
	if got := loop.Children[0].Bindings["text"].Field; got != "item.name" {
		t.Fatalf("循环体内的绑定应保留，实际 %q", got)
	}
	if got := page.Root[2].Bindings["text"].Field; got != "item.missing" {
		t.Fatalf("解析不出值的绑定应保留，实际 %q", got)
	}
}
