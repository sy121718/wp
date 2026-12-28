package feature

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
)

// 阶段 E：订单概览的已结算与预估两组口径绝不相加。
func TestOrderOverviewKeepsSettledAndEstimatedSeparate(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "概览商品", 80, 10)
	// 一单完结（已结算）+ 一单只付款（预估）。
	done, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, done.ID)
	if _, derr := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: f.projectID, OrderID: done.ID,
		Packages: []orderdto.PackagePlanReq{{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: f.orderItemIDs(t, done.ID)[0], Quantity: 1}}}},
	}); derr != nil {
		t.Fatalf("分包失败: %v", derr)
	}
	shipPackage(t, f, done)
	_ = f.orders.SyncFulfillment(ctx, f.projectID, done.ID)
	if ferr := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: done.ID}); ferr != nil {
		t.Fatalf("完结失败: %v", ferr)
	}
	open, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, open.ID)

	view, verr := f.orders.OrderOverview(ctx, f.projectID, "", "", "day", "", "")
	if verr != nil {
		t.Fatalf("读订单概览失败: %v", verr)
	}
	if view.SettledOrderCount != 1 || view.EstimatedOrderCount != 1 {
		t.Fatalf("两组口径各 1 单，实际 已结算=%d 预估=%d", view.SettledOrderCount, view.EstimatedOrderCount)
	}
	if view.SettledRevenue <= 0 {
		t.Fatalf("已结算收入应为正，实际 %d", view.SettledRevenue)
	}
	// 利润瀑布最后一行等于已结算利润（按需懒加载 waterfall Tab）。
	wfView, werr := f.orders.OrderOverviewTab(ctx, "waterfall", f.projectID, "", "", "day", "", "")
	if werr != nil {
		t.Fatalf("读订单概览瀑布 Tab 失败: %v", werr)
	}
	if len(wfView.ProfitWaterfall) == 0 || wfView.ProfitWaterfall[len(wfView.ProfitWaterfall)-1].Value != view.SettledProfit {
		t.Fatalf("利润瀑布终点应等于已结算利润: %+v vs %d", wfView.ProfitWaterfall, view.SettledProfit)
	}
	riskView, rerr := f.orders.OrderOverviewTab(ctx, "risk", f.projectID, "", "", "day", "", "")
	if rerr != nil {
		t.Fatalf("读订单概览风险 Tab 失败: %v", rerr)
	}
	for _, row := range riskView.EstimatedOrders {
		if row.OrderID != open.ID {
			t.Fatalf("预估清单只应含未完结订单，出现 %d", row.OrderID)
		}
	}
}

func TestOrderOverviewAppliesFiltersAcrossPeriods(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()
	_, vid := f.addProduct(t, "概览筛选", 80, 10)
	// 历史订单跨月完结，结算按完结时间，趋势按下单时间。
	for _, row := range []struct {
		pay, attribution, created string
		settled                   bool
	}{
		{"card", `{"utm":{"source":"ad"}}`, "2023-01-31T01:00:00Z", true},
		{"cash", `{"utm":{"source":"store"}}`, "2023-02-01T01:00:00Z", false},
	} {
		order, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
		if err != nil {
			t.Fatal(err)
		}
		updates := map[string]any{"payment_method": row.pay, "attribution": row.attribution, "create_time": row.created, "status": "paid"}
		if row.settled {
			updates["status"] = "completed"
			updates["completed_at"] = "2023-02-01T03:00:00Z"
			updates["frozen_at"] = "2023-02-01T03:00:00Z"
		}
		if err := f.db.Table("orders").Where("id = ?", order.ID).Updates(updates).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		pay, source         string
		settled, open, prev int64
	}{
		{"card", "", 1, 0, 0}, {"", "ad", 1, 0, 0}, {"cash", "store", 0, 1, 0}, {"cash", "ad", 0, 0, 0}, {"", "", 1, 1, 1},
	} {
		got, err := f.orders.OrderOverview(ctx, f.projectID, "", "2023-02-01", "day", c.pay, c.source)
		if err != nil {
			t.Fatal(err)
		}
		var trend, prev int64
		for _, pt := range got.TrendPoints {
			trend += pt.Units
			prev += pt.PrevUnits
		}
		if got.From != "2023-02-01" || got.SettledUnits != c.settled || got.SettledOrderCount != c.settled || got.EstimatedUnits != c.open || got.EstimatedOrderCount != c.open || trend != c.open || prev != c.prev {
			t.Fatalf("筛选 %+v，起始日 %s，已结算 %d 单 %d 件，预估 %d 单 %d 件，趋势本期 %d 上期 %d", c, got.From, got.SettledOrderCount, got.SettledUnits, got.EstimatedOrderCount, got.EstimatedUnits, trend, prev)
		}
	}
}

