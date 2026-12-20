package purchasehttp

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// 采购财务页模板。
const (
	PurchaseSettingsPageTemplate = "admin/purchase/purchase_settings.html"
)

type purchaseFinanceHandle struct {
	svc      purchaseFinanceService
	projects projectcontract.ProjectLister
}

// purchaseFinanceService 是采购设置 / 账龄 / 账单 / 付款需要的能力。
type purchaseFinanceService interface {
	GetPurchaseSettings(ctx context.Context, projectID string) (*purchaseservice.PurchaseSettings, error)
	SavePurchaseSettings(ctx context.Context, projectID string, in *purchaseservice.PurchaseSettings, operatorID, operatorName string) error
	PayableAging(ctx context.Context, projectID string) (*purchaseservice.AgingBuckets, error)
	RecordBill(ctx context.Context, req *purchaseservice.BillReq) (string, error)
	RecordPayment(ctx context.Context, req *purchaseservice.PaymentReq) (string, error)
	UnpaidBillOptions(ctx context.Context, projectID, sourceID, orderID string) ([]purchasecontract.UnpaidBill, error)
	SourceNameOf(ctx context.Context, projectID, sourceID string) (string, error)
}

func (h *purchaseFinanceHandle) projectsOf(c *web.Ctx, projectID string) (
	[]projectcontract.ProjectResp, string, error) {
	list, err := h.projects.List(c.Request().Context())
	if err != nil {
		return nil, "", err
	}
	return list, projectcontract.PickSelected(projectID, list), nil
}

// PurchaseBillFormTemplate / PurchasePaymentFormTemplate 是账单/付款抽屉。
const (
	PurchaseBillFormTemplate    = "admin/purchase/drawers/purchase_bill_form.html"
	PurchasePaymentFormTemplate = "admin/purchase/drawers/purchase_payment_form.html"
)

// PurchaseBillForm 渲染记账单抽屉。
func (h *purchaseFinanceHandle) PurchaseBillForm(c *web.Ctx) {
	q, err := binding.ParseQuery[purchasedto.FinanceDrawerQuery](c)
	if err != nil {
		pageview.FailParam(c, purchaseErrScene)
		return
	}
	data, derr := h.financeDrawerData(c, q)
	if derr != nil {
		purchaseFail(c, derr)
		return
	}
	pageview.RenderFragment(c, PurchaseBillFormTemplate, data)
}

// PurchasePaymentForm 渲染登记付款抽屉。
func (h *purchaseFinanceHandle) PurchasePaymentForm(c *web.Ctx) {
	q, err := binding.ParseQuery[purchasedto.FinanceDrawerQuery](c)
	if err != nil {
		pageview.FailParam(c, purchaseErrScene)
		return
	}
	data, derr := h.financeDrawerData(c, q)
	if derr != nil {
		purchaseFail(c, derr)
		return
	}
	pageview.RenderFragment(c, PurchasePaymentFormTemplate, data)
}

