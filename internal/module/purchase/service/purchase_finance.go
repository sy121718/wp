package purchaseservice

import (
	"context"
	"errors"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	fxcontract "go_wp/internal/module/fx/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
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
	if req == nil || !validPaymentAmount(req.Amount) || strings.TrimSpace(req.SourceID) == "" {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return "", err
	}
	sourceID := strings.TrimSpace(req.SourceID)
	if _, serr := s.m.GetSource(ctx, sourceID, pid); serr != nil {
		return "", mapSourceNotFound(serr)
	}
	orderIDs, firstOrder, oerr := s.validateFinanceOrderIDs(ctx, pid, req.OrderIDs)
	if oerr != nil {
		return "", oerr
	}
	attIDs, aerr := s.resolveReceiptAttachments(ctx, req.AttachmentIDs)
	if aerr != nil {
		return "", aerr
	}
	settings, err := s.purchaseSettingsOf(ctx, pid)
	if err != nil {
		return "", err
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(settings.DefaultCurrency))
	}
	if currency == "" {
		currency = s.defaultBaseCurrency(ctx, pid)
	}
	fxRate, fxID, base, ferr := s.freezeFX(ctx, pid, currency, req.Amount)
	if ferr != nil {
		return "", ferr
	}
	booked := req.BookedAt.UTC()
	if booked.IsZero() {
		booked = time.Now().UTC()
	}
	// 关联采购单时优先使用建单固化的账期快照，避免修改全局设置回溯历史单据。
	termDays := settings.DefaultTermDays
	if firstOrder != nil {
		termDays = firstOrder.PaymentTermDaysSnapshot
	}
	due := booked.AddDate(0, 0, termDays)
	billID := uuid.NewString()
	e := &purchasemodel.BillEntity{
		ID: billID, ProjectID: pid, BillNo: strings.TrimSpace(req.BillNo),
		SourceID: sourceID, Currency: currency,
		Amount: req.Amount, FXRate: fxRate, FXRateID: fxID, BaseAmount: base,
		BookedAt: booked, DueAt: &due, OrderIDs: jsonIDs(orderIDs),
		AttachmentIDs: jsonIDs64(attIDs), Remark: strings.TrimSpace(req.Remark),
		OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
		FrozenAt: &booked, CreateTime: time.Now().UTC(),
	}
	if e.BillNo == "" {
		e.BillNo = "BILL-" + billID[:8]
	}
	if ierr := s.m.ProjectTransaction(ctx, pid, func(tx *gorm.DB) error {
		return s.m.InsertBillTx(ctx, tx, e)
	}); ierr != nil {
		return "", ierr
	}
	return billID, nil
}

// PaymentReq 是登记采购付款的输入。
type PaymentReq struct {
	ProjectID string
	PaymentNo string
	SourceID  string
	BillID    string
	// BillAppliedAmount 是跨币种付款实际核销的账单原币金额。
	BillAppliedAmount float64
	OrderIDs          []string
	Currency          string
	Amount            float64
	Method            string
	PaidAt            time.Time
	AttachmentIDs     []int64
	Remark            string
	OperatorID        string
	OperatorName      string
}

