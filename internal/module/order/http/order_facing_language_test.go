package orderhttp

import (
	"errors"
	"go_wp/pkg/response"
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"strings"
	"testing"

	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/i18n"
)

func TestOrderFacingErrorsUseRequestLanguage(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		orderenums.ErrOrderNotFound:  {"en-US": "Order missing", "zh-CN": "订单不存在"},
		orderenums.ErrCouponNotFound: {"en-US": "Coupon missing", "zh-CN": "优惠码不存在"},
		orderenums.ErrReturnNotFound: {"en-US": "Return missing", "zh-CN": "退货单不存在"},
		response.InternalKey:         {"en-US": "Internal failure", "zh-CN": "内部错误"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	for _, tc := range []struct {
		name, key, english, chinese string
	}{
		{"order", orderenums.ErrOrderNotFound, "Order missing", "订单不存在"},
		{"coupon", orderenums.ErrCouponNotFound, "Coupon missing", "优惠码不存在"},
		{"return", orderenums.ErrReturnNotFound, "Return missing", "退货单不存在"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, lang := range []string{"en-US", "zh-CN"} {
				c := webtest.Context(nil, httptest.NewRecorder())
				c.SetRequest(httptest.NewRequest("GET", "/probe?lang="+lang, nil))
				want, internal := tc.english, "Internal failure"
				if lang == "zh-CN" {
					want, internal = tc.chinese, "内部错误"
				}
				if got := response.ResolveFailure(c, 404, orderErrScene, orderenums.Err(tc.key)).Message; got != want {
					t.Fatalf("%s: got %q, want %q", lang, got, want)
				}
				if got := response.ResolveFailure(c, 500, orderErrScene, errors.New("private SQLSTATE 42P01")).Message; got != internal || strings.Contains(got, "SQLSTATE") {
					t.Fatalf("internal error = %q", got)
				}
			}
		})
	}
}
