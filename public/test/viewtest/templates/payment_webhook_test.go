package templates

import (
	"strings"
	"testing"
)

func TestPaymentWebhookDirection(t *testing.T) {
	set := groupDSet(t)
	for _, tc := range []struct{ direction, label, status string }{
		{"outbound_api", "主动调用", "调用成功"},
		{"webhook", "回调", "验签通过"},
		{"external_report", "外部上报", "验签通过"},
		{"return", "支付回跳", "回跳已处理"},
	} {
		data := map[string]any{"Webhook": map[string]any{"Direction": tc.direction, "Verified": true, "HTTPStatus": 200, "OrderNo": "1", "Driver": "test", "LatencyMS": 1, "CreateTime": "2026-01-01", "HeadersJSON": map[string]string{}, "ErrorMessage": "", "PayloadText": "<test>"}}
		out, err := render(t, set, "admin/payment/drawers/webhook_detail", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{tc.label, tc.status, "&lt;test&gt;", "data-drawer-readonly"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s 缺少 %s，输出 %s", tc.direction, want, out)
			}
		}
	}
}