// RecordPayment 登记一笔付款：支持定金/预付（BillID 为空）；汇兑差异只记账不进库存成本。
func (s *Service) RecordPayment(ctx context.Context, req *PaymentReq) (string, error) {
	if req == nil || !validPaymentAmount(req.Amount) || strings.TrimSpace(req.SourceID) == "" {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return "", err
	}
	sourceID := strings.TrimSpace(req.SourceID)
	if _, serr := s.m.GetSource(ctx, sourceID, pid); serr != nil {
		return "", mapSourceNotFound(serr)
	}
	orderIDs, _, oerr := s.validateFinanceOrderIDs(ctx, pid, req.OrderIDs)
	if oerr != nil {
		return "", oerr
	}
	attIDs, aerr := s.resolveReceiptAttachments(ctx, req.AttachmentIDs)
	if aerr != nil {
		return "", aerr
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	billID := strings.TrimSpace(req.BillID)
	if billID == "" && req.BillAppliedAmount != 0 {
		return "", purchaseenums.Err(purchaseenums.ErrPayApplyInvalid)
	}
	if billID != "" {
		parsed, err := uuid.Parse(billID)
		if err != nil {
			return "", purchaseenums.Err(purchaseenums.ErrPayBillInvalid)
		}
		billID = parsed.String()
		// 只在付款没有指定币种时预读冻结账单；汇率查询不占用账单锁。
		if currency == "" {
			bill, err := s.m.GetBill(ctx, billID, pid)
			if err != nil {
				return "", paymentBillError(err)
			}
			currency = bill.Currency
		}
	} else if currency == "" {
		currency = s.defaultBaseCurrency(ctx, pid)
	}
	fxRate, fxID, base, ferr := s.freezeFX(ctx, pid, currency, req.Amount)
	if ferr != nil {
		return "", ferr
	}
	paidAt := req.PaidAt.UTC()
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}
	// 按冻结汇率的八位精度换算实付分位，避免浮点乘法把半分进位算错。
	const rateScale = 100_000_000
	if !(base >= 0 && base < maxPaymentCents/100.0+1 && *fxRate > 0 && *fxRate < 1e10) {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	baseCents := roundedRatio(amountCents(req.Amount), int64(math.Round(*fxRate*rateScale)), rateScale)
	if baseCents > maxPaymentCents {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	payID := uuid.NewString()
	e := &purchasemodel.PaymentEntity{
		ID: payID, ProjectID: pid, PaymentNo: strings.TrimSpace(req.PaymentNo),
		SourceID: sourceID, BillID: optional(billID),
		OrderIDs: jsonIDs(orderIDs), Currency: currency, Amount: req.Amount,
		FXRate: fxRate, FXRateID: fxID, BaseAmount: float64(baseCents) / 100,
		Method: strings.TrimSpace(req.Method), PaidAt: paidAt,
		AttachmentIDs: jsonIDs64(attIDs), Remark: strings.TrimSpace(req.Remark),
		OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
		FrozenAt: &paidAt, CreateTime: time.Now().UTC(),
	}
	if e.PaymentNo == "" {
		e.PaymentNo = "PAY-" + payID[:8]
	}
	if err := s.m.ProjectTransaction(ctx, pid, func(tx *gorm.DB) error {
		if billID != "" {
			if err := s.applyPaymentToBillTx(ctx, tx, e, req.BillAppliedAmount); err != nil {
				return err
			}
		}
		return s.m.InsertPaymentTx(ctx, tx, e)
	}); err != nil {
		return "", err
	}
	return payID, nil
}

func (s *Service) applyPaymentToBillTx(ctx context.Context, tx *gorm.DB, payment *purchasemodel.PaymentEntity, applied float64) error {
	billID, pid := *payment.BillID, payment.ProjectID
	if err := s.m.LockBillTx(ctx, tx, pid, billID); err != nil {
		return paymentBillError(err)
	}
	bill, err := s.m.BillWithAppliedPaymentsTx(ctx, tx, pid, billID)
	if err != nil {
		return err
	}
	if bill.SourceID != payment.SourceID {
		return purchaseenums.Err(purchaseenums.ErrPayBillInvalid)
	}
	if payment.Currency == bill.Currency {
		if applied != 0 {
			return purchaseenums.Err(purchaseenums.ErrPayApplyInvalid)
		}
		applied = payment.Amount
	} else if !validPaymentAmount(applied) {
		return purchaseenums.Err(purchaseenums.ErrPayApplyInvalid)
	}
	before := amountCents(bill.PaidAmount)
	after := before + amountCents(applied)
	if after > amountCents(bill.Amount) {
		return purchaseenums.Err(purchaseenums.ErrPayApplyOver)
	}
	// 目标累计本金减已入账本金，尾差由后续付款吸收；冲销后也以实际账面数为准。
	principal := billPrincipalCents(bill.BillEntity, after) - appliedBookCents(*bill)
	payment.BillAppliedAmount = &applied
	payment.FXDiffBase = float64(amountCents(payment.BaseAmount)-principal) / 100
	return nil
}

func paymentBillError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return purchaseenums.Err(purchaseenums.ErrPayBillInvalid)
	}
	return err
}

const maxPaymentCents = 99_999_999_999_999 // numeric(14,2)

func amountCents(amount float64) int64 {
	cents, ok := money.YuanFloatToCentsChecked(amount)
	if !ok {
		return 0
	}
	return cents
}

func validPaymentAmount(amount float64) bool {
	cents, ok := money.YuanFloatToCentsChecked(amount)
	return ok && amount > 0 && cents <= maxPaymentCents && float64(cents)/100 == amount
}

