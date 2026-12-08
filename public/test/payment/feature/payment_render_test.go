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
	"go_wp/pkg/view"
	viewjet "go_wp/pkg/view/jet"
)

func TestPaymentPagesRender(t *testing.T) {
	loader := multi.NewLoader(jet.NewOSFileSystemLoader("../../../../pkg/view/ui/templates"), jet.NewOSFileSystemLoader("../../../../internal/templates"))
	set := viewjet.NewJetSetFromLoader(loader, false, []string{"", ".html", ".jet"})
	data := &paymentservice.AdminData{
		Query:    &paymentdto.AdminQuery{ProjectID: "project-1"},
		Channels: []paymentservice.ChannelView{{Code: "cod", Title: "Cash on delivery", Mode: "live", Enabled: true}},
		Selected: paymentservice.ChannelView{Code: "ext_checkout", Driver: "external_app", Fields: []paymentservice.ChannelField{{ConfigField: outbound.ConfigField{Key: "shared_secret", LabelKey: "sharedsecret", Secret: true}, Value: "********"}}},
	}
	for _, tc := range []struct {
		name, marker string
		bare         bool
		value        any
	}{
		{"admin/payment/settings.html", `<select class="form-select" name="project">`, false, data},
		{"admin/payment/transactions.html", "<th>订单号</th>", false, data},
		{"admin/payment/webhooks.html", "<th>订单号</th>", false, data},
		{"admin/payment/drawers/channel_config_form.html", "type=\"password\" name=\"fieldValue\"", true, data},
		{"fragments/site_payment_return.html", "ORDER-42", true, &paymentdto.ReturnReceipt{OrderNo: "ORDER-42", Status: "pending"}},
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
			if len(c.Errors()) != 0 || rec.Code != 200 || !strings.Contains(rec.Body.String(), tc.marker) {
				t.Fatalf("渲染 %s: %d %v; 缺少 %q", tc.name, rec.Code, c.Errors(), tc.marker)
			}
		})
	}
}
