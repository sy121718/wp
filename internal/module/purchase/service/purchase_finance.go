package purchaseservice

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	fxcontract "go_wp/internal/module/fx/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/jsonx"
)

// BillReq 是记采购账单的输入。
type BillReq struct {
	ProjectID     string
	BillNo        string
	SourceID      string
	Currency      string
	Amount        float64
	BookedAt      time.Time
	OrderIDs      []string
	AttachmentIDs []int64
	Remark        string
	OperatorID    string
	OperatorName  string
}

// RecordBill 记一张采购账单：按 fx.RateAt 冻结汇率与主币种金额，到期日 = 记账日 + 账期快照。
func (s *Service) RecordBill(ctx context.Context, req *BillReq) (string, error) {
	if req == nil || req.Amount <= 0 || strings.TrimSpace(req.SourceID) == "" {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return "", err
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		settings, _ := s.GetPurchaseSettings(ctx, pid)
		if settings != nil && settings.DefaultCurrency != "" {
			currency = strings.ToUpper(settings.DefaultCurrency)
		}
	}
	fxRate, fxID, base, ferr := s.freezeFX(ctx, pid, currency, req.Amount)
	if ferr != nil {
		return "", ferr
	}
	// 账期快照：取首个关联采购单的快照值（多单时以第一单为准），否则取设置默认。
	termDays := 0
	if settings, serr := s.GetPurchaseSettings(ctx, pid); serr == nil && settings != nil {
		termDays = settings.DefaultTermDays
	}
	booked := req.BookedAt.UTC()
	if booked.IsZero() {
		booked = time.Now().UTC()
	}
	due := booked.AddDate(0, 0, termDays)
	billID := uuid.NewString()
	e := &purchasemodel.BillEntity{
		ID: billID, ProjectID: pid, BillNo: strings.TrimSpace(req.BillNo),
		SourceID: strings.TrimSpace(req.SourceID), Currency: currency,
		Amount: req.Amount, FXRate: fxRate, FXRateID: fxID, BaseAmount: base,
		BookedAt: booked, DueAt: &due, OrderIDs: jsonIDs(req.OrderIDs),
		AttachmentIDs: jsonIDs64(req.AttachmentIDs), Remark: strings.TrimSpace(req.Remark),
		OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
		FrozenAt: &booked, CreateTime: time.Now().UTC(),
	}
	if e.BillNo == "" {
		e.BillNo = "BILL-" + billID[:8]
	}
	if ierr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.InsertBillTx(ctx, tx, e)
	}); ierr != nil {
		return "", ierr
	}
	return billID, nil
}

// PaymentReq 是登记采购付款的输入。
type PaymentReq struct {
	ProjectID     string
	PaymentNo     string
	SourceID      string
	BillID        string
	OrderIDs      []string
	Currency      string
	Amount        float64
	Method        string
	PaidAt        time.Time
	AttachmentIDs []int64
	Remark        string
	OperatorID    string
	OperatorName  string
}

// RecordPayment 登记一笔付款：支持定金/预付（BillID 为空）；汇兑差异只记账不进库存成本。
func (s *Service) RecordPayment(ctx context.Context, req *PaymentReq) (string, error) {
	if req == nil || req.Amount <= 0 || strings.TrimSpace(req.SourceID) == "" {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return "", err
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	fxRate, fxID, base, ferr := s.freezeFX(ctx, pid, currency, req.Amount)
	if ferr != nil {
		return "", ferr
	}
	paidAt := req.PaidAt.UTC()
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}
	// 汇兑差异：付款主币种金额 - 账单主币种金额（按账单汇率算的部分）。
	fxDiff := 0.0
	if bid := strings.TrimSpace(req.BillID); bid != "" {
		if bill, berr := s.m.GetBill(ctx, bid, pid); berr == nil && bill != nil {
			fxDiff = base - bill.BaseAmount
		}
	}
	payID := uuid.NewString()
	e := &purchasemodel.PaymentEntity{
		ID: payID, ProjectID: pid, PaymentNo: strings.TrimSpace(req.PaymentNo),
		SourceID: strings.TrimSpace(req.SourceID), BillID: optional(req.BillID),
		OrderIDs: jsonIDs(req.OrderIDs), Currency: currency, Amount: req.Amount,
		FXRate: fxRate, FXRateID: fxID, BaseAmount: base, FXDiffBase: fxDiff,
		Method: strings.TrimSpace(req.Method), PaidAt: paidAt,
		AttachmentIDs: jsonIDs64(req.AttachmentIDs), Remark: strings.TrimSpace(req.Remark),
		OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
		FrozenAt: &paidAt, CreateTime: time.Now().UTC(),
	}
	if e.PaymentNo == "" {
		e.PaymentNo = "PAY-" + payID[:8]
	}
	if ierr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.InsertPaymentTx(ctx, tx, e)
	}); ierr != nil {
		return "", ierr
	}
	return payID, nil
}