func TestOrderOverviewIncludesAllMatchingOrders(t *testing.T) {
	f := newOrderFixture(t)
	rows := make([]map[string]any, 2001)
	for i := range rows {
		rows[i] = map[string]any{"project_id": f.projectID, "order_no": fmt.Sprintf("OV-%04d", i), "status": "paid", "base_total": 100, "payment_method": "card", "create_time": "2023-03-01T12:00:00Z"}
	}
	if err := f.db.Table("orders").CreateInBatches(&rows, 500).Error; err != nil {
		t.Fatal(err)
	}
	got, err := f.orders.OrderOverview(context.Background(), f.projectID, "2023-03-01", "2023-03-01", "day", "card", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.EstimatedOrderCount != 2001 || got.EstimatedRevenue != 200100 {
		t.Fatalf("预估被截断，实际 %d 单 %d 分", got.EstimatedOrderCount, got.EstimatedRevenue)
	}

}

// 阶段 E：商品概览按订单行快照聚合；已结算与未完结两组不相加，四个维度各自出数据。
func TestProductOverviewAggregatesBySnapshot(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	pid, vid := f.addProduct(t, "概览统计商品", 120, 20)
	// 分类 / 品牌 / 标签先挂到商品上，下单时 order_items 才会冻结对应快照。
	cat, cerr := f.products.CreateCategory(ctx, &productdto.CreateCategoryReq{
		ProjectID: f.projectID, Name: "概览分类", Slug: "overview-cat"})
	if cerr != nil {
		t.Fatalf("建分类失败: %v", cerr)
	}
	brand, berr := f.products.CreateBrand(ctx, &productdto.CreateBrandReq{
		ProjectID: f.projectID, Name: "概览品牌", Slug: "overview-brand"})
	if berr != nil {
		t.Fatalf("建品牌失败: %v", berr)
	}
	tag, terr := f.products.CreateTag(ctx, &productdto.CreateTagReq{
		ProjectID: f.projectID, Name: "概览标签", Slug: "overview-tag"})
	if terr != nil {
		t.Fatalf("建标签失败: %v", terr)
	}
	brandID := brand.ID
	if _, uerr := f.products.Update(ctx, &productdto.UpdateReq{
		ID: pid, ProjectID: f.projectID,
		CategoryIDs: []string{cat.ID}, TagIDs: []string{tag.ID}, BrandID: &brandID,
	}); uerr != nil {
		t.Fatalf("给商品挂目录失败: %v", uerr)
	}
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	view, verr := f.orders.ProductOverview(ctx, []projectcontract.ProjectResp{{ID: f.projectID}}, &orderdto.OverviewQuery{Project: f.projectID, Dim: "attr"}, true)
	if verr != nil {
		t.Fatalf("读商品概览失败: %v", verr)
	}
	// 商品概览是销量视角：刚付款的那张单（2 件）进销量与动销商品数。
	if view.Units != 2 || view.SoldProducts != 1 {
		t.Fatalf("销量口径不对: units=%d sold=%d 期望 2/1", view.Units, view.SoldProducts)
	}
	if len(view.TopProducts) != 1 || view.TopProducts[0].Sub != pid || view.TopProducts[0].Value != 2 {
		t.Fatalf("商品排行应只含该商品 2 件: %+v", view.TopProducts)
	}
	// 分类 / 品牌 / 标签三个维度都能出数据，且带上目录 id 供带参跳转。
	for _, dim := range []string{"category", "brand", "tag"} {
		dimView, derr := f.orders.ProductOverview(ctx, []projectcontract.ProjectResp{{ID: f.projectID}}, &orderdto.OverviewQuery{Project: f.projectID, Dim: dim}, true)
		if derr != nil {
			t.Fatalf("%s 维度读概览失败: %v", dim, derr)
		}
		if len(dimView.DimGroups) != 1 || len(dimView.DimGroups[0].Rows) != 1 {
			t.Fatalf("%s 维度应有 1 行，实际 %+v", dim, dimView.DimGroups)
		}
		row := dimView.DimGroups[0].Rows[0]
		if row.Units != 2 {
			t.Fatalf("%s 维度销量应与订单行一致: %+v", dim, row)
		}
		if row.ID == "" {
			t.Fatalf("%s 维度应带目录 id 才能带参跳商品列表", dim)
		}
	}
	// 属性维度需要变体选项值，simple 商品没有 → 空态。
	if len(view.DimGroups) != 0 {
		t.Fatalf("simple 商品没有变体选项，属性维度应为空: %+v", view.DimGroups)
	}
	// 商品与库存 KPI：只有这一个在售商品。
	if view.ActiveProducts != 1 || view.TotalProducts != 1 {
		t.Fatalf("商品与库存 KPI 不对: active=%d total=%d", view.ActiveProducts, view.TotalProducts)
	}
	// 销售趋势：默认区间（本周）按日聚合，点不为空（刚付的那单落在今天的桶里）。
	if view.TrendGrain != "day" || len(view.TrendPoints) == 0 {
		t.Fatalf("趋势应存在且按日聚合: grain=%s points=%d", view.TrendGrain, len(view.TrendPoints))
	}
}

// 阶段 E：属性维度按变体选项值聚合（属性 key → 属性名、值 key → 值名、销量口径与排行一致）。
func TestProductOverviewAttributeDimension(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	// 属性目录：key=color、值 key=black / label=黑；变体的 option_values 存属性 key → 值 key。
	isVariation := true
	attr, aerr := f.products.CreateAttribute(ctx, &productdto.CreateAttributeReq{
		ProjectID: f.projectID, Key: "color", Name: "颜色", IsVariation: &isVariation,
		Values: []productdto.AttributeValueReq{{Key: "black", Label: "黑"}},
	})
	if aerr != nil {
		t.Fatalf("建属性失败: %v", aerr)
	}
	_, vid := f.addProduct(t, "属性维度商品", 80, 10)
	if _, verr := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{
		ProjectID: f.projectID, ID: vid,
		OptionValues: json.RawMessage(`{"color":"black"}`),
	}); verr != nil {
		t.Fatalf("给变体写选项值失败: %v", verr)
	}
	created, cerr := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 3))
	if cerr != nil {
		t.Fatalf("建单失败: %v", cerr)
	}
	f.payOrder(t, created.ID)

	view, oerr := f.orders.ProductOverview(ctx, []projectcontract.ProjectResp{{ID: f.projectID}}, &orderdto.OverviewQuery{Project: f.projectID, Dim: "attr"}, true)
	if oerr != nil {
		t.Fatalf("读属性维度失败: %v", oerr)
	}
	if len(view.DimGroups) != 1 {
		t.Fatalf("属性维度应只有 color 一组，实际 %d 组", len(view.DimGroups))
	}
	group := view.DimGroups[0]
	if group.Key != attr.Key || group.Name != "颜色" {
		t.Fatalf("属性组应是 color/颜色，实际 %q/%q", group.Key, group.Name)
	}
	if len(group.Rows) != 1 {
		t.Fatalf("组内应只有 black 一行，实际 %d 行", len(group.Rows))
	}
	row := group.Rows[0]
	if row.Label != "黑" || row.Key != "black" {
		t.Fatalf("属性值应显示值名「黑」并保留值 key，实际 %q/%q", row.Label, row.Key)
	}
	if row.Units != 3 {
		t.Fatalf("属性维度的销量应与订单行一致: units=%d 期望 3", row.Units)
	}
	if row.SharePct != 100 {
		t.Fatalf("单行时占比应为 100，实际 %v", row.SharePct)
	}
}

