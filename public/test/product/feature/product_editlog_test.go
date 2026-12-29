package feature

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	blockservice "go_wp/internal/module/block/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/editlog"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/actor"
)

func (f *fixture) productHistory(t *testing.T, ctx context.Context, id string, page int) *editlog.History {
	t.Helper()
	out, err := f.svc.ProductChanges(ctx, &productdto.ProductChangesReq{ProjectID: f.projectID, ID: id, Page: page})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestProductEditHistory(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := actor.WithActor(context.Background(), actor.Actor{ID: 23, Name: "测试编辑"})
	price := 25.5
	p, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "保温杯", Slug: "cup", DefaultPrice: &price,
		Description: json.RawMessage(`{"html":"<p>旧文</p>"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	initial := f.productHistory(t, ctx, p.ID, 1)
	if initial.Total != 0 || len(initial.Rows) != 1 || initial.Rows[0].Kind != "create" {
		t.Fatalf("新建应有独立记录且不计入编辑次数 %+v", initial)
	}
	name, title, next := "旅行保温杯", "随行杯", 28.5
	change := &productdto.UpdateReq{
		ProjectID: f.projectID, ID: p.ID, Name: &name, SEOTitle: &title, DefaultPrice: &next,
		Images:      []string{"/storage/img/a.jpg", "/storage/img/b.jpg"},
		Description: json.RawMessage(`{"html":"<p>仅存正文摘要</p>"}`),
		Metadata:    json.RawMessage(`{"token":"测试密钥","n":9007199254740992}`),
	}
	injected := errors.New("主数据审计失败")
	audit := f.changes
	f.rewireProductChanges(t, &failingChangesPort{err: injected})
	if _, err := f.svc.Update(ctx, change); !errors.Is(err, injected) {
		t.Fatalf("未返回审计故障 %v", err)
	}
	f.rewireProductChanges(t, audit)
	rolled := f.productHistory(t, ctx, p.ID, 1)
	if rolled.Total != 0 || len(rolled.Rows) != 1 {
		t.Fatalf("事务回滚后仍留下编辑记录 %+v", rolled)
	}
	got, err := f.svc.Update(ctx, change)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got.Metadata), "测试密钥") || strings.Contains(string(got.Metadata), "edit_count") {
		t.Fatalf("对外 metadata 不应混入私有历史 %s", got.Metadata)
	}
	change.Metadata = json.RawMessage(`{"n":9007199254740992, "token": "测试密钥"}`)
	if _, err := f.svc.Update(ctx, change); err != nil {
		t.Fatal(err)
	}
	history := f.productHistory(t, ctx, p.ID, 1)
	if history.Total != 1 || len(history.Rows) != 2 {
		t.Fatalf("相同内容重复保存不应增加记录 %+v", history)
	}
	entry := history.Rows[0]
	if entry.Kind != "update" || entry.OperatorID != 23 || entry.OperatorEdits != 1 || entry.Source != "admin" || entry.OperatorName != "测试编辑" {
		t.Fatalf("操作人或编辑次数不符 %+v", entry)
	}
	fields := map[string]editlog.Field{}
	for _, field := range entry.Fields {
		fields[field.Field] = field
	}
	if fields["name"].Before != p.Name || fields["name"].After != name || fields["seoTitle"].After != title ||
		fields["defaultPrice"].Before != "25.50" || fields["defaultPrice"].After != "28.50" ||
		fields["description"].Mode != "text" || fields["description"].Before != "2" || fields["description"].After != "6" ||
		fields["images"].Mode != "images" || fields["images"].After != "2" || fields["metadata"].Mode != "hidden" {
		t.Fatalf("保存摘要不完整 %+v", fields)
	}
	raw, err := json.Marshal(history.Rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"旧文", "仅存正文摘要", "测试密钥", "a.jpg"} {
		if strings.Contains(string(raw), value) {
			t.Fatalf("记录泄漏 %q", value)
		}
	}
	change.Metadata = json.RawMessage(`{"n":9007199254740993,"token":"测试密钥"}`)
	if _, err := f.svc.Update(ctx, change); err != nil {
		t.Fatal(err)
	}
	if h := f.productHistory(t, ctx, p.ID, 1); h.Total != 2 || len(h.Rows[0].Fields) != 1 || h.Rows[0].Fields[0].Field != "metadata" {
		t.Fatalf("大整数改动未被准确记录 %+v", h)
	}
	other, err := projectservice.NewService(f.db).Create(ctx, &projectdto.CreateReq{Name: "历史隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	if h, err := f.svc.ProductChanges(ctx, &productdto.ProductChangesReq{ProjectID: other.ID, ID: p.ID}); err == nil || h != nil {
		t.Fatalf("允许跨工程读取历史 %+v %v", h, err)
	}
}

func TestProductEditHistoryBatch(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	input := &productdto.ImportDraftsReq{ProjectID: f.projectID, Rows: []productdto.DraftRowReq{
		{Name: "红杯", SKU: "CUP-R", Slug: "red-cup", Price: "12.50"},
		{Name: "白杯", SKU: "CUP-W", Slug: "white-cup", Price: "10.50"},
	}}
	if _, err := f.svc.ImportDrafts(ctx, input, false); err != nil {
		t.Fatal(err)
	}
	products, err := f.svc.List(ctx, &productdto.ListReq{ProjectID: f.projectID})
	if err != nil || len(products) != 2 {
		t.Fatalf("导入草稿 %v %v", products, err)
	}
	ids := []string{products[0].ID, products[1].ID}
	pricing := &productdto.PricingApplyReq{PricingRuleReq: productdto.PricingRuleReq{ProjectID: f.projectID}, Prices: []productdto.SKUPriceReq{
		{SKU: "CUP-R", Expected: "12.50", Price: "15.99"},
		{SKU: "CUP-W", Expected: "10.50", Price: "10.50"},
	}}
	for _, preview := range []bool{true, false} {
		if _, err := f.svc.PriceBySKU(ctx, pricing, preview); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := f.svc.BulkUpdateStatus(ctx, &productdto.BulkProductStatusReq{ProjectID: f.projectID, IDs: ids, Status: productenums.StatusArchived}); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range products {
		h := f.productHistory(t, ctx, p.ID, 1)
		expected := int64(1)
		if p.SKUCode == "CUP-R" {
			expected++
		}
		if h.Total != expected || int64(len(h.Rows)) != expected+1 || h.Rows[expected].Source != "import" ||
			h.Rows[0].Source != "batch" || h.Rows[0].Fields[0].Field != "status" || h.Rows[0].Fields[0].After != productenums.StatusArchived {
			t.Fatalf("批量记录数量或顺序错误 %s %+v", p.SKUCode, h)
		}
		if p.SKUCode == "CUP-R" && (h.Rows[1].Fields[0].Field != "defaultPrice" || h.Rows[1].Fields[0].After != "15.99") {
			t.Fatalf("调价记录不符 %+v", h.Rows[1])
		}
	}
}

type failedProductCanvasRecorder struct{ err error }

func (r failedProductCanvasRecorder) RecordBlockDocumentTx(context.Context, *gorm.DB, string, string, json.RawMessage, json.RawMessage) error {
	return r.err
}

func TestProductEditHistoryCanvas(t *testing.T) {
	f := newFixture(t)
	if f == nil {
		return
	}
	ctx := core.WithBuildProjectID(context.Background(), f.projectID)
	blocks := blockservice.NewService(f.db, projectservice.NewService(f.db), nil)
	f.svc.Link(productservice.ProductLinkDeps{Blocks: blocks})
	p, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "画布商品", Slug: "visual", Description: json.RawMessage(`{"html":"<p>画布占位内容</p>"}`)})
	if err != nil {
		t.Fatal(err)
	}
	mode, err := f.svc.OpenVisualDescription(ctx, &productdto.DescriptionModeReq{ProjectID: f.projectID, ID: p.ID}, "tester")
	if err != nil {
		t.Fatal(err)
	}
	block, err := blocks.Detail(ctx, &blockcontract.DetailReq{ProjectID: f.projectID, ID: mode.BlockID})
	if err != nil {
		t.Fatal(err)
	}
	update := &blockcontract.UpdateReq{ID: block.ID, Name: block.Name, Document: bytes.ReplaceAll(block.Document, []byte("画布占位内容"), []byte("画布已修改")), ExpectedVersion: uint64(block.Version)}
	injected := errors.New("后续记录失败")
	bind := func(recorders ...blockcontract.DocumentRecorder) {
		blocks.Link(blockservice.BlockLinkDeps{DocumentRecorders: recorders, StalePropagator: func(context.Context, string) error { return nil }})
	}
	bind(f.svc, failedProductCanvasRecorder{injected})
	if _, err := blocks.Update(ctx, update); !errors.Is(err, injected) {
		t.Fatalf("未返回画布后续记录失败 %v", err)
	}
	if h := f.productHistory(t, ctx, p.ID, 1); h.Total != 1 || h.Rows[0].Fields[0].Field != "descriptionMode" {
		t.Fatalf("画布失败后未回滚商品历史 %+v", h)
	}
	bind(f.svc)
	saved, err := blocks.Update(ctx, update)
	if err != nil {
		t.Fatal(err)
	}
	update.ExpectedVersion = uint64(saved.Version)
	if _, err := blocks.Update(ctx, update); err != nil {
		t.Fatal(err)
	}
	h := f.productHistory(t, ctx, p.ID, 1)
	if h.Total != 2 || h.Rows[0].Kind != "visual" || h.Rows[0].Source != "canvas" || len(h.Rows[0].Fields) != 1 ||
		h.Rows[0].Fields[0].Field != "bodyCanvas" || h.Rows[0].Fields[0].Mode != "canvas" || strings.Contains(h.Rows[0].Fields[0].After, "画布已修改") {
		t.Fatalf("画布应只追加一次且不留正文 %+v", h)
	}
}

func TestProductReadsExcludeEditHistory(t *testing.T) {
	f := newBulkFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	project := f.newProject(t, "商品历史投影")
	price := 13.5
	p, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: project, Name: "普通商品", Slug: "projection", DefaultPrice: &price, Metadata: json.RawMessage(`{"color":"green"}`)})
	if err != nil {
		t.Fatal(err)
	}
	forbidden := regexp.MustCompile(`(?i)(?:^|[ ,\.])(?:meta|item|\*)(?:$|[ ,])`)
	check := func(required string) {
		t.Helper()
		found := false
		log := f.counter.dump()
		for _, stmt := range strings.Split(log, "\n") {
			projection, _, ok := strings.Cut(strings.ReplaceAll(strings.TrimSpace(stmt), `"`, ""), " FROM products ")
			if !ok || !strings.HasPrefix(projection, "SELECT ") {
				continue
			}
			if forbidden.MatchString(projection) {
				t.Fatalf("常规查询不应加载私有记录 %s", stmt)
			}
			if strings.Contains(projection, required) {
				found = true
			}
		}
		if !found {
			t.Fatalf("未捕获包含 %s 的商品查询 %s", required, log)
		}
		f.counter.reset()
	}
	f.counter.reset()
	got, err := f.svc.Get(ctx, &productdto.GetReq{ProjectID: project, ID: p.ID})
	if err != nil || !strings.Contains(string(got.Metadata), "green") {
		t.Fatalf("详情未读到业务 metadata %+v %v", got, err)
	}
	check("metadata")
	for _, sort := range []string{"", "priceDesc"} {
		rows, err := f.svc.QueryProducts(ctx, &productdto.ListReq{ProjectID: project, Sort: sort})
		if err != nil || rows.Total != 1 || len(rows.Items) != 1 || rows.Items[0].ID != p.ID {
			t.Fatalf("列表查询异常 %+v %v", rows, err)
		}
		if sort == "" {
			check("default_price")
		} else {
			check("min_price")
		}
	}
}