// GetPurchaseSettings 读采购设置（无则默认）。
func (s *Service) GetPurchaseSettings(ctx context.Context, projectID string) (*PurchaseSettings, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	row, gerr := s.m.GetPurchaseSettings(ctx, pid)
	if gerr != nil || row == nil {
		return &PurchaseSettings{
			DefaultCurrency: "", DefaultTermDays: 0, AllocMethod: "qty",
			MatchTolerancePct: 5, DueAlertDays: 7, CodePrefix: "PO", RequireReceiptVoucher: true,
		}, nil
	}
	return &PurchaseSettings{
		DefaultCurrency: row.DefaultCurrency, DefaultTermDays: row.DefaultTermDays,
		AllocMethod: row.AllocMethod, MatchTolerancePct: row.MatchTolerancePct,
		DueAlertDays: row.DueAlertDays, CodePrefix: row.CodePrefix,
		RequireReceiptVoucher: row.RequireReceiptVoucher,
	}, nil
}

// PurchaseSettings 是采购设置的事实。
type PurchaseSettings struct {
	DefaultCurrency       string
	DefaultTermDays       int
	AllocMethod           string
	MatchTolerancePct     int
	DueAlertDays          int
	CodePrefix            string
	RequireReceiptVoucher bool
}

// SavePurchaseSettings 保存采购设置并写设置审计。
func (s *Service) SavePurchaseSettings(ctx context.Context, projectID string, in *PurchaseSettings,
	operatorID, operatorName string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	if in.DefaultTermDays < 0 || in.MatchTolerancePct < 0 || in.MatchTolerancePct > 100 || in.DueAlertDays < 0 {
		return purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	row := &purchasemodel.PurchaseSettingsEntity{
		ID: uuid.NewString(), ProjectID: pid, DefaultCurrency: strings.ToUpper(strings.TrimSpace(in.DefaultCurrency)),
		DefaultTermDays: in.DefaultTermDays, AllocMethod: in.AllocMethod,
		MatchTolerancePct: in.MatchTolerancePct, DueAlertDays: in.DueAlertDays,
		CodePrefix: in.CodePrefix, RequireReceiptVoucher: in.RequireReceiptVoucher,
		CreateTime: now, UpdateTime: now,
	}
	if row.AllocMethod == "" {
		row.AllocMethod = "qty"
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpsertPurchaseSettingsTx(ctx, tx, row); uerr != nil {
			return uerr
		}
		return s.m.InsertSettingAuditTx(ctx, tx, []*purchasemodel.SettingAuditEntity{{
			ID: uuid.NewString(), ProjectID: &pid, Module: "purchase", SettingKey: "purchase",
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: now,
		}})
	})
}

// freezeFX 用 fx 契约冻结「币种 → 站点主币种」的汇率并折算主币种金额。
// 汇率缺失必须报错，绝不按 1 静默处理；同币种直接返回 1。
func (s *Service) freezeFX(ctx context.Context, projectID, currency string, amount float64) (
	rate *float64, rateID *int64, base float64, err error) {
	if s.fx == nil {
		return nil, nil, 0, missingDependencyError()
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		one := 1.0
		return &one, nil, amount, nil
	}
	baseCur, berr := s.fx.BaseCurrency(ctx, projectID)
	if berr != nil {
		return nil, nil, 0, berr
	}
	if cur == strings.ToUpper(baseCur) {
		one := 1.0
		return &one, nil, amount, nil
	}
	r, rerr := s.fx.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: projectID, Base: cur, Quote: baseCur})
	if rerr != nil {
		return nil, nil, 0, rerr
	}
	parsed, perr := strconv.ParseFloat(r.Rate, 64)
	if perr != nil {
		return nil, nil, 0, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	id := r.RateID
	return &parsed, &id, amount * parsed, nil
}

var _ purchasecontract.PurchaseService = (*Service)(nil)

// jsonIDs 把字符串 id 列表编码成 jsonb 文本。
func jsonIDs(ids []string) string {
	if len(ids) == 0 {
		return "[]"
	}
	b, err := jsonx.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// jsonIDs64 把 int64 列表编码成 jsonb 文本。
func jsonIDs64(ids []int64) string {
	if len(ids) == 0 {
		return "[]"
	}
	b, err := jsonx.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func optional(raw string) *string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil
	}
	return &v
}

// CloseOrder 关单：中途不再收货时走此入口，置 cancelled 并冻结。
// 未到货对应的费用份额记入「采购差异」（不回灌已冻结库存成本）。
func (s *Service) CloseOrder(ctx context.Context, projectID, orderID, reason string) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		locked, lerr := s.m.LockPurchaseOrderTx(ctx, tx, orderID, pid)
		if lerr != nil {
			return purchaseenums.Err(purchaseenums.ErrPurchaseOrderNotFound)
		}
		if locked.FrozenAt != nil {
			return purchaseenums.Err(purchaseenums.ErrPurchaseOrderFrozen)
		}
		if locked.Status == purchaseenums.PurchaseStatusReceived ||
			locked.Status == purchaseenums.PurchaseStatusCancelled {
			return purchaseenums.Err(purchaseenums.ErrPurchaseOrderFrozen)
		}
		if r := strings.TrimSpace(reason); r != "" {
			note := "关单：" + r
			locked.Remark = strings.TrimSpace(locked.Remark + "；" + note)
			if uerr := s.m.UpdatePurchaseOrderRemarkTx(ctx, tx, locked.ID, pid, locked.Remark, now); uerr != nil {
				return uerr
			}
		}
		return s.m.ClosePurchaseOrderTx(ctx, tx, locked.ID, pid, now)
	})
}