// 阶段 E：订单设置页数据往返一致（读回即保存值）。
func TestOrderSettingsPageDataRoundTrips(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if err := f.orders.SaveOrderSettingsPage(ctx, &orderdto.OrderSettingsFormReq{AutoFinishDays: 14,
		ProjectID: f.projectID, UnpaidCancelMinutes: 15, PendingRemindDays: 2, ReturnWindowDays: 9, OrderNoPrefix: "EE",
	}, "1", "tester"); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	page, err := f.orders.OrderSettingsPageData(ctx, f.projectID)
	if err != nil {
		t.Fatalf("读设置页失败: %v", err)
	}
	if page.Settings.UnpaidCancelMinutes != 15 || page.Settings.ReturnWindowDays != 9 || page.Settings.OrderNoPrefix != "EE" {
		t.Fatalf("设置页读回不对: %+v", page.Settings)
	}
	if page.SelectedProject != f.projectID {
		t.Fatalf("设置页工程 ID 不对: %+v", page)
	}
}

// 用实际聚合语句区分整页和片段，防止只裁掉返回字段、仍执行整页查询。
func TestProductOverviewSplitReadsOnlyBreakdown(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.products.NewProductBadge(cancelled, f.projectID); err == nil {
		t.Fatal("新品设置读取失败不能伪装成未启用")
	}
	_, id := f.addProduct(t, "按需汇总", 30, 12)
	order, err := f.orders.CreateOrder(ctx, f.createBaseReq(id, 3))
	if err != nil {
		t.Fatal(err)
	}
	f.payOrder(t, order.ID)
	projects, err := f.projects.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	q := &orderdto.OverviewQuery{Project: f.projectID, New: "1", Dim: "brand"}
	var sales, returns, trends int
	const hook = "test:product-overview"
	if err := f.db.Callback().Row().After("gorm:row").Register(hook, func(tx *gorm.DB) {
		sql := strings.ToLower(tx.Statement.SQL.String())
		switch {
		case strings.Contains(sql, "ri.received_quantity"):
			returns++
		case strings.Contains(sql, "date_trunc"):
			trends++
		case strings.Contains(sql, "max(i.product_name)"):
			sales++
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.db.Callback().Row().Remove(hook); err != nil {
			t.Error(err)
		}
	})
	split, err := f.orders.ProductOverview(ctx, projects, q, false)
	if err != nil {
		t.Fatal(err)
	}
	if split.NewOnly || len(split.TopProducts) != 1 || sales != 1 || returns != 0 || trends != 0 || split.TotalProducts != 0 {
		t.Fatalf("关闭新品后应返回全部排行，不加载汇总：%+v 取数 %d/%d/%d", split, sales, returns, trends)
	}
	full, err := f.orders.ProductOverview(ctx, projects, q, true)
	if err != nil {
		t.Fatal(err)
	}
	if sales != 3 || returns == 0 || trends == 0 || full.TotalProducts == 0 || !reflect.DeepEqual(split.TopProducts, full.TopProducts) || !reflect.DeepEqual(split.DimGroups, full.DimGroups) {
		t.Fatalf("整页与片段排行维度应一致，仅整页读取汇总：%+v 取数 %d/%d/%d", full, sales, returns, trends)
	}
}
