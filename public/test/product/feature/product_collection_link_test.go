package feature

import (
	"context"
	"strings"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	projectdto "go_wp/internal/module/project/dto"
	core "go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// collectionLinkDoc 用 collectionLoop 绑 content:product，子节点的绑定沿用实体前缀
// （product.name / product.url：循环内 ItemScope 按 source 推导的 Prefix 落到当前项），
// 同一张卡片既能放进循环，也能在详情页当静态绑定用。
const collectionLinkDoc = `{
  "settings": {"layout": {"mode": "full"}},
  "root": [
    {"id": "title", "type": "core.heading", "props": {"text": "当前商品", "tag": "h1"},
     "bindings": {"text": {"field": "product.name"}}},
    {"id": "loop", "type": "core.collectionLoop", "props": {"source": "content:product", "limit": 5},
     "children": [
       {"id": "link", "type": "core.button", "props": {"text": "查看", "action": "internal", "value": "/"},
        "bindings": {"text": {"field": "product.name"}, "value": {"field": "product.url"}}}
     ]}
  ]
}`

// createCollectionProduct 建一条已发布的商品：中文 slug 的商品没有可用的 SKU 代码段，
// 必须显式给 SKU（buildContainerSKU 只在 slug 能转成 ASCII 段时自动生成）。
func createCollectionProduct(t *testing.T, f *detailFixture, name, slug, sku string, price float64) string {
	t.Helper()
	ctx := context.Background()
	payload, err := json.Marshal(map[string]string{"html": "<p>" + name + "段落</p>"})
	if err != nil {
		t.Fatalf("商品描述编码失败：%v", err)
	}
	res, err := f.products.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: name, Slug: slug, SKUCode: sku,
		Subtitle:     name + "卖点",
		Description:  payload,
		Images:       []string{"/storage/" + sku + "-1.jpg"},
		DefaultImage: "/storage/" + sku + "-cover.jpg",
		DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("创建商品 %s 失败：%v", name, err)
	}
	published := productenums.StatusPublished
	if _, err := f.products.Update(ctx, &productdto.UpdateReq{ID: res.ID, Status: &published}); err != nil {
		t.Fatalf("发布商品 %s 失败：%v", name, err)
	}
	return res.ID
}

func clipHTML(s string) string {
	if len(s) <= 1200 {
		return s
	}
	return s[:1200] + "..."
}

// 集合项跳转必须用发布路径：PublishedEntityPaths 命中就用详情实例的真实 URL，
// 工程 URL 规则（这里 /p/{slug}）决定未发布时的回退形状，中文 slug 也要给可点的链接。
func TestCollectionLoopProductLinksFollowPublishedPaths(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if _, err := f.projects.Update(ctx, &projectdto.UpdateReq{
		ID: f.projectID, Name: "集合链接工程",
		Settings: json.RawMessage(`{"urlPatterns":{"product":"/p/{slug}"}}`),
	}); err != nil {
		t.Fatalf("设置商品 URL 规则失败：%v", err)
	}
	first := createCollectionProduct(t, f, "集合甲", "中文商品", "COLL-A", 10)
	second := createCollectionProduct(t, f, "集合乙", "second-item", "COLL-B", 30)
	f.publish(t, first, "/p/中文商品")
	f.publish(t, second, "/p/second-item")
	hidden := createCollectionProduct(t, f, "未投放丙", "hidden-item", "COLL-C", 40)
	f.publish(t, hidden, "/p/hidden-item")
	targets := presentationservice.NewPublishTargetService(f.db)
	for _, id := range []string{first, second} {
		if _, err := targets.SetTarget(ctx, f.projectID, f.siteID, "product", id, true, nil); err != nil {
			t.Fatalf("启用站点投放失败：%v", err)
		}
	}

	tpl, err := f.templates.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: f.projectID, EntityType: "product", TemplateRole: "detail",
		Name: "集合链接模板", DraftDocument: json.RawMessage(collectionLinkDoc),
	})
	if err != nil {
		t.Fatalf("创建集合模板失败：%v", err)
	}
	if _, err := f.templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: tpl.ID}); err != nil {
		t.Fatalf("启用集合模板失败：%v", err)
	}
	inst, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: first, URLPath: "/p/中文商品",
	})
	if err != nil {
		t.Fatalf("按新模板发布商品详情失败：%v", err)
	}
	if _, err := f.pres.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: f.projectID, TemplateID: tpl.ID,
	}); err != nil {
		t.Fatalf("按集合模板重新发布失败：%v", err)
	}

	// 工程预览仍能取到三件商品，本站的正式产物只允许出现已投放的两件。
	items, ierr := f.products.ResolveCollection(core.WithBuildProjectID(ctx, f.projectID), "content:product", nil)
	if ierr != nil || len(items) != 3 {
		t.Fatalf("工程集合应返回 3 条已发布商品：items=%d err=%v", len(items), ierr)
	}

	html := activeHTML(t, "/p/中文商品")
	for _, want := range []string{
		`href="/p/中文商品"`,
		`href="/p/second-item"`,
		"集合甲",
		"集合乙",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("集合循环产物缺 %q：%s", want, clipHTML(html))
		}
	}
	if strings.Contains(html, "未投放丙") || strings.Contains(html, "/p/hidden-item") {
		t.Fatalf("产物包含未投放的商品：%s", clipHTML(html))
	}
	if strings.Contains(html, "/products/second-item") {
		t.Fatalf("不得回退到默认 /products/ 模式（工程已配 /p/{slug}）：%s", clipHTML(html))
	}
}
