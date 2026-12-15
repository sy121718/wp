package outbound

import (
	"testing"

	"go_wp/internal/module/payment/dto"
)

func TestValidateAction(t *testing.T) {
	tests := []struct {
		name, driver string
		action       PaymentAction
		valid        bool
	}{
		{"线下支付", "bacs", PaymentAction{Type: paymentdto.ActionNone}, true},
		{"HTTPS 跳转", "stripe", PaymentAction{Type: paymentdto.ActionRedirect, RedirectURL: "https://checkout.stripe.com/session"}, true},
		{"HTTPS 表单", "external_app", PaymentAction{Type: paymentdto.ActionFormPost, ActionURL: "https://checkout.example.com/accept"}, true},
		{"模拟支付站内收银台路径", "mock", PaymentAction{Type: paymentdto.ActionRedirect, RedirectURL: "/api/site/payments/mock/proj-1/mock?ref=tx-1"}, true},
		{"模拟支付拒绝非收银台路径", "mock", PaymentAction{Type: paymentdto.ActionRedirect, RedirectURL: "/checkout"}, false},
		{"非模拟驱动拒绝站内收银台路径", "stripe", PaymentAction{Type: paymentdto.ActionRedirect, RedirectURL: "/api/site/payments/mock/proj-1/mock?ref=tx-1"}, false},
		{"仅允许安全协议", "external_app", PaymentAction{Type: paymentdto.ActionRedirect, RedirectURL: "http://checkout.example.com"}, false},
		{"缺少网关域名", "external_app", PaymentAction{Type: paymentdto.ActionRedirect, RedirectURL: "/checkout"}, false},
		{"官方卡组件", "wintopay_card", PaymentAction{Type: paymentdto.ActionIframeSDK, ScriptURL: "https://widget.cartadicreditopay.com/iframe.js", ClientToken: "token"}, true},
		{"扩展通道无脚本能力", "external_app", PaymentAction{Type: paymentdto.ActionIframeSDK, ScriptURL: "https://widget.cartadicreditopay.com/iframe.js", ClientToken: "token"}, false},
		{"拒绝未经登记的卡组件", "wintopay_card", PaymentAction{Type: paymentdto.ActionIframeSDK, ScriptURL: "https://checkout.example.com/iframe.js", ClientToken: "token"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateAction(tc.driver, tc.action); (err == nil) != tc.valid {
				t.Fatalf("动作验证结果 %v，期望通过=%v", err, tc.valid)
			}
		})
	}
}
