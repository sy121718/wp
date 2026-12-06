package feature

import (
	"testing"

	presentationdto "go_wp/internal/module/presentation/dto"
	json "go_wp/pkg/jsonx"
)

// TestProductOverrideFreezesBindings 断言「跟随模板 → 独立文档」的固化：
// 绑定的真实值写进 props，绑定本身被剥离，画布打开即所见即所得。
func TestProductOverrideFreezesBindings(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	productID := f.createProduct(t, "固化商品", "/freeze-bind", "固化描述", 88, 99)
	inst := f.publish(t, productID, "/freeze-bind")

	doc := documentWithMarker(t, f, inst.ID, f.projectID, "FREEZE-MARK")
	if _, err := f.pres.SaveOverrideDocument(ctxBG(), &presentationdto.SaveOverrideReq{
		InstanceID: inst.ID, ProjectID: f.projectID, Document: doc,
		ConfirmDetach: true, FreezeBindings: true,
	}); err != nil {
		t.Fatalf("固化保存失败: %v", err)
	}

	got, err := f.pres.Get(ctxBG(), &presentationdto.GetReq{ID: inst.ID, ProjectID: f.projectID})
	if err != nil || got == nil || len(got.Document) == 0 {
		t.Fatalf("读取独立文档失败: %v", err)
	}
	if got.RenderMode != "document" {
		t.Fatalf("固化后渲染模式应为 document，实际 %s", got.RenderMode)
	}

	title, frozen := frozenHeadingText(got.Document, "固化商品")
	if !frozen {
		t.Fatalf("固化后标题节点应写入真实商品名并剥离绑定：%s", string(got.Document))
	}
	if title != "固化商品" {
		t.Fatalf("固化标题 = %q，期望商品名", title)
	}
}

// frozenHeadingText 找标题等于 want 且已无绑定的 heading 节点。
func frozenHeadingText(doc []byte, want string) (text string, ok bool) {
	var page struct {
		Root []map[string]any `json:"root"`
	}
	if err := json.Unmarshal(doc, &page); err != nil {
		return "", false
	}
	var walk func(nodes []map[string]any) (string, bool)
	walk = func(nodes []map[string]any) (string, bool) {
		for _, node := range nodes {
			if node["type"] == "core.heading" {
				if props, ok := node["props"].(map[string]any); ok {
					if got, _ := props["text"].(string); got == want {
						if _, hasBindings := node["bindings"]; !hasBindings {
							return got, true
						}
					}
				}
			}
			if children, ok := node["children"].([]any); ok {
				kids := make([]map[string]any, 0, len(children))
				for _, child := range children {
					if m, ok := child.(map[string]any); ok {
						kids = append(kids, m)
					}
				}
				if got, found := walk(kids); found {
					return got, true
				}
			}
		}
		return "", false
	}
	return walk(page.Root)
}

// TestProductOverrideReturnsToTemplate 断言「独立文档 → 跟随模板」的回路：
// 固化后按模板重新套用，渲染模式回到 template，独立文档内容被模板文档替换。
func TestProductOverrideReturnsToTemplate(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	productID := f.createProduct(t, "回切商品", "/back-to-template", "回切描述", 66, 77)
	inst := f.publish(t, productID, "/back-to-template")

	doc := documentWithMarker(t, f, inst.ID, f.projectID, "BACK-MARK")
	saved, err := f.pres.SaveOverrideDocument(ctxBG(), &presentationdto.SaveOverrideReq{
		InstanceID: inst.ID, ProjectID: f.projectID, Document: doc,
		ConfirmDetach: true, FreezeBindings: true,
	})
	if err != nil {
		t.Fatalf("固化保存失败: %v", err)
	}
	if saved.RenderMode != "document" {
		t.Fatalf("固化后应为 document，实际 %s", saved.RenderMode)
	}

	back, err := f.pres.ClearOverride(ctxBG(), &presentationdto.ClearOverrideReq{
		InstanceID: inst.ID, ProjectID: f.projectID, TemplateID: inst.TemplateID,
	})
	if err != nil {
		t.Fatalf("切回模板失败: %v", err)
	}
	if back.RenderMode != "template" {
		t.Fatalf("切回后应为 template，实际 %s", back.RenderMode)
	}
	got, err := f.pres.Get(ctxBG(), &presentationdto.GetReq{ID: inst.ID, ProjectID: f.projectID})
	if err != nil || got == nil {
		t.Fatalf("读取实例失败: %v", err)
	}
	if got.RenderMode != "template" {
		t.Fatalf("持久化后渲染模式应为 template，实际 %s", got.RenderMode)
	}
	if _, frozen := frozenHeadingText(got.Document, "回切商品"); frozen {
		t.Fatalf("切回模板后不应残留固化节点：%s", string(got.Document))
	}
}
