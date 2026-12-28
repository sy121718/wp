package purchasehttp

import (
	"context"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type purchaseFinanceHandle struct {
	svc      purchaseFinanceService
	projects projectcontract.ProjectLister
}

// purchaseFinanceService 是采购设置 / 账龄 / 账单 / 付款需要的能力。
type purchaseFinanceService interface {
	purchaseservice.FinanceReader
	SavePurchaseSettings(ctx context.Context, projectID string, in *purchaseservice.PurchaseSettings, operatorID, operatorName string) error
	PayableAging(ctx context.Context, projectID string) (*purchaseservice.AgingBuckets, error)
	RecordBill(ctx context.Context, req *purchaseservice.BillReq) (string, error)
	RecordPayment(ctx context.Context, req *purchaseservice.PaymentReq) (string, error)
}

func (h *purchaseFinanceHandle) projectsOf(c *web.Ctx, projectID string) (
	[]projectcontract.ProjectResp, string, error) {
	list, err := h.projects.List(c.Context())
	if err != nil {
		return nil, "", err
	}
	return list, projectcontract.PickSelected(projectID, list), nil
}

func (h *purchaseFinanceHandle) PurchaseBillForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.FinanceDrawerQuery](c)
	if err != nil {
		return nil, err
	}
	return purchaseservice.FinanceOptions(c.Context(), h.svc, q, false)
}

func (h *purchaseFinanceHandle) PurchasePaymentForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.FinanceDrawerQuery](c)
	if err != nil {
		return nil, err
	}
	return purchaseservice.FinanceOptions(c.Context(), h.svc, q, true)
}

// PurchaseSettingsPage 渲染采购设置页。
func (h *purchaseFinanceHandle) PurchaseSettingsPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.PurchaseListQueryReq](c)
	if err != nil {
		return nil, err
	}

	list, selected, err := h.projectsOf(c, q.ProjectID)
	if err != nil {
		return nil, err
	}

	settings, err := h.svc.GetPurchaseSettings(c.Context(), selected)
	if err != nil {
		return nil, err
	}

	return &purchasedto.PurchaseSettingsPageResp{
		Projects: list, SelectedProject: selected, Settings: settings,
	}, nil
}

// PurchaseSettingsSave 保存采购设置。
func (h *purchaseFinanceHandle) PurchaseSettingsSave(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseSettingsForm](c)
	if err != nil {
		return err
	}

	in := &purchaseservice.PurchaseSettings{
		DefaultCurrency:       strings.TrimSpace(form.DefaultCurrency),
		DefaultTermDays:       atoiDefault(form.DefaultTermDays, 0),
		MatchTolerancePct:     atoiDefault(form.MatchTolerancePct, 5),
		DueAlertDays:          atoiDefault(form.DueAlertDays, 7),
		CodePrefix:            strings.TrimSpace(form.CodePrefix),
		RequireReceiptVoucher: form.RequireReceiptVoucher == "1",
	}
	return h.svc.SavePurchaseSettings(c.Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c))
}

// RecordBill 记采购账单。
func (h *purchaseFinanceHandle) RecordBill(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.BillForm](c)
	if err != nil {
		return err
	}

	orderIDs := []string{}
	if oid := strings.TrimSpace(form.OrderID); oid != "" {
		orderIDs = append(orderIDs, oid)
	}
	_, err = h.svc.RecordBill(c.Context(), &purchaseservice.BillReq{
		ProjectID: form.ProjectID, BillNo: form.BillNo, SourceID: form.SourceID,
		Currency: form.Currency, Amount: form.Amount, OrderIDs: orderIDs,
		AttachmentIDs: form.AttachmentIDs, Remark: form.Remark,
		OperatorID: strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), OperatorName: builtin.OperatorName(c),
	})
	return err
}

// RecordPayment 登记采购付款。
func (h *purchaseFinanceHandle) RecordPayment(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PaymentForm](c)
	if err != nil {
		return err
	}

	orderIDs := []string{}
	if oid := strings.TrimSpace(form.OrderID); oid != "" {
		orderIDs = append(orderIDs, oid)
	}
	_, err = h.svc.RecordPayment(c.Context(), &purchaseservice.PaymentReq{
		ProjectID: form.ProjectID, PaymentNo: form.PaymentNo, SourceID: form.SourceID,
		BillID: form.BillID, OrderIDs: orderIDs, Currency: form.Currency, Amount: form.Amount,
		BillAppliedAmount: form.BillAppliedAmount, Method: form.Method, AttachmentIDs: form.AttachmentIDs, Remark: form.Remark,
		OperatorID: strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), OperatorName: builtin.OperatorName(c),
	})
	return err
}

func atoiDefault(raw string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return v
	}
	return fallback
}
