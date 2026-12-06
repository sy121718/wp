package feature

import (
	"strings"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
)

// TestProductPromoteToTemplateRoundTrip 断言「独立文档 → 另存为云模板 → 其它实体套用」的闭环：
// 固化后的文本随模板沉底，新实体套用该模板时呈现的是沉淀时的真实内容，而不是它自己的字段。
func TestProductPromoteToTemplateRoundTrip(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	sourceID := f.createProduct(t, "沉淀商品", "/promote-src", "沉淀描述", 120, 150)
	inst := f.publish(t, sourceID, "/promote-src")

	doc := documentWithMarker(t, f, inst.ID, f.projectID, "PROMOTE-MARK")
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
	if _, frozen := frozenHeadingText(got.Document, "沉淀商品"); !frozen {
		t.Fatalf("独立文档应已固化真实标题：%s", string(got.Document))
	}

	// 另存为云模板：编辑器入口提交的就是这份独立文档。
	tpl, err := f.templates.Create(ctxBG(), &contenttemplatedto.CreateReq{
		ProjectID: f.projectID, EntityType: "product", TemplateRole: "detail",
		Name: "沉淀云模板", DraftDocument: got.Document,
	})
	if err != nil {
		t.Fatalf("另存为云模板失败: %v", err)
	}
	if _, err := f.templates.Activate(ctxBG(), &contenttemplatedto.ActivateReq{ID: tpl.ID}); err != nil {
		t.Fatalf("启用沉淀模板失败: %v", err)
	}

	targetID := f.createProduct(t, "套用商品", "/promote-dst", "套用描述", 300, 360)
	f.publishWithTemplate(t, targetID, "/promote-dst", tpl.ID)
	html := activeHTML(t, "/promote-dst")
	if !strings.Contains(html, "沉淀商品") {
		t.Fatalf("套用沉淀模板的页面应呈现沉淀时的真实标题，实际：%s", html)
	}
	if !strings.Contains(html, "PROMOTE-MARK") {
		t.Fatalf("沉淀模板应保留独立文档里的自定义节点，实际：%s", html)
	}
	// 页面外壳的 <title> 仍取实体事实；正文里集合循环子树按设计保留绑定，
	// 因此这里只断言沉淀时的固化文本进入产物（上一段的 frozenHeadingText 已验绑定被剥离）。
}
