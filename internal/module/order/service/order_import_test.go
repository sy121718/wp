package orderservice

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/facing"
)

type stubOrderImportProduct struct {
	snaps map[string]*productcontract.VariantSnapshot
}

func (p *stubOrderImportProduct) VariantSnapshots(_ context.Context, variantIDs []string, _ string) ([]*productcontract.VariantSnapshot, error) {
	out := make([]*productcontract.VariantSnapshot, 0, len(variantIDs))
	for _, id := range variantIDs {
		if sn := p.snaps[id]; sn != nil {
			out = append(out, sn)
		}
	}
	return out, nil
}

func (p *stubOrderImportProduct) VariantSKUCodes(_ context.Context, _ string, variantIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(variantIDs))
	for _, id := range variantIDs {
		if sn := p.snaps[id]; sn != nil {
			out[id] = sn.SKU
		}
	}
	return out, nil
}

func (p *stubOrderImportProduct) CheckoutSnapshotsTx(_ context.Context, _ *gorm.DB, _ string, ids []string) (map[string]*productcontract.VariantSnapshot, error) {
	out := make(map[string]*productcontract.VariantSnapshot, len(ids))
	for _, id := range ids {
		if sn := p.snaps[id]; sn != nil {
			out[id] = sn
		}
	}
	return out, nil
}

