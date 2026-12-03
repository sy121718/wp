package orderdto

import (
	"strings"
	"time"
)

// PackagePlanLine 是分包方案里某包裹的订单行 × 件数。
type PackagePlanLine struct {
	OrderItemID uint64 `json:"orderItemId" form:"orderItemId"`
	Quantity    int    `json:"quantity" form:"quantity"`
}

// PackagePlanReq 是运营分包推单的一个包裹。
type PackagePlanReq struct {
	PackageNo int               `json:"packageNo" form:"packageNo"`
	Lines     []PackagePlanLine `json:"lines" form:"-"`
}

// DispatchPackagesReq 是运营分包推单：按包裹拆分发件，订单转 ready_to_ship（不扣库存）。
type DispatchPackagesReq struct {
	ProjectID string           `form:"projectId"`
	OrderID   uint64           `form:"orderId" binding:"required"`
	Remark    string           `form:"remark"`
	Packages  []PackagePlanReq `json:"packages" form:"-"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// DispatchPackagesForm 是分包推单抽屉表单（每行订单项：包裹序号 + 本包件数）。
type DispatchPackagesForm struct {
	ProjectID    string   `form:"projectId"`
	OrderID      uint64   `form:"orderId" binding:"required"`
	LineItemID   []string `form:"lineItemId"`
	LinePackage  []string `form:"linePackage"`
	LineQuantity []string `form:"lineQuantity"`
}

// DispatchPackagesResp 是分包推单回执。
type DispatchPackagesResp struct {
	OrderID      uint64
	Status       string
	PackageCount int
}

// ReshipReq 是补发：按订单行指定件数生成补发出库单，订单转 reshipping。
type ReshipReq struct {
	ProjectID string            `form:"projectId"`
	OrderID   uint64            `form:"orderId" binding:"required"`
	Remark    string            `form:"remark"`
	Lines     []PackagePlanLine `json:"lines" form:"-"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// ReplaceItemForm 是凭证换品抽屉表单（单行：旧订单行 + 新 SKU + 数量 + 凭证）。
type ReplaceItemForm struct {
	ProjectID    string   `form:"projectId"`
	OrderID      uint64   `form:"orderId" binding:"required"`
	OrderItemID  uint64   `form:"orderItemId" binding:"required"`
	NewProductID string   `form:"newProductId"`
	NewVariantID string   `form:"newVariantId"`
	NewSKUCode   string   `form:"newSkuCode" binding:"required"`
	Quantity     int      `form:"quantity"`
	Reason       string   `form:"reason" binding:"required"`
	VoucherIDs   []string `form:"attachmentIds"`
}

// ToReq 把表单转成换品请求。
func (f *ReplaceItemForm) ToReq() *ReplaceItemReq {
	if f == nil {
		return nil
	}
	out := &ReplaceItemReq{
		ProjectID: f.ProjectID, OrderID: f.OrderID, OrderItemID: f.OrderItemID,
		NewProductID: strings.TrimSpace(f.NewProductID), NewVariantID: strings.TrimSpace(f.NewVariantID),
		NewSKUCode: strings.TrimSpace(f.NewSKUCode), Quantity: f.Quantity, Reason: strings.TrimSpace(f.Reason),
	}
	for _, raw := range f.VoucherIDs {
		if id := atoiU64(raw); id > 0 {
			out.AttachmentIDs = append(out.AttachmentIDs, int64(id))
		}
	}
	return out
}

// ReshipForm 是补发抽屉表单（每行订单项 + 本包件数）。
type ReshipForm struct {
	ProjectID    string   `form:"projectId"`
	OrderID      uint64   `form:"orderId" binding:"required"`
	Remark       string   `form:"remark"`
	LineItemID   []string `form:"lineItemId"`
	LineQuantity []string `form:"lineQuantity"`
}

// ToReq 把平行数组按订单行归并成补发请求。
func (f *ReshipForm) ToReq() *ReshipReq {
	if f == nil {
		return nil
	}
	out := &ReshipReq{ProjectID: f.ProjectID, OrderID: f.OrderID, Remark: strings.TrimSpace(f.Remark)}
	for i, raw := range f.LineItemID {
		id := atoiU64(raw)
		qty := atoiInt(strAt(f.LineQuantity, i))
		if id == 0 || qty <= 0 {
			continue
		}
		out.Lines = append(out.Lines, PackagePlanLine{OrderItemID: id, Quantity: qty})
	}
	if len(out.Lines) == 0 {
		return nil
	}
	return out
}

// RefundNoReturnReq 是退款不退货：金额 + 必填原因。
type RefundNoReturnReq struct {
	ProjectID string  `form:"projectId"`
	OrderID   uint64  `form:"orderId" binding:"required"`
	Amount    float64 `form:"amount"`
	Reason    string  `form:"reason" binding:"required"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// ReplaceItemReq 是凭证换品：释放旧预占、预占新品、保留原购记录。
type ReplaceItemReq struct {
	ProjectID     string  `form:"projectId"`
	OrderID       uint64  `form:"orderId" binding:"required"`
	OrderItemID   uint64  `form:"orderItemId" binding:"required"`
	NewProductID  string  `form:"newProductId"`
	NewVariantID  string  `form:"newVariantId"`
	NewSKUCode    string  `form:"newSkuCode"`
	Quantity      int     `form:"quantity"`
	Reason        string  `form:"reason" binding:"required"`
	AttachmentIDs []int64 `form:"attachmentIds"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// FinishOrderReq 是人工完结：前置全包裹已发、无进行中售后；计算利润并冻结。
type FinishOrderReq struct {
	AutoFinishAt *time.Time `form:"-" json:"-"`
	ProjectID    string     `form:"projectId"`
	OrderID      uint64     `form:"orderId" binding:"required"`
	Remark       string     `form:"remark"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// PostAdjustmentReq 是完结后调整单：晚到退款/费用按独立日期记账，不改原订单利润。
type PostAdjustmentReq struct {
	ProjectID     string  `form:"projectId"`
	OrderID       uint64  `form:"orderId" binding:"required"`
	Kind          string  `form:"kind" binding:"required"`
	Currency      string  `form:"currency"`
	Amount        float64 `form:"amount"`
	Reason        string  `form:"reason" binding:"required"`
	AdjustDay     string  `form:"adjustDay"`
	AttachmentIDs []int64 `form:"attachmentIds"`

	OperatorID   uint64 `form:"-" json:"-"`
	OperatorName string `form:"-" json:"-"`
}

// OrderSettingsReq 是订单设置的业务对象（设置页读写共用一个形状）。
type OrderSettingsReq struct {
	UnpaidCancelMinutes int
	PendingRemindDays   int
	ReturnWindowDays    int
	OrderNoPrefix       string
	AutoFinishEnabled   bool
	AutoFinishDays      int
}

// ToReq 把平行数组按包裹序号归并成请求。
func (f *DispatchPackagesForm) ToReq() *DispatchPackagesReq {
	type key struct{ pkg int }
	byPkg := map[int][]PackagePlanLine{}
	order := []int{}
	for i, itemID := range f.LineItemID {
		id := atoiU64(itemID)
		if id == 0 {
			continue
		}
		qty := atoiInt(strAt(f.LineQuantity, i))
		if qty <= 0 {
			continue
		}
		pkg := atoiInt(strAt(f.LinePackage, i))
		if pkg <= 0 {
			pkg = 1
		}
		if _, ok := byPkg[pkg]; !ok {
			order = append(order, pkg)
		}
		byPkg[pkg] = append(byPkg[pkg], PackagePlanLine{OrderItemID: id, Quantity: qty})
	}
	packages := make([]PackagePlanReq, 0, len(order))
	for _, pkg := range order {
		packages = append(packages, PackagePlanReq{PackageNo: pkg, Lines: byPkg[pkg]})
	}
	return &DispatchPackagesReq{ProjectID: f.ProjectID, OrderID: f.OrderID, Packages: packages}
}

func strAt(arr []string, i int) string {
	if i < len(arr) {
		return arr[i]
	}
	return ""
}

func atoiInt(raw string) int {
	n := 0
	for _, r := range strings.TrimSpace(raw) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func atoiU64(raw string) uint64 {
	var n uint64
	for _, r := range strings.TrimSpace(raw) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + uint64(r-'0')
	}
	return n
}