func appliedBookCents(bill purchasemodel.UnpaidBillRow) int64 {
	return amountCents(bill.PaidBookBase) + billPrincipalCents(bill.BillEntity, amountCents(bill.LegacyPaidAmount))
}

func billPrincipalCents(bill purchasemodel.BillEntity, appliedCents int64) int64 {
	return roundedRatio(appliedCents, amountCents(bill.BaseAmount), amountCents(bill.Amount))
}

// roundedRatio 按精确整数比例四舍五入，避免半分偏移和大金额相乘溢出。
func roundedRatio(value, multiplier, divisor int64) int64 {
	if divisor <= 0 {
		return 0
	}
	var scaled big.Int
	scaled.Mul(big.NewInt(value), big.NewInt(multiplier))
	sign := scaled.Sign()
	scaled.Abs(&scaled)
	scaled.Add(&scaled, big.NewInt(divisor/2))
	scaled.Quo(&scaled, big.NewInt(divisor))
	if !scaled.IsInt64() {
		if sign < 0 {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	if sign < 0 {
		return -scaled.Int64()
	}
	return scaled.Int64()
}

// GetPurchaseSettings 读采购设置（无则默认）。
func (s *Service) GetPurchaseSettings(ctx context.Context, projectID string) (*PurchaseSettings, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return s.purchaseSettingsOf(ctx, pid)
}

func (s *Service) purchaseSettingsOf(ctx context.Context, projectID string) (*PurchaseSettings, error) {
	row, err := s.m.GetPurchaseSettings(ctx, projectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &PurchaseSettings{
			DefaultCurrency: "", DefaultTermDays: 0, AllocMethod: "qty",
			MatchTolerancePct: 5, DueAlertDays: 7, CodePrefix: "PO", RequireReceiptVoucher: true,
		}, nil
	}
	if err != nil {
		return nil, err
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
	rat, ok := new(big.Rat).SetString(strings.TrimSpace(r.Rate))
	if !ok || rat.Sign() <= 0 {
		return nil, nil, 0, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	parsed, _ := rat.Float64()
	// 精确十进制：amountCents(amount) * rat 四舍五入到分，避免浮点中转丢精度。
	baseRat := new(big.Rat).Mul(big.NewRat(amountCents(amount), 1), rat)
	half := big.NewRat(1, 2)
	if baseRat.Sign() < 0 {
		baseRat.Sub(baseRat, half)
	} else {
		baseRat.Add(baseRat, half)
	}
	baseCents := new(big.Int).Quo(baseRat.Num(), baseRat.Denom())
	if !baseCents.IsInt64() {
		return nil, nil, 0, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	id := r.RateID
	return &parsed, &id, float64(baseCents.Int64()) / 100, nil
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

// validateFinanceOrderIDs 归一去重并批量校验关联采购单属于当前工程，返回首张订单供账期快照读取。
func (s *Service) validateFinanceOrderIDs(ctx context.Context, projectID string, raw []string) (
	[]string, *purchasemodel.PurchaseOrderEntity, error) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, id := range raw {
		oid := strings.TrimSpace(id)
		if oid == "" {
			continue
		}
		if _, dup := seen[oid]; dup {
			continue
		}
		seen[oid] = struct{}{}
		out = append(out, oid)
	}
	if len(out) == 0 {
		return nil, nil, nil
	}
	orders, err := s.m.ListPurchaseOrdersByIDs(ctx, out, projectID)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]*purchasemodel.PurchaseOrderEntity, len(orders))
	for _, o := range orders {
		if o != nil {
			byID[o.ID] = o
		}
	}
	var first *purchasemodel.PurchaseOrderEntity
	for i, oid := range out {
		order, ok := byID[oid]
		if !ok {
			return nil, nil, mapPurchaseOrderNotFound(gorm.ErrRecordNotFound)
		}
		out[i] = order.ID
		if first == nil {
			first = order
		}
	}
	return out, first, nil
}

// defaultBaseCurrency 读取工程主币种，未配置 FX 端口或为空时回退到 CNY。
func (s *Service) defaultBaseCurrency(ctx context.Context, projectID string) string {
	if s.fx != nil {
		if base, err := s.fx.BaseCurrency(ctx, projectID); err == nil {
			if cur := strings.ToUpper(strings.TrimSpace(base)); cur != "" {
				return cur
			}
		}
	}
	return "CNY"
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
