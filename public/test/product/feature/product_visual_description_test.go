package feature

import (
	"context"
	"errors"
	"strings"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	blockservice "go_wp/internal/module/block/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestProductVisualDescription(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := core.WithBuildProjectID(context.Background(), f.projectID)
	projects := projectservice.NewService(f.db)
	blocks := blockservice.NewService(f.db, projects, nil)
	links := productservice.ProductLinkDeps{Blocks: blocks}
	f.svc.Link(links)
	price := 12.0
	const original = "<p>测试商品原文</p>"
	const forged = `{"html":"篡改","visualBlockId":"eeeeeeee-aaaa-aaaa-aaaa-aaaaaaaaaaaa","mode":"visual"}`
	if _, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "非法商品", Description: json.RawMessage(forged), DefaultPrice: &price}); err == nil {
		t.Fatal("创建时允许伪造画布")
	}
	p, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "水壶", Slug: "bottle", Description: json.RawMessage(`{"html":"<p>测试商品原文</p>","source":"manual"}`), DefaultPrice: &price})
	if err != nil {
		t.Fatal(err)
	}
	req := &productdto.DescriptionModeReq{ProjectID: f.projectID, ID: p.ID}
	get := func() *productdto.ProductResp {
		t.Helper()
		product, err := f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
		if err != nil {
			t.Fatal(err)
		}
		return product
	}
	resolve := func(field string) string {
		t.Helper()
		resolver, err := f.svc.ResolverFor(ctx, "product", p.ID)
		if err != nil {
			t.Fatal(err)
		}
		value, err := resolver.ResolveString("product." + field)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	count := func() int {
		t.Helper()
		rows, err := blocks.List(ctx, &blockcontract.ListReq{ProjectID: f.projectID})
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	initial := count()
	other, err := projects.Create(ctx, &projectdto.CreateReq{Name: "另一个工程"})
	if err != nil {
		t.Fatal(err)
	}
	cross := &productdto.DescriptionModeReq{ProjectID: other.ID, ID: p.ID}
	if _, err := f.svc.OpenVisualDescription(ctx, cross, "tester"); err == nil {
		t.Fatal("允许跨工程创建画布")
	}
	audit := f.changes
	injected := errors.New("审计失败")
	f.rewireProductChanges(t, &failingChangesPort{err: injected})
	f.svc.Link(links)
	if _, err := f.svc.OpenVisualDescription(ctx, req, "tester"); !errors.Is(err, injected) {
		t.Fatalf("未触发审计失败 %v", err)
	}
	if count() != initial || get().DescriptionBlockID != "" {
		t.Fatal("审计失败留下了孤立区块或商品关联")
	}
	f.rewireProductChanges(t, audit)
	f.svc.Link(links)
	type opened struct {
		id  string
		err error
	}
	results := make(chan opened, 2)
	for range 2 {
		go func() {
			out, err := f.svc.OpenVisualDescription(ctx, req, "tester")
			var id string
			if out != nil {
				id = out.BlockID
			}
			results <- opened{id, err}
		}()
	}
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.id == "" || a.id != b.id || count() != initial+1 {
		t.Fatalf("并发打开没有复用一个区块 %+v %+v", a, b)
	}
	if got := resolve("descriptionBlockId"); got != a.id || resolve("description") != original || resolve("extraBlockId") != "" {
		t.Fatalf("描述字段错误 %q", got)
	}
	block, err := blocks.Detail(ctx, &blockcontract.DetailReq{ProjectID: f.projectID, ID: a.id})
	if err != nil || !strings.Contains(string(block.Document), "测试商品原文") {
		t.Fatalf("没有转换原文 %v", err)
	}
	if _, err = f.svc.Update(ctx, &productdto.UpdateReq{ProjectID: f.projectID, ID: p.ID, Description: json.RawMessage(forged)}); err == nil {
		t.Fatal("普通更新允许篡改画布")
	}
	if _, err = f.svc.Update(ctx, &productdto.UpdateReq{ProjectID: f.projectID, ID: p.ID, Description: json.RawMessage(`{"html":"<p>新原文</p>"}`)}); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.DescriptionBlockID != a.id || got.DescriptionMode != "visual" || !strings.Contains(string(got.Description), "manual") {
		t.Fatalf("更新丢失画布或扩展字段 %s", got.Description)
	}
	if err = f.svc.RestoreRichDescription(ctx, cross, "tester"); err == nil {
		t.Fatal("允许跨工程切回富文本")
	}
	if err = f.svc.RestoreRichDescription(ctx, req, "tester"); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.DescriptionBlockID != a.id || got.DescriptionMode != "rich" || resolve("descriptionBlockId") != "" || resolve("description") != "<p>新原文</p>" {
		t.Fatalf("切回富文本丢失内容 %s", got.Description)
	}
	blocks.Link(blockservice.BlockLinkDeps{ReferenceUsageChecker: f.svc.ListBlockSourceRefs})
	var used *blockcontract.BlockInUseError
	if err := blocks.Delete(ctx, &blockcontract.DeleteReq{ID: a.id}); !errors.As(err, &used) || len(used.Usages) != 1 || used.Usages[0].Kind != blockcontract.UsageKindProductDescription || used.Usages[0].EntityID != p.ID {
		t.Fatalf("切回后未保护保留区块 %v", err)
	}
	reopened, err := f.svc.OpenVisualDescription(ctx, req, "tester")
	if err != nil || reopened.BlockID != a.id || count() != initial+1 {
		t.Fatalf("重开没有复用原画布 %v %v", reopened, err)
	}
	blank, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "空描述", Slug: "blank", DefaultPrice: &price})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := f.svc.OpenVisualDescription(ctx, &productdto.DescriptionModeReq{ProjectID: f.projectID, ID: blank.ID}, "tester")
	if err != nil || empty.BlockID == "" || empty.BlockID == a.id {
		t.Fatalf("空描述未创建独立画布 %v %v", empty, err)
	}
	saved, err := f.svc.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: blank.ID})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(saved.Description, &fields); err != nil || string(fields["html"]) != `""` {
		t.Fatalf("未保留空富文本 %s %v", saved.Description, err)
	}
}
