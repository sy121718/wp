package paymentservice

import (
	"context"
	paymentdto "go_wp/internal/module/payment/dto"
	paymentenums "go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/outbound"
	"strings"
)

func (s *Service) BankTransferInstructions(ctx context.Context, q *paymentdto.AvailableQuery) ([]paymentdto.ManualPaymentInstructions, error) {
	if q == nil || q.ProjectID == "" || q.AmountMinor < 0 || q.Currency != "" && !outbound.KnownCurrency(q.Currency) {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	rows, err := s.store.Channels(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}
	out := []paymentdto.ManualPaymentInstructions{}
	for _, c := range rows {
		if c.Driver != "bacs" || !c.Enabled {
			continue
		}
		if q.Currency != "" && (!available(c, q.Currency, q.AmountMinor) || !countryAllowed(c, q.Country)) {
			continue
		}
		driver := s.gateways[c.Driver]
		if driver == nil {
			continue
		}
		if err := driver.ValidateConfig(c.PublicConfig, nil); err != nil {
			continue
		}
		fact := paymentdto.ManualPaymentInstructions{Code: c.Code, Title: c.Title, BankDetails: map[string]string{}}
		fact.Instructions, _ = c.PublicConfig["instructions"].(string)
		for _, key := range []string{"account_name", "account_number", "bank_name", "iban", "bic_swift"} {
			if value, ok := c.PublicConfig[key].(string); ok && strings.TrimSpace(value) != "" {
				fact.BankDetails[key] = value
			}
		}
		out = append(out, fact)
	}
	return out, nil
}
