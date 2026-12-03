package purchasehttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// 采购财务页模板。
const (
	PurchaseSettingsPageTemplate = "admin/purchase/purchase_settings.html"
	PayablesAgingPageTemplate    = "admin/purchase/purchase_payables.html"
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
}

func (h *purchaseFinanceHandle) projectsOf(c *gin.Context, projectID string) (
	[]projectcontract.ProjectResp, string, error) {
	list, err := h.projects.List(c.Request.Context())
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
func (h *purchaseFinanceHandle) PurchaseBillForm(c *gin.Context) {
	q, err := binding.ParseQuery[purchasedto.FinanceDrawerQuery](c)
	if err != nil {
		pageview.FailParam(c, purchaseErrScene)
		return
	}
	pageview.RenderFragment(c, PurchaseBillFormTemplate, &purchasedto.FinanceDrawerPageResp{
		SelectedProject: q.Project, SourceID: q.SourceID, OrderID: q.OrderID,
	})
}

// PurchasePaymentForm 渲染登记付款抽屉。
func (h *purchaseFinanceHandle) PurchasePaymentForm(c *gin.Context) {
	q, err := binding.ParseQuery[purchasedto.FinanceDrawerQuery](c)
	if err != nil {
		pageview.FailParam(c, purchaseErrScene)
		return
	}
	pageview.RenderFragment(c, PurchasePaymentFormTemplate, &purchasedto.FinanceDrawerPageResp{
		SelectedProject: q.Project, SourceID: q.SourceID, OrderID: q.OrderID,
	})
}

// PurchaseSettingsPage 渲染采购设置页。
func (h *purchaseFinanceHandle) PurchaseSettingsPage(c *gin.Context) {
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
	settings, serr := h.svc.GetPurchaseSettings(c.Request.Context(), selected)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, serr)
		return
	}
	pageview.RenderPage(c, PurchaseSettingsPageTemplate, &purchasedto.PurchaseSettingsPageResp{
		Projects: list, SelectedProject: selected, Settings: settings,
	})
}

// PurchaseSettingsSave 保存采购设置。
func (h *purchaseFinanceHandle) PurchaseSettingsSave(c *gin.Context) {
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
	if serr := h.svc.SavePurchaseSettings(c.Request.Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, purchaseErrScene, serr)
		return
	}
	pageview.Success(c)
}

// PayablesAgingPage 渲染应付账龄页。
func (h *purchaseFinanceHandle) PayablesAgingPage(c *gin.Context) {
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
	aging, aerr := h.svc.PayableAging(c.Request.Context(), selected)
	if aerr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, aerr)
		return
	}
	pageview.RenderPage(c, PayablesAgingPageTemplate, &purchasedto.PayablesAgingPageResp{
		Projects: list, SelectedProject: selected, Aging: aging,
	})
}

// RecordBill 记采购账单。
func (h *purchaseFinanceHandle) RecordBill(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.BillForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	orderIDs := []string{}
	if oid := strings.TrimSpace(form.OrderID); oid != "" {
		orderIDs = append(orderIDs, oid)
	}
	if _, serr := h.svc.RecordBill(c.Request.Context(), &purchaseservice.BillReq{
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
func (h *purchaseFinanceHandle) RecordPayment(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PaymentForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	orderIDs := []string{}
	if oid := strings.TrimSpace(form.OrderID); oid != "" {
		orderIDs = append(orderIDs, oid)
	}
	if _, serr := h.svc.RecordPayment(c.Request.Context(), &purchaseservice.PaymentReq{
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