func buildTestXLSX(t *testing.T, sheets map[string][][]any, order []string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	for i, name := range order {
		if i == 0 {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				t.Fatal(err)
			}
		} else {
			if _, err := f.NewSheet(name); err != nil {
				t.Fatal(err)
			}
		}
		for rIdx, row := range sheets[name] {
			for cIdx, val := range row {
				cell, err := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
				if err != nil {
					t.Fatal(err)
				}
				if err := f.SetCellValue(name, cell, val); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOrderImportMultiSheetAndCSVParse(t *testing.T) {
	svc := &Service{}
	variants := []orderdto.OrderImportVariantOption{
		{VariantID: "v-1", SKU: "SKU-DEMO-001", ProductName: "示例经典T恤", VariantLabel: "红色 / L", PriceCents: 3500},
		{VariantID: "v-2", SKU: "SKU-DEMO-002", ProductName: "示例棒球帽", VariantLabel: "黑色 / 均码", PriceCents: 1800},
		{VariantID: "v-3", SKU: "SKU-BAG-01", ProductName: "示例帆布包", VariantLabel: "米白色", PriceCents: 4900},
	}

	t.Run("下载模板可完整自解析多工作表", func(t *testing.T) {
		raw, err := OrderImportTemplateXLSX()
		if err != nil {
			t.Fatalf("生成模板失败: %v", err)
		}
		preview, err := svc.PreviewOrderImport(context.Background(), "p-1", orderdto.OrderImportModeDropship, "order-import-template.xlsx", raw, variants)
		if err != nil {
			t.Fatalf("解析模板失败: %v", err)
		}
		if preview.TotalOrders != 2 || preview.TotalItems != 3 {
			t.Fatalf("订单/明细数不对: orders=%d items=%d", preview.TotalOrders, preview.TotalItems)
		}
		if preview.OrderMode != orderdto.OrderImportModeDropship {
			t.Fatalf("模式 = %q", preview.OrderMode)
		}
		o1 := preview.Orders[0]
		if o1.SheetName != "订单1" || o1.CustomerName != "张三" || o1.CustomerEmail != "buyer1@example.com" || o1.ShipCountry != "US" || o1.ShipCity != "Los Angeles" {
			t.Fatalf("工作表 1 收件人解析不完整: %+v", o1)
		}
		if o1.Items[0].MatchStatus != orderdto.OrderImportMatchExact || o1.Items[0].UnitPriceCents != 2990 || o1.Items[0].PriceSource != "sheet" {
			t.Fatalf("第 1 行应精确匹配且采用表格单价 2990: %+v", o1.Items[0])
		}
		if o1.Items[1].MatchedVariantID != "v-3" || o1.Items[1].UnitPriceCents != 4900 || o1.Items[1].PriceSource != "variant" {
			t.Fatalf("第 2 行空单价应回退匹配变体原价 4900: %+v", o1.Items[1])
		}
	})

	t.Run("多工作表跳过说明页与汇总行并支持内联冒号键值", func(t *testing.T) {
		raw := buildTestXLSX(t, map[string][][]any{
			"填表说明": {{"这里写说明"}, {"不要解析"}},
			"代发单A": {
				{"收件人：王五", "电话：13700137000"},
				{"国家", "US", "地址", "789 Oak Rd"},
				{"SKU", "商品名称", "规格", "数量", "单价"},
				{"sku-demo-001", "示例经典T恤", "红色 / L", 3, "¥28.50"},
				{"合计", "", "", 3, "85.50"},
			},
		}, []string{"填表说明", "代发单A"})

		preview, err := svc.PreviewOrderImport(context.Background(), "p-1", orderdto.OrderImportModeSelf, "multi.xlsx", raw, variants)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if preview.TotalOrders != 1 || preview.TotalItems != 1 {
			t.Fatalf("应仅解析 1 单 1 行（跳过说明页与合计行）: %+v", preview)
		}
		ord := preview.Orders[0]
		if ord.CustomerName != "王五" || ord.CustomerPhone != "13700137000" || ord.NeedsContact {
			t.Fatalf("内联冒号收件人解析失败: %+v", ord)
		}
		if ord.Items[0].Quantity != 3 || ord.Items[0].UnitPriceCents != 2850 {
			t.Fatalf("数量或单价解析失败: %+v", ord.Items[0])
		}
	})

	t.Run("CSV 扁平多单按收件人分组并支持空行继承", func(t *testing.T) {
		csvData := "\ufeff收件人,邮箱,电话,国家,地址,SKU,商品名,规格,数量,单价\n" +
			"Alice,alice@example.com,13800001111,US,100 First St,SKU-DEMO-001,示例经典T恤,红色 / L,1,25.00\n" +
			",,,,,SKU-DEMO-002,示例棒球帽,黑色 / 均码,2,\n" +
			"Bob,bob@example.com,13900002222,CA,200 Second Ave,SKU-BAG-01,示例帆布包,米白色,1,45.00\n"
		preview, err := svc.PreviewOrderImport(context.Background(), "p-1", orderdto.OrderImportModeSelf, "orders.csv", []byte(csvData), variants)
		if err != nil {
			t.Fatalf("解析 CSV 失败: %v", err)
		}
		if preview.TotalOrders != 2 || preview.TotalItems != 3 {
			t.Fatalf("CSV 分组错误: orders=%d items=%d", preview.TotalOrders, preview.TotalItems)
		}
		if len(preview.Orders[0].Items) != 2 || len(preview.Orders[1].Items) != 1 {
			t.Fatalf("CSV 明细归属错误: o0=%d o1=%d", len(preview.Orders[0].Items), len(preview.Orders[1].Items))
		}
	})

	t.Run("非法格式与超过 10MB 被拒绝", func(t *testing.T) {
		if _, err := svc.PreviewOrderImport(context.Background(), "p-1", "self", "bad.txt", []byte("abc"), variants); facing.KeyOf(err) != errOrdImpType {
			t.Fatalf("不支持后缀应返回 %s，实际 %v", errOrdImpType, err)
		}
		big := bytes.Repeat([]byte("a"), MaxOrderImportFileBytes+1)
		if _, err := svc.PreviewOrderImport(context.Background(), "p-1", "self", "big.csv", big, variants); facing.KeyOf(err) != errOrdImpSize {
			t.Fatalf("超 10MB 应返回 %s，实际 %v", errOrdImpSize, err)
		}
	})

	t.Run("未接媒体库或无效附件 ID 被拒绝", func(t *testing.T) {
		if _, err := svc.PreviewOrderImportAttachment(context.Background(), "p-1", "self", 0, variants); facing.KeyOf(err) != errOrdImpFile {
			t.Fatalf("无效附件 ID 应返回 %s，实际 %v", errOrdImpFile, err)
		}
		if _, err := svc.PreviewOrderImportAttachment(context.Background(), "p-1", "self", 9, variants); facing.KeyOf(err) != errOrdImpFile {
			t.Fatalf("未注入媒体库时应返回 %s，实际 %v", errOrdImpFile, err)
		}
	})
}

func TestOrderImportVariantMatchingTiers(t *testing.T) {
	variants := []orderdto.OrderImportVariantOption{
		{VariantID: "v-exact", SKU: "TEE-RED-L", ProductName: "重磅纯棉圆领T恤", VariantLabel: "酒红色 / L码", PriceCents: 9900, PriceText: "99.00"},
		{VariantID: "v-fuzzy-a", SKU: "HOODIE-BLK-M", ProductName: "美式复古连帽卫衣", VariantLabel: "炭黑色 / M", PriceCents: 19900, PriceText: "199.00"},
		{VariantID: "v-fuzzy-b", SKU: "HOODIE-WHT-M", ProductName: "美式复古连帽卫衣", VariantLabel: "米白色 / M", PriceCents: 19900, PriceText: "199.00"},
		{VariantID: "v-tie-1", SKU: "MUG-A", ProductName: "陶瓷马克杯", VariantLabel: "标准款A", PriceCents: 3900, PriceText: "39.00"},
		{VariantID: "v-tie-2", SKU: "MUG-B", ProductName: "陶瓷马克杯", VariantLabel: "标准款B", PriceCents: 3900, PriceText: "39.00"},
	}

	t.Run("精确 SKU 100% 自动采用", func(t *testing.T) {
		res := matchOrderImportVariant("  tee-red-l ", "随便写", "随便写", variants)
		if res.status != orderdto.OrderImportMatchExact || res.confidence != 100 || res.variantID != "v-exact" {
			t.Fatalf("精确 SKU 匹配异常: %+v", res)
		}
	})

	t.Run("商品名+规格相似度 >=80% 且唯一最高分自动采用", func(t *testing.T) {
		res := matchOrderImportVariant("", "美式复古连帽卫衣", "炭黑色 M", variants)
		if res.status != orderdto.OrderImportMatchFuzzy || res.confidence < 80 || res.variantID != "v-fuzzy-a" {
			t.Fatalf("唯一高分模糊匹配应自动采用 v-fuzzy-a: %+v", res)
		}
	})

	t.Run("同分 >=80% 标为待人工确认并输出候选", func(t *testing.T) {
		res := matchOrderImportVariant("", "陶瓷马克杯", "标准款", variants)
		if res.status != orderdto.OrderImportMatchManual || res.reason != "tied" || res.variantID != "" {
			t.Fatalf("同分候选不应自动选中: %+v", res)
		}
		if len(res.candidates) < 2 || res.candidates[0].Score != res.candidates[1].Score {
			t.Fatalf("应输出同分候选列表: %+v", res.candidates)
		}
	})

	t.Run("低分 <80% 标为待人工确认", func(t *testing.T) {
		res := matchOrderImportVariant("NO-SUCH-SKU", "真皮手提公文包", "棕色", variants)
		if res.status != orderdto.OrderImportMatchManual || res.variantID != "" || res.confidence >= 80 {
			t.Fatalf("低分应标为人工确认: %+v", res)
		}
	})
}

func TestOrderImportCommitPriceOverrideAndBatchRollback(t *testing.T) {
	snaps := map[string]*productcontract.VariantSnapshot{
		"v-1": {
			VariantID: "v-1", ProductID: "prod-1", ProjectID: "p-1",
			ProductName: "经典T恤", VariantLabel: "红 / L", SKU: "TEE-RED-L",
			Price: 5000, Enabled: true,
		},
		"v-2": {
			VariantID: "v-2", ProductID: "prod-2", ProjectID: "p-1",
			ProductName: "帆布包", VariantLabel: "米白", SKU: "BAG-WHT",
			Price: 3000, Enabled: true,
		},
	}
	svc := &Service{product: &stubOrderImportProduct{snaps: snaps}}

	t.Run("单价覆盖、空单价回退原价、模式标注与无邮箱手机号客户归一", func(t *testing.T) {
		req := &orderdto.OrderImportCommitReq{
			ProjectID: "p-1",
			OrderMode: orderdto.OrderImportModeDropship,
			CreateBy:  7,
			Orders: []orderdto.OrderImportCommitOrder{
				{
					SheetName:     "代发单1",
					CustomerName:  "张三",
					CustomerEmail: "zhang@example.com",
					CustomerPhone: "13800138000",
					ShipCountry:   "us",
					ShipCity:      "LA",
					ShipAddress:   "123 Main St",
					ShippingFee:   "5.50",
					Remark:        "不要放发票",
					Items: []orderdto.OrderImportCommitItem{
						{VariantID: "v-1", Quantity: 2, UnitPrice: "42.25"}, // 覆盖原价 50.00 -> 42.25 * 2 = 8450
						{VariantID: "v-2", Quantity: 1, UnitPrice: ""},      // 留空取原价 3000
					},
				},
				{
					SheetName:     "代发单2",
					CustomerName:  "李四",
					CustomerEmail: "",
					CustomerPhone: "+86 139-0013-9000",
					Items: []orderdto.OrderImportCommitItem{
						{VariantID: "v-2", Quantity: 3, UnitPrice: "¥20.00"}, // 6000
					},
				},
			},
		}

		var persisted []*ordermodel.OrderEntity
		var persistedItems [][]*ordermodel.OrderItemEntity
		runner := func(_ context.Context, _ string, prepared []*preparedImportOrder) ([]*usercontract.GuestAccountMail, error) {
			for i, p := range prepared {
				p.draft.head.ID = uint64(100 + i)
				persisted = append(persisted, p.draft.head)
				persistedItems = append(persistedItems, p.draft.items)
			}
			return nil, nil
		}

		resp, err := svc.commitOrderImportWithRunner(context.Background(), req, runner)
		if err != nil {
			t.Fatalf("整批提交失败: %v", err)
		}
		if !resp.Committed || resp.CreatedCount != 2 || len(resp.CreatedOrders) != 2 {
			t.Fatalf("回执异常: %+v", resp)
		}
		// 订单 1: 小计 8450 + 3000 = 11450，运费 550，合计 12000。
		if persisted[0].Subtotal != 11450 || persisted[0].ShippingTotal != 550 || persisted[0].Total != 12000 {
			t.Fatalf("订单 1 金额计算错误: subtotal=%d ship=%d total=%d", persisted[0].Subtotal, persisted[0].ShippingTotal, persisted[0].Total)
		}
		if persistedItems[0][0].UnitPrice != 4225 || persistedItems[0][1].UnitPrice != 3000 {
			t.Fatalf("订单 1 行单价覆写/兜底错误: %d / %d", persistedItems[0][0].UnitPrice, persistedItems[0][1].UnitPrice)
		}
		if !strings.Contains(persisted[0].AdminNote, orderImportAdminNoteDrop) || persisted[0].CreatedVia != ordermodel.CreatedViaAdmin {
			t.Fatalf("订单类型标注或来源错误: note=%q via=%q", persisted[0].AdminNote, persisted[0].CreatedVia)
		}
		// 订单 2: 无邮箱按规范化手机号生成稳定占位邮箱。
		if persisted[1].CustomerEmail != "phone+8613900139000@import.local" || persisted[1].Total != 6000 {
			t.Fatalf("订单 2 手机号客户归一或金额错误: email=%q total=%d", persisted[1].CustomerEmail, persisted[1].Total)
		}
	})

	t.Run("非法单价在进入事务前整批拒绝", func(t *testing.T) {
		called := false
		runner := func(_ context.Context, _ string, _ []*preparedImportOrder) ([]*usercontract.GuestAccountMail, error) {
			called = true
			return nil, nil
		}
		_, err := svc.commitOrderImportWithRunner(context.Background(), &orderdto.OrderImportCommitReq{
			ProjectID: "p-1",
			OrderMode: orderdto.OrderImportModeSelf,
			Orders: []orderdto.OrderImportCommitOrder{{
				CustomerEmail: "a@example.com",
				Items:         []orderdto.OrderImportCommitItem{{VariantID: "v-1", Quantity: 1, UnitPrice: "-5.00"}},
			}},
		}, runner)
		if facing.KeyOf(err) != errOrdImpPrice {
			t.Fatalf("负单价应报 %s，实际 %v", errOrdImpPrice, err)
		}
		if called {
			t.Fatal("前置校验失败不应进入事务")
		}
	})

	t.Run("整批提交第 2 单失败时全事务回滚不留半成品", func(t *testing.T) {
		var committedOrders []*ordermodel.OrderEntity
		stockErr := orderenums.Err(orderenums.ErrStockInsufficient)
		runner := func(_ context.Context, _ string, prepared []*preparedImportOrder) ([]*usercontract.GuestAccountMail, error) {
			// 模拟单事务：暂存已写入记录，第 2 单触发库存不足时回滚全部暂存。
			txBuf := make([]*ordermodel.OrderEntity, 0, len(prepared))
			for i, p := range prepared {
				if i == 1 {
					txBuf = nil // rollback
					return nil, stockErr
				}
				p.draft.head.ID = uint64(200 + i)
				txBuf = append(txBuf, p.draft.head)
			}
			committedOrders = append(committedOrders, txBuf...)
			return nil, nil
		}

		resp, err := svc.commitOrderImportWithRunner(context.Background(), &orderdto.OrderImportCommitReq{
			ProjectID: "p-1",
			OrderMode: orderdto.OrderImportModeSelf,
			Orders: []orderdto.OrderImportCommitOrder{
				{CustomerEmail: "a@example.com", Items: []orderdto.OrderImportCommitItem{{VariantID: "v-1", Quantity: 1}}},
				{CustomerEmail: "b@example.com", Items: []orderdto.OrderImportCommitItem{{VariantID: "v-2", Quantity: 2}}},
			},
		}, runner)
		if !errors.Is(err, stockErr) {
			t.Fatalf("应透传库存不足错误，实际 %v", err)
		}
		if resp != nil {
			t.Fatalf("失败时不应返回成功回执: %+v", resp)
		}
		if len(committedOrders) != 0 {
			t.Fatalf("事务回滚后不应保留任何订单，实际 %d", len(committedOrders))
		}
	})
}

func TestMergeTrackingNosAndDefaultDateWindow(t *testing.T) {
	t.Run("多包裹运单号去重保序组装", func(t *testing.T) {
		pkgTracks := []string{"  SF1001 ", "SF1002", "", "SF1001"}
		shipTracks := []string{"SF1002", "UPS9988"}
		headTrack := []string{"SF1001", "DHL777"}
		got := MergeTrackingNos(pkgTracks, shipTracks, headTrack)
		want := []string{"SF1001", "SF1002", "UPS9988", "DHL777"}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("index %d: got %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("默认近 30 天（UTC）窗口与 allDates/preset/显式日期规则", func(t *testing.T) {
		now := time.Date(2026, 12, 26, 15, 30, 0, 0, time.UTC)
		f, defWin, allDates := ResolveOrderListFilter(&orderdto.OrderListPageQuery{}, now)
		if !defWin || allDates || f.From != "2026-11-27" || f.To != "2026-12-26" {
			t.Fatalf("默认 30 天窗口不对: f=%+v def=%v all=%v", f, defWin, allDates)
		}
		if HasUserOrderFilter(f, defWin, allDates) {
			t.Fatal("仅默认 30 天窗口不应标记 HasFilter=true")
		}

		fAll, defWin, allDates := ResolveOrderListFilter(&orderdto.OrderListPageQuery{AllDates: "1"}, now)
		if defWin || !allDates || fAll.From != "" || fAll.To != "" {
			t.Fatalf("allDates=1 应查看全部历史: f=%+v def=%v all=%v", fAll, defWin, allDates)
		}
		if !HasUserOrderFilter(fAll, defWin, allDates) {
			t.Fatal("allDates=1 改变了默认范围，应标记 HasFilter=true")
		}

		fPreset, defWin, allDates := ResolveOrderListFilter(&orderdto.OrderListPageQuery{Preset: "custom"}, now)
		if defWin || allDates || fPreset.From != "" || fPreset.To != "" {
			t.Fatalf("preset=custom 且无日期时不应回填近 30 天: f=%+v def=%v all=%v", fPreset, defWin, allDates)
		}

		fExplicit, defWin, allDates := ResolveOrderListFilter(&orderdto.OrderListPageQuery{From: "2026-10-01", To: "2026-10-05", AllDates: "1"}, now)
		if defWin || allDates || fExplicit.From != "2026-10-01" || fExplicit.To != "2026-10-05" {
			t.Fatalf("显式日期应优先于 allDates: f=%+v def=%v all=%v", fExplicit, defWin, allDates)
		}
	})
}

func (p *stubOrderImportProduct) QuotePurchaseLines(ctx context.Context, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	return orderTestPurchaseQuote(ctx, p, scope, lines)
}
func (p *stubOrderImportProduct) QuotePurchaseLinesTx(ctx context.Context, _ *gorm.DB, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	return orderTestPurchaseQuote(ctx, p, scope, lines)
}

func (p *stubLookupProduct) QuotePurchaseLines(ctx context.Context, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	return orderTestPurchaseQuote(ctx, p, scope, lines)
}
func (p *stubLookupProduct) QuotePurchaseLinesTx(ctx context.Context, _ *gorm.DB, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	return orderTestPurchaseQuote(ctx, p, scope, lines)
}

// orderTestPurchaseQuote 仅给旧用例的固定价夹具适配新契约；阶梯与套餐由真实商品服务的独立链路测试覆盖。
func orderTestPurchaseQuote(ctx context.Context, p productcontract.VariantSnapshotPort, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	ids := []string{}
	for _, l := range lines {
		ids = append(ids, l.VariantID)
	}
	snaps, err := p.VariantSnapshots(ctx, ids, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	byID := map[string]*productcontract.VariantSnapshot{}
	for _, sn := range snaps {
		byID[sn.VariantID] = sn
	}
	out := &productcontract.PurchaseQuote{}
	for _, l := range lines {
		sn := byID[l.VariantID]
		if sn == nil {
			return nil, errors.New("variant missing")
		}
		total := sn.Price * int64(l.Quantity)
		out.Subtotal += total
		out.Lines = append(out.Lines, &productcontract.PurchaseLineQuote{LineID: l.LineID, Quantity: l.Quantity, UnitPrice: sn.Price, LineTotal: total, Variant: sn, Snapshot: productcontract.PurchaseSnapshot{Version: 1, BaseUnitPrice: sn.Price, UnitPrice: sn.Price, MinimumQuantity: 1}})
	}
	return out, nil
}
