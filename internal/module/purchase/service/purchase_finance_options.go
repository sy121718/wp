package purchaseservice

import (
	"context"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"strings"
)

type FinanceReader interface {
	GetPurchaseSettings(ctx context.Context, projectID string) (*PurchaseSettings, error)
	UnpaidBillOptions(ctx context.Context, projectID, sourceID, orderID string) ([]purchasecontract.UnpaidBill, error)
	SourceNameOf(ctx context.Context, projectID, sourceID string) (string, error)
}

// FinanceOptions 只在登记付款时查询未结账单。带账单的链接失效时不能退化为预付。
func FinanceOptions(ctx context.Context, reader FinanceReader, q *purchasedto.FinanceDrawerQuery, payment bool) (*purchasedto.FinanceDrawerPageResp, error) {
	out := &purchasedto.FinanceDrawerPageResp{
		SelectedProject: q.Project, SourceID: q.SourceID, OrderID: q.OrderID, BillID: q.BillID,
	}
	name, nerr := reader.SourceNameOf(ctx, q.Project, q.SourceID)
	if nerr != nil {
		return nil, nerr
	}
	out.SourceName = name
	settings, serr := reader.GetPurchaseSettings(ctx, q.Project)
	if serr != nil {
		return nil, serr
	}
	if settings != nil {
		out.Currency = strings.TrimSpace(settings.DefaultCurrency)
	}
	if !payment {
		return out, nil
	}
	bills, err := reader.UnpaidBillOptions(ctx, q.Project, q.SourceID, q.OrderID)
	if err != nil {
		return nil, err
	}
	currencies := make([]string, 0, 4)
	seen := map[string]bool{}
	found := q.BillID == ""
	for _, b := range bills {
		if b.ID == q.BillID && q.BillID != "" {
			out.Currency = b.Currency
			found = true
		}
		out.Bills = append(out.Bills, purchasedto.FinanceBillOption{
			Value: b.ID, BillNo: b.BillNo, Currency: b.Currency,
			UnpaidAmount: b.UnpaidAmount,
		})
		if b.Currency != "" && !seen[b.Currency] {
			seen[b.Currency] = true
			currencies = append(currencies, b.Currency)
		}
	}
	if !found {
		return nil, purchaseenums.Err(purchaseenums.ErrPayBillInvalid)
	}
	if settings != nil {
		if cur := strings.TrimSpace(settings.DefaultCurrency); cur != "" && !seen[cur] {
			currencies = append([]string{cur}, currencies...)
		}
	}
	for _, cur := range currencies {
		out.Currencies = append(out.Currencies, purchasedto.FinanceValueOption{Value: cur})
	}
	for _, m := range []string{"bank_transfer", "cash", "cheque", "other"} {
		out.Methods = append(out.Methods, purchasedto.FinanceValueOption{Value: m})
	}
	return out, nil
}
