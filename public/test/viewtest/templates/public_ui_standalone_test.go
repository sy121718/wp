package templates

import (
	"strings"
	"testing"
)

func TestStandalonePublicUI(t *testing.T) {
	set := newAdminTestSet()
	for _, tc := range []struct {
		page string
		data map[string]any
		want []string
	}{
		{"mail_preference", map[string]any{
			"lang": "zh-CN", "Email": "visitor@example.com", "Token": "test-token",
			"Lists": []map[string]any{{"Name": "公告", "ListID": "42", "Status": "active"}},
		}, []string{`class="checkbox"`, `name="listIds" value="42" checked`, `action="/_t/p"`, `value="subscribe"`, `value="unsubscribe"`}},
		{"payment_mock", map[string]any{
			"lang": "zh-CN", "ChannelTitle": "模拟", "ChannelCode": "mock", "OrderNo": "test", "Currency": "CNY",
			"ProjectID": "1", "AmountText": "1.23", "Status": "pending", "Instructions": "", "AlreadySettled": false, "ConfirmSig": "test", "Ref": "order",
		}, []string{`action="/api/site/payments/mock/complete"`, `data-outcome="paid"`, `data-outcome="failed"`, `data-outcome="cancelled"`}},
	} {
		t.Run(tc.page, func(t *testing.T) {
			out, err := render(t, set, "site/"+tc.page+".html", tc.data)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range append(tc.want, `href="/static/css/ui.min.css`, `class="btn btn-primary"`, `method="post"`) {
				if !strings.Contains(out, want) {
					t.Errorf("独立页面缺少 %q", want)
				}
			}
			if strings.Contains(out, "<script") {
				t.Error("独立表单须保留无脚本操作")
			}
		})
	}
}
