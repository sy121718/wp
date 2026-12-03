package offline

import (
	"context"
	"strings"

	"go_wp/internal/module/payment/outbound"
)

// Driver implements a payment method collected outside an online gateway.
type Driver struct{ code string }

// BankTransfer creates the bank transfer driver.
func BankTransfer() Driver { return Driver{code: "bacs"} }

// CashOnDelivery creates the cash on delivery driver.
func CashOnDelivery() Driver { return Driver{code: "cod"} }

func (d Driver) Driver() string { return d.code }
func (d Driver) Spec() outbound.DriverSpec {
	spec := outbound.DriverSpec{Driver: d.code, LabelKey: d.code, Title: "Cash on delivery", ActionMode: "none"}
	if d.code == "bacs" {
		spec.Title = "Bank transfer"
		spec.Fields = []outbound.ConfigField{
			{Key: "account_name", LabelKey: "acctname", Kind: "text", Required: true},
			{Key: "account_number", LabelKey: "acctno", Kind: "text"},
			{Key: "bank_name", LabelKey: "bankname", Kind: "text", Required: true},
			{Key: "iban", LabelKey: "iban", Kind: "text"},
			{Key: "bic_swift", LabelKey: "bicswift", Kind: "text"},
		}
	} else {
		spec.Fields = []outbound.ConfigField{{Key: "allowed_countries", LabelKey: "payCountries", Kind: "text"}}
	}
	spec.Fields = append(spec.Fields, outbound.ConfigField{Key: "instructions", LabelKey: "payInstructions", Kind: "textarea"})
	return spec
}

func value(c map[string]any, k string) string { v, _ := c[k].(string); return v }

func (d Driver) ValidateConfig(pub map[string]any, _ map[string]string) error {
	if d.code == "bacs" && (value(pub, "bank_name") == "" || value(pub, "account_name") == "" || value(pub, "account_number") == "" && value(pub, "iban") == "") {
		return outbound.ErrInvalidConfig
	}
	return nil
}

func (d Driver) TestConnection(_ context.Context, cfg outbound.ChannelRuntimeConfig) error {
	return d.ValidateConfig(cfg.Public, cfg.Secrets)
}

func (d Driver) Initiate(_ context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	if err := d.ValidateConfig(cfg.Public, cfg.Secrets); err != nil {
		return nil, err
	}
	action := outbound.PaymentAction{Type: "none", Instructions: value(cfg.Public, "instructions")}
	if d.code == "bacs" {
		action.BankDetails = map[string]string{}
		for _, field := range []string{"account_name", "account_number", "bank_name", "iban", "bic_swift"} {
			if v := strings.TrimSpace(value(cfg.Public, field)); v != "" {
				action.BankDetails[field] = v
			}
		}
	}
	return &outbound.InitiateResp{Action: action, Currency: in.Currency, AmountMinor: in.AmountMinor}, nil
}
func (Driver) VerifyWebhook(context.Context, outbound.ChannelRuntimeConfig, *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	return nil, outbound.ErrUnsupported
}
func (Driver) Query(context.Context, outbound.ChannelRuntimeConfig, *outbound.QueryReq) (*outbound.QueryResp, error) {
	return nil, outbound.ErrUnsupported
}
func (Driver) Refund(context.Context, outbound.ChannelRuntimeConfig, *outbound.RefundReq) (*outbound.RefundResp, error) {
	return nil, outbound.ErrUnsupported
}
func (Driver) SupportsRefund() bool { return false }
