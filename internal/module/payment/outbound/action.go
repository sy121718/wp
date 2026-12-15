package outbound

import (
	"net/url"
	"strings"
	"unicode"

	"go_wp/internal/module/payment/dto"
)

// ValidateAction 核对浏览器可以执行的网关动作，限制可加载的脚本来源。
func ValidateAction(driver string, action PaymentAction) error {
	switch action.Type {
	case paymentdto.ActionNone:
		return nil
	case paymentdto.ActionRedirect:
		if isHTTPSDestination(action.RedirectURL) || (driver == "mock" && isMockCashierPath(action.RedirectURL)) {
			return nil
		}
	case paymentdto.ActionFormPost:
		if isHTTPSDestination(action.ActionURL) && len(action.FormFields) <= 64 {
			return nil
		}
	case paymentdto.ActionIframeSDK:
		if driver == "wintopay_card" && action.ClientToken != "" && isWintopayScript(action.ScriptURL) {
			return nil
		}
	}
	return ErrGateway
}

func isHTTPSDestination(raw string) bool {
	if strings.ContainsRune(raw, '\\') || strings.ContainsFunc(raw, unicode.IsSpace) || strings.ContainsFunc(raw, unicode.IsControl) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Opaque == ""
}

func isMockCashierPath(raw string) bool {
	if !strings.HasPrefix(raw, "/api/site/payments/mock/") || strings.HasPrefix(raw, "//") {
		return false
	}
	if strings.ContainsRune(raw, '\\') || strings.ContainsFunc(raw, unicode.IsSpace) || strings.ContainsFunc(raw, unicode.IsControl) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "" && u.Host == "" && u.User == nil && u.Opaque == "" && u.Fragment == ""
}

func isWintopayScript(raw string) bool {
	return raw == "https://widget.cartadicreditopay.com/iframe.js" || raw == "https://stg-gateway.wintopay.com/icashier/iframe.js"
}