// financeDrawerData 组装记账单 / 登记付款抽屉的数据：
// 供应商只读名称（id 走 hidden）、未结账单下拉、币种与支付方式选择器；明确传播查询错误。
func (h *purchaseFinanceHandle) financeDrawerData(c *web.Ctx, q *purchasedto.FinanceDrawerQuery) (*purchasedto.FinanceDrawerPageResp, error) {
	ctx := c.Request().Context()
	out := &purchasedto.FinanceDrawerPageResp{
		SelectedProject: q.Project, SourceID: q.SourceID, OrderID: q.OrderID, BillID: q.BillID,
	}
	name, nerr := h.svc.SourceNameOf(ctx, q.Project, q.SourceID)
	if nerr != nil {
		return nil, nerr
	}
	out.SourceName = name
	bills, err := h.svc.UnpaidBillOptions(ctx, q.Project, q.SourceID, q.OrderID)
	if err != nil {
		return nil, err
	}
	currencies := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, b := range bills {
		out.Bills = append(out.Bills, purchasedto.FinanceBillOption{
			Value: b.ID, BillNo: b.BillNo, Currency: b.Currency,
			UnpaidText: fmt.Sprintf("%.2f", b.UnpaidAmount), UnpaidRaw: b.UnpaidAmount,
		})
		if b.Currency != "" && !seen[b.Currency] {
			seen[b.Currency] = true
			currencies = append(currencies, b.Currency)
		}
	}
	settings, serr := h.svc.GetPurchaseSettings(ctx, q.Project)
	if serr != nil {
		return nil, serr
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

// PurchaseSettingsPage 渲染采购设置页。
func (h *purchaseFinanceHandle) PurchaseSettingsPage(c *web.Ctx) {
	q, err := binding.ParseQuery[purchasedto.PurchaseListQueryReq](c)
	if err != nil {
		pageview.FailParam(c, purchaseErrScene)
		return
	}
	list, selected, perr := h.projectsOf(c, q.ProjectID)
	if perr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, perr)
		return
	}
	settings, serr := h.svc.GetPurchaseSettings(c.Request().Context(), selected)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, serr)
		return
	}
	pageview.RenderPage(c, PurchaseSettingsPageTemplate, &purchasedto.PurchaseSettingsPageResp{
		Projects: list, SelectedProject: selected, Settings: settings,
	})
}

// PurchaseSettingsSave 保存采购设置。
func (h *purchaseFinanceHandle) PurchaseSettingsSave(c *web.Ctx) {
	form, err := binding.ParseForm[purchasedto.PurchaseSettingsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	in := &purchaseservice.PurchaseSettings{
		DefaultCurrency:       strings.TrimSpace(form.DefaultCurrency),
		DefaultTermDays:       atoiDefault(form.DefaultTermDays, 0),
		MatchTolerancePct:     atoiDefault(form.MatchTolerancePct, 5),
		DueAlertDays:          atoiDefault(form.DueAlertDays, 7),
		CodePrefix:            strings.TrimSpace(form.CodePrefix),
		RequireReceiptVoucher: form.RequireReceiptVoucher == "1",
	}
	if serr := h.svc.SavePurchaseSettings(c.Request().Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, purchaseErrScene, serr)
		return
	}
	pageview.Success(c)
}

// RecordBill 记采购账单。
func (h *purchaseFinanceHandle) RecordBill(c *web.Ctx) {
	form, err := binding.ParseForm[purchasedto.BillForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	orderIDs := []string{}
	if oid := strings.TrimSpace(form.OrderID); oid != "" {
		orderIDs = append(orderIDs, oid)
	}
	if _, serr := h.svc.RecordBill(c.Request().Context(), &purchaseservice.BillReq{
		ProjectID: form.ProjectID, BillNo: form.BillNo, SourceID: form.SourceID,
		Currency: form.Currency, Amount: form.Amount, OrderIDs: orderIDs,
		AttachmentIDs: form.AttachmentIDs, Remark: form.Remark,
		OperatorID: strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), OperatorName: builtin.OperatorName(c),
	}); serr != nil {
		pageview.FailScene(c, purchaseErrScene, serr)
		return
	}
	pageview.Success(c)
}

// RecordPayment 登记采购付款。
func (h *purchaseFinanceHandle) RecordPayment(c *web.Ctx) {
	form, err := binding.ParseForm[purchasedto.PaymentForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	orderIDs := []string{}
	if oid := strings.TrimSpace(form.OrderID); oid != "" {
		orderIDs = append(orderIDs, oid)
	}
	if _, serr := h.svc.RecordPayment(c.Request().Context(), &purchaseservice.PaymentReq{
		ProjectID: form.ProjectID, PaymentNo: form.PaymentNo, SourceID: form.SourceID,
		BillID: form.BillID, OrderIDs: orderIDs, Currency: form.Currency, Amount: form.Amount,
		Method: form.Method, AttachmentIDs: form.AttachmentIDs, Remark: form.Remark,
		OperatorID: strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), OperatorName: builtin.OperatorName(c),
	}); serr != nil {
		pageview.FailScene(c, purchaseErrScene, serr)
		return
	}
	pageview.Success(c)
}

func atoiDefault(raw string, fallback int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return v
	}
	return fallback
}
