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
		Selected: paymentservice.ChannelView{Code: "ext_checkout", Driver: "external_app", Fields: []paymentservice.ChannelField{{ConfigField: outbound.ConfigField{Key: "shared_secret", LabelKey: "sharedsecret", Secret: true}, Value: "********"}}},
	}
	mockData := &paymentdto.MockCashierResp{
		ProjectID:    "project-1",
		ChannelCode:  "mock",
		ChannelTitle: "模拟支付",
		Ref:          "tx-ref-1",
		OrderNo:      "ORD-MOCK-1",
		Currency:     "USD",
		AmountMinor:  2599,
		Status:       "requires_action",
		ConfirmSig:   "sig-placeholder",
	}
	// 断言落在模板现状上：设置页是「工程筛选 + 渠道卡片网格」，配置表单是 `.form-grid` 抽屉
	// （internal/templates/admin/payment/settings.html:22/41、drawers/channel_config_form.html:19/80-82）。
	for _, tc := range []struct {
		name    string
		markers []string
		bare    bool
		value   any
	}{
		{"admin/payment/settings.html", []string{
			`id="payment-settings-project" name="project"`,
			`class="stat-grid payment-channel-grid"`,
			`data-channel="cod"`,
		}, false, data},
		{"admin/payment/transactions.html", []string{"<th>订单号</th>", `<th class="col-actions">`, `colspan="7"`}, false, data},
		{"admin/payment/webhooks.html", []string{"<th>订单号</th>", `<th class="col-actions">`, `colspan="7"`}, false, data},
		{"admin/payment/drawers/channel_config_form.html", []string{
			`class="form-grid"`,
			`name="fieldKey"`,
			`id="pay-ch-field-shared_secret" name="fieldValue"`,
		}, true, data},
		{"fragments/site_payment_return.html", []string{"ORDER-42"}, true, &paymentdto.ReturnReceipt{OrderNo: "ORDER-42", Status: "pending"}},
		{"fragments/site_payment_mock.html", []string{"ORD-MOCK-1", "/api/site/payments/mock/complete", `name="projectId" value="project-1"`, `name="channelCode" value="mock"`, `name="confirmSig" value="sig-placeholder"`}, true, mockData},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c := webtest.Context(nil, rec)
			c.SetRenderer(viewjet.NewJetHTMLRenderWithSet(set))
			c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/payments/settings", nil))
			viewjet.AttachScope(c)
			if tc.bare {
				view.RenderBare(c, tc.name, tc.value)
			} else {
				view.RenderPage(c, tc.name, tc.value)
			}
			body := rec.Body.String()
			for _, marker := range tc.markers {
				if len(c.Errors()) != 0 || rec.Code != 200 || !strings.Contains(body, marker) {
					t.Fatalf("渲染 %s: %d %v; 缺少 %q", tc.name, rec.Code, c.Errors(), marker)
				}
			}
		})
	}
}
