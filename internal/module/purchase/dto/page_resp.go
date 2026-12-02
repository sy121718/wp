package purchasedto

import (
	"strconv"

	"github.com/google/uuid"

	"go_wp/pkg/utils"
)

// OptionResp 是纯选项事实：只保值和顺序。
// 显示标签由模板按请求语言取词，不在 DTO 里预先翻译。
// OptionResp 是纯选项事实：只保值，保持后端枚举顺序。
// 显示标签（含词条 key 与兜底）是固定 UI 映射，写在模板里，按请求语言取词。
type OptionResp struct {
	Value string
}

type ProjectOptionResp struct {
	ID   string
	Name string
}

type SourceRowResp struct {
	ID   string
	Code string
	Name string
	Type string

	RelatedParty bool
	Status       string

	SettlePrice     string
	HasSettlePrice  bool
	Config          string
	Sort            int
	UpdatedAt       string
	PaymentTermDays int
	DefaultCurrency string
	ContactName     string
	ContactPhone    string
}

type SourceSummaryView struct {
	Total        int64
	Internal     int64
	External     int64
	RelatedParty int64
	Unrelated    int64
	SettlePriced int64
	Groups       []SourceSummaryGroupView
}

type SourceSummaryGroupView struct {
	Type         string
	RelatedParty bool
	Count        int64
}

type PurchaseOrderViewResp struct {
	ID   string
	Code string

	SourceID      string
	SourceName    string
	SourceType    string
	WarehouseName string
	Status        string

	OrderedAt  utils.JSONTime
	ExpectedAt *utils.JSONTime
	Remark     string
	OperatorID string

	TotalQuantity       int
	ReceivedQuantity    int
	OutstandingQuantity int
	ProgressPercent     int

	OutstandingTone string

	ProgressLabel string
	Lines         []PurchaseOrderLineViewResp

	// 整单额外费用（已格式化）：详情页展示，收货时按整单件数摊进单位到岸成本。
	ShippingFeeText string
	TaxFeeText      string
	OtherFeeText    string
	HasFees         bool

	RequestID string
}

type PurchaseOrderLineViewResp struct {
	ID        string
	SKUCode   string
	VariantID string

	Quantity            int
	ReceivedQuantity    int
	OutstandingQuantity int
	UnitPrice           string
	Remark              string

	Open bool

	OutstandingTone string
}

// SourceOptionViewResp 只交货源事实；选项文案由模板按请求语言组合。
type SourceOptionViewResp struct {
	ID   string
	Code string
	Name string
	Type string
}

// WarehouseOptionViewResp 只交仓库事实；「默认仓」等文案由模板取词。
type WarehouseOptionViewResp struct {
	ID        string
	Name      string
	Code      string
	IsDefault bool
}

// VariantOptionViewResp 只交变体事实；成本说明等文案由模板取词。
type VariantOptionViewResp struct {
	VariantID string
	ProductID string
	SKUCode   string
	BareSKU   string
	Label     string
	Cost      string
}

type DraftLineViewResp struct {
	Index     int
	SKU       string
	// PrefillSKU / PrefillQty 非空时模板把首行下拉与数量预填（从预警「去采购」带入）。
	PrefillSKU string
	PrefillQty string
	Quantity  string
	UnitPrice string
}

// BuildOrderView 把订单响应映射成渲染视图（纯格式转换，不含业务规则）。
func BuildOrderView(o *PurchaseOrderResp) PurchaseOrderViewResp {
	lines := make([]PurchaseOrderLineViewResp, 0, len(o.Lines))
	for _, l := range o.Lines {
		lines = append(lines, PurchaseOrderLineViewResp{
			ID: l.ID, SKUCode: l.SKUCode,
			Quantity: l.Quantity, ReceivedQuantity: l.ReceivedQuantity,
			OutstandingQuantity: l.OutstandingQuantity,
			UnitPrice:           FormatMoney(l.UnitPrice),
			Remark:              l.Remark,
			Open:                l.OutstandingQuantity > 0,
			OutstandingTone:     OutstandingTone(l.OutstandingQuantity),
		})
	}
	return PurchaseOrderViewResp{
		ID: o.ID, Code: o.Code,
		SourceID: o.SourceID, SourceName: o.SourceName, SourceType: o.SourceType,
		WarehouseName: o.WarehouseName,
		Status:        o.Status,
		OrderedAt:     o.OrderedAt, ExpectedAt: o.ExpectedAt,
		Remark: o.Remark, OperatorID: o.OperatorID,
		TotalQuantity: o.TotalQuantity, ReceivedQuantity: o.ReceivedQuantity,
		OutstandingQuantity: o.OutstandingQuantity, ProgressPercent: o.ProgressPercent,
		OutstandingTone: OutstandingTone(o.OutstandingQuantity),

		ProgressLabel:   FormatInt(o.ProgressPercent) + "%",
		Lines:           lines,
		ShippingFeeText: FormatMoney(o.ShippingFee),
		TaxFeeText:      FormatMoney(o.TaxFee),
		OtherFeeText:    FormatMoney(o.OtherFee),
		HasFees:         o.ShippingFee > 0 || o.TaxFee > 0 || o.OtherFee > 0,
		RequestID:       NewRequestID(),
	}
}

// OutstandingTone 是未收数量的显示分档（纯展示）。
func OutstandingTone(outstanding int) string {
	if outstanding > 0 {
		return "warn"
	}
	return "ok"
}

// FormatMoney 是金额的定点两位显示（纯展示，不做运算）。
func FormatMoney(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// FormatInt 是整数的十进制显示。
func FormatInt(v int) string { return strconv.Itoa(v) }

// NewRequestID 生成幂等请求号（给收货等写操作的前端表单用）。
func NewRequestID() string { return uuid.NewString() }

// PrefillDraftLines 生成新建页的草稿行：从库存预警「去采购」带入首行的 SKU 与建议数量。
// 空 sku 时只是空行（保持原有空白表单行为）。
func PrefillDraftLines(sku, qty string) []DraftLineViewResp {
	const rows = 3
	out := make([]DraftLineViewResp, 0, rows)
	for i := 0; i < rows; i++ {
		row := DraftLineViewResp{Index: i}
		if i == 0 {
			row.PrefillSKU, row.PrefillQty = sku, qty
		}
		out = append(out, row)
	}
	return out
}
