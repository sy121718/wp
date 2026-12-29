package templates

import (
	"strings"
	"testing"
	"time"

	affiliatemodel "go_wp/internal/module/affiliate/model"
	affiliateservice "go_wp/internal/module/affiliate/service"
	cartdto "go_wp/internal/module/cart/dto"
	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	orderservice "go_wp/internal/module/order/service"
	paymentdto "go_wp/internal/module/payment/dto"
	paymentmodel "go_wp/internal/module/payment/model"
	paymentservice "go_wp/internal/module/payment/service"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseservice "go_wp/internal/module/purchase/service"
	subscriptionmodel "go_wp/internal/module/subscription/model"
	subscriptionservice "go_wp/internal/module/subscription/service"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/view"
)

func adminSalesAccessCases() map[string]accessCase {
	const project = "sales"
	const site = "shop"
	cases := map[string]accessCase{}
	add := func(path string, v any, markers ...string) {
		data := view.ViewMap(v)
		view.AttachPagination(data, v)
		sample := accessCase{data: data}
		if len(markers) > 0 {
			sample.check = func(t *testing.T, out string, allow bool) {
				t.Helper()
				for _, marker := range markers {
					if strings.Contains(out, marker) != allow {
						t.Errorf("授权 %v 时入口 %q 显隐不符", allow, marker)
					}
				}
			}
		}
		cases["admin/"+path+".html"] = sample
	}
	block := func(path, call string, v any, markers ...string) {
		add(path, v, markers...)
		name := "admin/" + path + ".html"
		sample := cases[name]
		sample.caller = `{{import "/` + name + `"}}` + call
		cases[name] = sample
	}

	add("affiliate/affiliate", &affiliateservice.Workspace{ProjectID: project, SiteID: site,
		Program: &affiliatemodel.Program{}, Members: []affiliatemodel.Member{{}},
	}, `action="/admin/affiliate/settings"`, `action="/admin/affiliate/member"`)
	snapshot := &cartdto.AbandonedCartRow{ID: "cart", Email: "buyer@example.test", Currency: "USD", EmailRecoveryEnabled: true, CanCreateCoupon: true, CanSendEmail: true}
	add("cart/abandoned_carts", &cartdto.AbandonedCartsPageResp{
		SelectedProject: project, Settings: &cartdto.CartSettingsResp{}, Rows: []*cartdto.AbandonedCartRow{snapshot},
	}, `action="/admin/cart/abandoned/settings/save"`, `action="/admin/cart/abandoned/email"`, `action="/admin/cart/abandoned/coupon"`, "/admin/cart/abandoned/logs")
	add("cart/drawers/recovery_logs", &cartdto.CartRecoveryLogsView{ProjectID: project, Snapshot: snapshot}, `action="/admin/cart/abandoned/note"`)
	add("subscription/index", &subscriptionservice.View{ProjectID: project, SiteID: site}, `action="/admin/subscriptions/plans/save"`)
	plan := &subscriptionmodel.Plan{ID: "monthly", ProjectID: project, SiteID: site, Name: "月付", IntervalUnit: "month", IntervalCount: 1}
	add("subscription/drawers/plan_edit", plan)
	block("subscription/components/plan_fields", `{{yield planFields(project=.ProjectID,site=.SiteID,plan=.)}}`, plan)
	add("giftcard/giftcards", map[string]any{
		"ProjectID": project, "SiteID": site, "UserID": 42, "IssueID": "issue", "Currencies": []string{"USD"}, "Pagination": pagination.NewPage(1, 1, 20),
		"Projects": []map[string]string{{"ID": project, "Name": "销售"}}, "Sites": []map[string]string{{"ID": site, "Name": "商店"}},
		"Summary": []map[string]any{}, "Entries": []map[string]any{},
		"Cards": []map[string]any{{
			"ID": "card", "Name": "礼品卡", "Currency": "USD", "UserID": 42, "Balance": 1000, "Suffix": "1234",
			"Frozen": false, "Expired": false, "CanSpend": true, "CanTopUp": true, "ChangeID": "change", "ExpiresAt": time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
		}},
	}, `action="/admin/giftcards/issue"`, `action="/admin/giftcards/change"`)

	detail := &paymentservice.AdminDetail{
		Transaction: paymentservice.TransactionView{Transaction: paymentmodel.Transaction{ID: "txn", ProjectID: project, OrderNo: "SO42", Currency: "USD"}, AmountText: "10.00"},
		Webhook:     paymentmodel.WebhookLog{ID: "log", ProjectID: project, Direction: "webhook", Verified: true},
	}
	channel := paymentservice.ChannelView{Code: "manual", Driver: "manual", Title: "线下支付"}
	payment := &paymentservice.AdminData{
		Query: &paymentdto.AdminQuery{ProjectID: project}, Channels: []paymentservice.ChannelView{channel}, Selected: channel,
		Transactions: []paymentservice.TransactionView{detail.Transaction}, Logs: []paymentmodel.WebhookLog{detail.Webhook},
	}
	add("payment/settings", payment, "/admin/payments/settings/form", "/admin/payments/settings/test")
	add("payment/transactions", payment, "/admin/payments/transactions/detail")
	add("payment/webhooks", payment, "/admin/payments/webhooks/detail")
	add("payment/drawers/channel_config_form", payment)
	add("payment/drawers/transaction_detail", detail)
	add("payment/drawers/webhook_detail", detail)
	block("payment/components/webhook_status", `{{yield paymentDirection(direction=.Webhook.Direction)}}{{yield paymentLogStatus(entry=.Webhook)}}`, detail)

	add("purchase/components/purchase_finance_records", &purchasedto.OrderFinancePanelResp{SelectedProject: project, OrderID: "po", SourceID: "supplier"},
		"/admin/inventory/purchases/bill-form", "/admin/inventory/purchases/payment-form", "/admin/inventory/purchases/return-form")
	add("purchase/components/purchase_returns_panel", &purchasedto.OrderReturnsPanelResp{SelectedProject: project, OrderID: "po", Returns: []purchasedto.OrderReturnView{{ID: "ret", ReturnNo: "R1"}}},
		"/admin/purchases/returns/detail")
	finance := &purchasedto.FinanceDrawerPageResp{SelectedProject: project}
	add("purchase/drawers/purchase_bill_form", finance)
	add("purchase/drawers/purchase_payment_form", finance)
	add("purchase/drawers/purchase_return_detail", &purchasedto.PurchaseReturnDetailResp{ReturnNo: "R1"})
	add("purchase/drawers/purchase_return_form", &purchasedto.PurchaseReturnPageResp{SelectedProject: project})
	add("purchase/purchase_settings", &purchasedto.PurchaseSettingsPageResp{SelectedProject: project, Settings: &purchaseservice.PurchaseSettings{DefaultCurrency: "USD"}})

	transfer := &inventorydto.TransferResp{}
	transfer.ID = "transfer"
	transfer.Actions.CanReview = true
	transferDetail := &inventorydto.TransferDetailPageResp{SelectedProject: project, Transfer: transfer, HasTransfer: true}
	block("inventory/components/inventory_settings_tabs", `{{yield inventorySettingsTabs(act="settings",proj=.SelectedProject)}}`, &inventorydto.ProjectScopedPageResp{SelectedProject: project}, "/admin/inventory/settings", "/admin/inventory/reasons")
	block("inventory/components/transfer_actions", `{{yield transferActions(actions=.Transfer.Actions,args=queryArgs("projectId",.SelectedProject,"id",.Transfer.ID))}}`,
		transferDetail, "/admin/inventory/transfers/action/approve", "/admin/inventory/transfers/action/reject")
	add("inventory/inventory_transfer_detail", transferDetail, "/admin/inventory/transfers/action/approve")
	add("inventory/drawers/inventory_reason_edit", &inventorydto.ReasonFormPageResp{SelectedProject: project, Row: &inventorydto.ReasonResp{}})
	add("inventory/drawers/inventory_batch_adjust", &inventorydto.InventoryBatchAdjustPageResp{SelectedProject: project})
	add("inventory/drawers/inventory_batch_list", &inventorydto.BatchDrawerResp{SelectedProject: project, Stock: &inventorydto.StockResp{}})
	add("inventory/drawers/inventory_cost_reval_form", &inventorydto.CostRevalFormResp{SelectedProject: project, SKUCode: "SKU1"})
	outbound := &inventorydto.OutboundOrderResp{Code: "OUT1"}
	form := &inventorydto.OutboundFormResp{SelectedProject: project, Outbound: outbound}
	add("inventory/drawers/inventory_outbound_detail", form)
	add("inventory/drawers/inventory_outbound_ship", form)
	add("inventory/drawers/inventory_return_inbound_detail", outbound)
	add("inventory/drawers/inventory_return_inbound_receive", &inventorydto.ReturnInboundFormResp{SelectedProject: project, Inbound: outbound})
	add("inventory/drawers/inventory_stock_import_form", &inventorydto.StockSKUFormPageResp{SelectedProject: project, Warehouses: []inventorydto.WarehouseRowResp{{ID: "wh", Name: "总仓", Code: "A"}}})
	add("inventory/drawers/inventory_stock_import_preview", &inventorydto.StockImportPreviewResp{ProjectID: project, FileName: "stock.csv"})
	add("inventory/inventory_alerts", &inventorydto.InventoryAlertsPageResp{SelectedProject: project})
	list := &inventorydto.OutboundOrderPageResp{SelectedProject: project, List: []*inventorydto.OutboundOrderResp{outbound}}
	add("inventory/inventory_outbound", list, "/admin/inventory/outbound/detail")
	add("inventory/inventory_return_inbound", list, "/admin/inventory/return-inbound/detail")
	add("inventory/inventory_reconcile", &inventorydto.BatchReconcilePageResp{SelectedProject: project})
	add("inventory/inventory_settings", &inventorydto.InventorySettingsPageResp{SelectedProject: project, Settings: &inventorydto.InventorySettingsReq{}, Preview: &inventorydto.SettingsPreview{}})

	add("order/aftersales", &orderdto.AftersaleWorkbenchView{SelectedProject: project,
		Counts: map[string]int64{"requested": 0, "approved": 0, "received": 1},
		Rows:   []orderdto.AftersaleRow{{ID: 42, Status: "received", CanRefund: true, ServiceType: "return_refund", Stage: "post_complete"}},
		Page:   pagination.NewPage(1, 1, 20),
	}, "/admin/returns/refund")
	block("order/components/aftersale_action", `{{yield aftersaleAction(id=42,refund=true)}}{{yield aftersaleAction(id=43,refund=false)}}`,
		map[string]any{"SelectedProject": project}, "/admin/returns/refund", "/admin/returns/cancel")
	cases["admin/order/components/aftersale_type.html"] = accessCase{caller: `{{include "/admin/order/components/aftersale_type.html" "return_refund"}}`}
	cases["admin/order/components/aftersale_stage.html"] = accessCase{caller: `{{include "/admin/order/components/aftersale_stage.html" "post_complete"}}`}
	add("order/components/coupon_batch_detail", &orderdto.CouponBatchResp{ID: "batch"})
	add("order/coupon_batches", &orderdto.CouponBatchesResp{ProjectID: project})
	coupon := &orderdto.CouponFormPageResp{SelectedProject: project, Coupon: &orderdto.CouponResp{Code: "SAVE"}}
	add("order/components/coupon_create_form", coupon)
	add("order/components/coupon_edit_form", coupon)
	block("order/components/coupon_eligibility", `{{yield couponEligibility(cp=.Coupon,project=.SelectedProject)}}`, coupon)
	block("order/components/coupon_values", `{{yield couponDiscount(cp=.Coupon)}}{{yield couponState(cp=.Coupon)}}{{yield couponWindow(cp=.Coupon)}}`, coupon)

	countries := []orderdto.CountryOptionResp{{Code: "CN", Label: "中国", Selected: true}}
	add("order/order_new", &orderdto.OrderNewPageResp{
		SelectedProject: project, FormReady: true, MaxRows: 20, CatalogCurrency: "CNY",
		Form:            orderdto.OrderNewFormResp{ProjectID: project, SameBilling: true, RequestID: "demo"},
		ItemRows:        []orderdto.OrderNewItemRowResp{{}, {}},
		Candidates:      []orderdto.SkuOptionResp{{ID: "v1", ProductName: "桌面音响", SKUCode: "DEMO-01", Price: 399, Available: 16, HasAvailable: true}},
		CurrencyOptions: []orderdto.CountryOptionResp{{Code: "CNY", Label: "人民币", Selected: true, IsDefault: true}},
		ShipCountries:   countries, BillCountries: countries,
	}, `type="submit" form="order-new-form"`)

	placed := time.Date(2026, 12, 27, 17, 45, 0, 0, time.Local)
	head := &orderdto.OrderResp{
		ID: 42, ProjectID: project, OrderNo: "SO42", Status: "pending", Currency: "CNY", Subtotal: 39900, Total: 39900,
		CustomerName: "林女士", CustomerEmail: "buyer@example.test", ShipCity: "杭州", ShipDistrict: "西湖区",
		CreatedVia: "checkout", CreateTime: utils.NewJSONTime(placed), PaymentMethodTitle: "微信支付",
		Attribution: &orderdto.Attribution{
			Landing: "/winter-audio", UTM: orderdto.UTMInfo{Source: "微信", Medium: "社交", Campaign: "冬季音响专题"},
			Session: orderdto.SessionInfo{Pages: 2, DurationSeconds: 100}, Device: orderdto.DeviceInfo{Type: "Mobile"},
			Trail: []orderdto.TrailPage{
				{At: "17:43", Title: "冬季音响专题", URL: "/winter-audio", Seconds: 65},
				{At: "17:44", Title: "桌面音响", URL: "/p/audio", Seconds: 35},
			},
		},
	}
	labels := orderservice.OrderStatusFacts(nil)
	order := &orderdto.OrderDetailResp{
		Head:  head,
		Items: []*orderdto.OrderItemResp{{ProductID: "audio", VariantID: "v1", ProductName: "桌面音响", SKU: "DEMO-01", VariantLabel: "麦芽白", UnitPrice: 39900, Quantity: 1, LineSubtotal: 39900, LineTotal: 39900}},
		Logs: []*orderdto.StatusLogResp{
			{ToStatus: "pending", OperatorType: "customer", OperatorName: "林女士", Remark: "提交订单", CreateTime: utils.NewJSONTime(placed)},
			{FromStatus: "pending", ToStatus: "pending", OperatorType: "system", Remark: "库存预占成功", CreateTime: utils.NewJSONTime(placed.Add(time.Second))},
			{FromStatus: "pending", ToStatus: "pending", OperatorType: "admin", OperatorName: "小周", Remark: "客户希望工作日配送", CreateTime: utils.NewJSONTime(placed.Add(5 * time.Minute))},
		},
	}
	fulfil := &orderdto.OrderFulfilDrawerResp{SelectedProject: project, Order: order, OrderStatusLabels: labels}
	actions := orderdto.OrderActions{CanPay: true, CanCancel: true, CanNote: true}
	country := func(code string) string { return code }
	add("order/order_detail", &orderdto.OrderDetailPageResp{
		SelectedProject: project, Order: order, OrderStatusLabels: labels, CountryLabel: country,
		Blocks: &orderdto.OrderEBlockViews{Actions: actions, Amount: &orderdto.OrderAmountBreakdown{
			Subtotal: head.Subtotal, Total: head.Total, BaseTotal: head.Total, FXBaseCode: head.Currency, FXRateText: "1",
		}},
	}, "/admin/orders/pay-form", "/admin/orders/cancel-form", "/admin/orders/note-form", "/admin/products/detail?", `href="#od-cost-adj-widget"`)
	refund := &orderdto.ReturnDetailResp{
		Return:           &orderdto.ReturnResp{ID: 7, OrderID: head.ID, OrderNo: head.OrderNo, Status: "requested", CanApprove: true, CanReject: true},
		ReturnStatusFact: orderdto.StatusLabelFact{Key: "owAwaitReview", Fallback: "待确认"},
	}
	add("order/return_detail", &orderdto.ReturnDetailPageResp{SelectedProject: project, Detail: refund, CountryLabel: country}, "action=approve", "action=reject")
	add("order/return_action", &orderdto.ReturnActionPageResp{SelectedProject: project, Detail: refund, Action: "approve"})
	block("order/components/order_actions", `{{args:=queryArgs("project",.ProjectID,"orderId",.OrderID)}}
{{yield orderActions(args=args,actions=.Actions,canContinue=false)}}{{yield completedAftersale(args=args)}}`,
		map[string]any{"ProjectID": project, "OrderID": head.ID, "Actions": actions},
		"/admin/orders/pay-form", "/admin/orders/cancel-form", "/admin/returns/new")
	block("order/components/order_status", `{{yield orderStatus(o=.Order.Head,labels=.OrderStatusLabels)}}`, fulfil)
	add("order/components/order_bulk_finish_result", &orderdto.BulkFinishResult{})
	settlement := &orderdto.SettlementSummary{Currency: "USD", Grain: "day", From: "2026-01-01", To: "2026-01-31"}
	overview := &orderdto.OrderOverviewPageResp{SelectedProject: project, Settlement: settlement, Currency: "USD", EstimatedOrders: []*orderdto.OverviewRankRow{{Label: head.OrderNo, OrderID: head.ID}}}
	add("order/order_overview", overview)
	add("order/components/order_overview_risk", overview, "/admin/orders/detail")
	add("order/components/order_overview_slow", overview)
	add("order/components/order_overview_waterfall", overview)
	block("order/components/order_profit", `{{yield orderProfit(profit=.Profit,currency=.Currency)}}`, &orderdto.OrderProfitFragmentView{Profit: &orderdto.OrderProfitView{}, Currency: "USD"})
	block("order/components/order_settlement_filter", `{{yield orderSettlementFilter(path="/admin/orders/overview",overview=true)}}`, overview)
	add("order/components/order_settlement_metrics", settlement)
	add("order/components/order_settlement_periods", settlement)
	add("order/components/order_workbench_cards", map[string]any{"SelectedProject": project, "WorkbenchCards": &orderdto.OrderWorkbenchCards{Pending: true, PendingCount: 1}})
	add("order/components/order_write_result", map[string]any{"ProjectID": project, "Order": head})
	add("order/components/tracking_batch", map[string]any{
		"ProjectID": project, "CSV": "SO42,T1,in_transit,2026-01-01 12:00:00,上海,运输中", "Revision": "1", "New": 1, "Existing": 0, "Invalid": 0, "Applied": false, "CanApply": true,
		"Rows": []map[string]any{{
			"Line": 1, "OrderNo": head.OrderNo, "CarrierName": "快递", "TrackingNo": "T1", "Status": "in_transit", "Issue": "", "Duplicate": false,
			"OccurredAt": time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), "Location": "上海", "Detail": "运输中",
		}},
	}, `action="/admin/orders/tracking/apply"`)
	block("order/components/tracking_status", `{{yield trackingStatus(status="in_transit")}}`, map[string]any{})
	add("order/discounts", &orderdto.DiscountRulesPageResp{SelectedProject: project})
	add("order/drawers/aftersale_form", &orderdto.AftersaleDrawerView{Project: project})
	add("order/drawers/discount_rule_form", &orderdto.DiscountRuleDrawerResp{})
	for _, action := range []string{"adjust", "dispatch", "finish", "replace"} {
		add("order/drawers/order_"+action+"_form", fulfil)
	}
	costs := view.ViewMap(&orderservice.OrderCostAdjustDrawerResp{SelectedProject: project, OrderID: head.ID, OrderNo: head.OrderNo, DefaultCurrency: "USD"})
	costs["Items"] = orderservice.OrderCostAdjustHistoryResp{}.Items
	block("order/drawers/order_cost_adjust_form", `{{yield form()}}{{yield history()}}`, costs)
	add("order/drawers/order_import_form", &orderdto.OrderImportFormResp{SelectedProject: project})
	add("order/drawers/order_import_preview", &orderdto.OrderImportPreviewResp{ProjectID: project, FileName: "orders.csv"})
	add("order/drawers/order_items_adjust_form", &orderdto.OrderItemsAdjustDrawerResp{SelectedProject: project, Order: order, CanEdit: true})
	add("order/drawers/order_quick_action", &orderdto.OrderQuickActionView{ProjectID: project, OrderID: head.ID, OrderNo: head.OrderNo, Action: "pay"})
	add("order/drawers/order_reserve_form", &orderdto.OrderReserveDrawerResp{SelectedProject: project, OrderID: head.ID, OrderNo: head.OrderNo, CanRetry: true})
	add("order/drawers/order_ship_form", &orderdto.ShipFormFragmentResp{Form: &orderdto.ShipForm{}})
	add("order/drawers/tax_rule_edit", &orderdto.TaxRuleResp{})
	add("order/order_completed", &orderdto.CompletedWorkbenchView{SelectedProject: project, Settlement: settlement})
	add("order/order_pending", &orderdto.PendingWorkbenchView{
		SelectedProject: project, Orders: []orderdto.WorkbenchOrder{{ID: head.ID, OrderNo: head.OrderNo, Status: head.Status, Actions: actions}},
	}, "/admin/orders/pay-form", "/admin/orders/cancel-form", `action="/admin/orders/bulk-finish"`)
	add("order/orders", &orderdto.OrderListResult{
		SelectedProject: project, OrderStatusLabels: labels, Orders: []orderdto.OrderListRow{{OrderResp: head}},
	}, "/admin/orders/new", "/admin/orders/overview", "/admin/orders/export")
	add("order/order_settings", &orderdto.OrderSettingsPageResp{
		SelectedProject: project,
		Settings:        &orderdto.OrderSettingsReq{UnpaidCancelMinutes: 30, PendingRemindDays: 3, ReturnWindowDays: 7, AutoFinishDays: 15, OrderNoPrefix: "SO"},
		NotifySettings:  &orderdto.OrderNotifySettingsResp{PaidTemplate: "paid"},
		TemplateOptions: []*orderdto.OrderNotifyTemplateOption{{Key: "paid", Name: "付款成功"}, {Key: "shipped", Name: "发货通知"}},
	}, `type="submit" form="order-settings-form"`, `type="submit" form="order-notify-settings-form"`)
	add("order/taxes", &orderdto.TaxAdminResp{Taxes: &orderdto.TaxRulesResp{ProjectID: project, Rules: []orderdto.TaxRuleResp{{ID: "tax-1", ProjectID: project, SiteID: site, Name: "税区", Rate: "5"}}}}, `action="/admin/order-taxes/save"`, `/admin/order-taxes/edit?`, `action="/admin/order-taxes/delete"`)
	return cases
}
