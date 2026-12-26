package feature

import (
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"

	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
	"go_wp/internal/module/payment/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/view"
	viewjet "go_wp/pkg/view/jet"
)

func TestPaymentPagesRender(t *testing.T) {
	loader := multi.NewLoader(jet.NewOSFileSystemLoader("../../../../pkg/view/ui/templates"), jet.NewOSFileSystemLoader("../../../../internal/templates"))
	set := viewjet.NewJetSetFromLoader(loader, false, []string{"", ".html", ".jet"})
	data := &paymentservice.AdminData{
		Query: &paymentdto.AdminQuery{ProjectID: "project-1"},
		Projects: []projectcontract.ProjectResp{
			{ID: "project-1", Name: "工程一"},
			{ID: "project-2", Name: "工程二"},
		},
		Channels: []paymentservice.ChannelView{{Code: "cod", Title: "Cash on delivery", Mode: "live", Enabled: true}},
		Transactions: []paymentservice.TransactionView{
			{
				Transaction:  model.Transaction{ID: "tx-jpy", OrderNo: "ORD-JPY", ChannelCode: "stripe", Driver: "stripe", Kind: "charge", Status: "succeeded", Currency: "JPY", AmountMinor: 1000},
				AmountText:   outbound.FormatDecimal(1000, "JPY"),
				FeeFixedText: outbound.FormatDecimal(50, "JPY"),
			},
			{
				Transaction:  model.Transaction{ID: "tx-kwd", OrderNo: "ORD-KWD", ChannelCode: "stripe", Driver: "stripe", Kind: "charge", Status: "succeeded", Currency: "KWD", AmountMinor: 12345},
				AmountText:   outbound.FormatDecimal(12345, "KWD"),
				FeeFixedText: outbound.FormatDecimal(100, "KWD"),
			},
		},
		Selected: paymentservice.ChannelView{Code: "ext_checkout", Driver: "external_app", Fields: []paymentservice.ChannelField{{ConfigField: outbound.ConfigField{Key: "shared_secret", LabelKey: "sharedsecret", Secret: true}, Value: "********"}}},
	}
	txDetailData := &paymentservice.AdminDetail{
		Kind: "transaction",
		Transaction: paymentservice.TransactionView{
			Transaction:  model.Transaction{ID: "tx-jpy", OrderNo: "ORD-JPY", ChannelCode: "stripe", Driver: "stripe", Kind: "charge", Status: "succeeded", Currency: "JPY", AmountMinor: 1000, FeeFixedCents: 50},
			AmountText:   outbound.FormatDecimal(1000, "JPY"),
			FeeFixedText: outbound.FormatDecimal(50, "JPY"),
		},
	}
	outboundLogDetail := &paymentservice.AdminDetail{
		Kind: "webhook",
		Webhook: model.WebhookLog{
			ID: "log-1", OrderNo: "ORD-1", Driver: "stripe", Direction: "outbound_api", Verified: false, HTTPStatus: 200,
		},
	}
	mockData := &paymentdto.MockCashierResp{
		ProjectID:    "project-1",
		ChannelCode:  "mock",
		ChannelTitle: "模拟支付",
		Ref:          "tx-ref-1",
		OrderNo:      "ORD-MOCK-1",
		Currency:     "JPY",
		AmountMinor:  2599,
		AmountText:   outbound.FormatDecimal(2599, "JPY"),
		Status:       "requires_action",
		ConfirmSig:   "sig-placeholder",
	}
	emptyData := &paymentservice.AdminData{
		Query:    data.Query,
		Projects: data.Projects,
	}
	webhookData := &paymentservice.AdminData{
		Query:    data.Query,
		Projects: data.Projects,
		Logs: []model.WebhookLog{
			{ID: "log-1", OrderNo: "ORD-1", Driver: "stripe", Direction: "outbound_api", Verified: false, HTTPStatus: 200, LatencyMS: 42},
		},
	}
	// 断言落在模板现状上：设置页是「工程筛选 + 渠道卡片网格」，配置表单是 `.form-grid` 抽屉
	// （internal/templates/admin/payment/settings.html:22/41、drawers/channel_config_form.html:19/80-82）。
	for _, tc := range []struct {
		caseName string
		name     string
		markers  []string
		absent   []string
		bare     bool
		value    any
	}{
		{"settings", "admin/payment/settings.html", []string{
			`id="payment-settings-project" name="project"`,
			`class="stat-grid payment-channel-grid"`,
			`data-channel="cod"`,
		}, nil, false, data},
		{"transactions_rows", "admin/payment/transactions.html", []string{"<th>订单号</th>", `<th class="col-actions">`, "JPY 1000", "KWD 12.345"}, []string{`colspan="7"`}, false, data},
		{"transactions_empty", "admin/payment/transactions.html", []string{"<th>订单号</th>", `<th class="col-actions">`, `colspan="7"`, "这个工程还没有支付流水"}, nil, false, emptyData},
		{"webhooks_rows", "admin/payment/webhooks.html", []string{"<th>订单号</th>", `<th class="col-actions">`, "ORD-1", "调用成功", "HTTP 200"}, []string{`colspan="7"`}, false, webhookData},
		{"webhooks_empty", "admin/payment/webhooks.html", []string{"<th>订单号</th>", `<th class="col-actions">`, `colspan="7"`, "这个工程还没有回调日志"}, nil, false, emptyData},
		{"transaction_detail", "admin/payment/drawers/transaction_detail.html", []string{"JPY 1000", "JPY 50"}, nil, true, txDetailData},
		{"webhook_detail", "admin/payment/drawers/webhook_detail.html", []string{"调用成功", "HTTP 200"}, nil, true, outboundLogDetail},
		{"channel_config_form", "admin/payment/drawers/channel_config_form.html", []string{
			`class="form-grid"`,
			`name="fieldKey"`,
			`id="pay-ch-field-shared_secret" name="fieldValue"`,
		}, nil, true, data},
		{"site_payment_return", "site/payment_return.html", []string{"ORDER-42"}, nil, true, &paymentdto.ReturnReceipt{OrderNo: "ORDER-42", Status: "pending"}},
		{"site_payment_mock", "site/payment_mock.html", []string{"ORD-MOCK-1", "2599 (JPY)", "/api/site/payments/mock/complete", `name="projectId" value="project-1"`, `name="channelCode" value="mock"`, `name="confirmSig" value="sig-placeholder"`}, nil, true, mockData},
	} {
		t.Run(tc.caseName, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c := webtest.Context(nil, rec)
			c.SetRenderer(viewjet.NewJetHTMLRenderWithSet(set))
			c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/payments/settings", nil))
			viewjet.AttachScope(c)
			var renderErr error
			if tc.bare {
				renderErr = c.BareView(tc.name, tc.value).Render(c)
			} else {
				renderErr = c.View(tc.name, view.PreparePage(c, view.MapOf(tc.value))).Render(c)
			}
			if renderErr != nil {
				t.Fatalf("渲染 %s 失败: %v", tc.name, renderErr)
			}
			body := rec.Body.String()
			for _, marker := range tc.markers {
				if len(c.Errors()) != 0 || rec.Code != 200 || !strings.Contains(body, marker) {
					t.Fatalf("渲染 %s: %d %v; 缺少 %q", tc.name, rec.Code, c.Errors(), marker)
				}
			}
			for _, forbidden := range tc.absent {
				if strings.Contains(body, forbidden) {
					t.Fatalf("渲染 %s 不应包含 %q", tc.name, forbidden)
				}
			}
		})
	}
}
