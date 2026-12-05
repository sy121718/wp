package paymentdto

import (
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// TestReturnQueryOnlyModelsRef 守住回跳入口的查询串边界：
// ref 走专用 DTO 绑定，其余网关验签参数保持原样经 URL.Query() 交给驱动核对。
func TestReturnQueryOnlyModelsRef(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodGet, "/api/site/payments/return/p/c?ref=ord-1&sign_verify=sig&id=T1&status=paid", nil))

	q, err := binding.ParseQuery[ReturnQuery](c)
	if err != nil {
		t.Fatalf("绑定回跳查询失败: %v", err)
	}
	if q.Ref != "ord-1" {
		t.Fatalf("ref 应绑定为 ord-1，实际 %q", q.Ref)
	}
	// 历史行为：任意网关参数都由原始查询串透传给驱动，不被 DTO 截断。
	for key, want := range map[string]string{"sign_verify": "sig", "id": "T1", "status": "paid"} {
		if got := c.Request().URL.Query().Get(key); got != want {
			t.Fatalf("网关参数 %s 应为 %q，实际 %q", key, want, got)
		}
	}
}
