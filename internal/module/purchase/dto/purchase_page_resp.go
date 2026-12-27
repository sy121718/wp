package purchasedto

import (
	projectcontract "go_wp/internal/module/project/contract"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/pagination"
)

// PurchasesPageResp 是采购单管理整页的渲染数据。
type PurchasesPageResp struct {
	Title           string `view:"title"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Sources         []SourceOptionViewResp
	InternalSources []SourceOptionViewResp
	Warehouses      []WarehouseOptionViewResp
	VariantOptions  []VariantOptionViewResp
	Orders          []*PurchaseOrderResp
	FilterStatus    string
	FilterStatuses  []string
	FilterSource    string
	FilterSources   []string
	FilterKeyword   string

	Pagination pagination.Page

	DraftLines []DraftLineViewResp

	StatusOptions []OptionResp

	ReceiptRequestID    string `view:"ReceiptRequestID"`
	ProductionRequestID string `view:"ProductionRequestID"`

	ListQuery string

	// MineOnly 为真时按「分配给我」取词；BasePath 是筛选/重置的规范路径。
	MineOnly bool
	BasePath string
}

// PurchaseCreatePageResp 是采购单新建页的渲染数据。
type PurchaseCreatePageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Sources         []SourceOptionViewResp
	Warehouses      []WarehouseOptionViewResp
	VariantOptions  []VariantOptionViewResp
	DraftLines      []DraftLineViewResp

	ListQuery  string
	CancelHref string
}

// PurchaseDetailPageResp 是采购单详情页的渲染数据：只读事实 + 按状态可用的动作。
type PurchaseDetailPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Order    PurchaseOrderViewResp
	HasOrder bool

	CanPlace     bool
	CanReceipt   bool
	CanFinish    bool
	CanCancel    bool
	CanException bool
	CanResume    bool

	// Match 是三单对照（订购 / 到货 / 账单）；未取到时为 nil。
	Match *ThreeWayMatchView

	// Receipts 是本单已登记的收货明细行（含关联入库批次）。
	Receipts []OrderReceiptItemView

	// Bills 与 Payments 是关联本采购单的账单与付款明细。
	Bills    []OrderBillView
	Payments []OrderPaymentView

	// Returns 是本单的退货单（「附件与退货」页签）。
	Returns []OrderReturnView
	// Attachments 是本单已挂的凭证附件 id（展示数量与逐条链接）。
	Attachments []string

	// Frozen 为真时单据已完结冻结，只允许走更正。
	Frozen bool
	// CorrectionFields 是当前可更正的字段（白名单内、带现值），冻结态才下发。
	CorrectionFields []CorrectionFieldView
	// Versions 是更正版本历史。
	Versions []CorrectionVersionView

	ListQuery string
}

// OrderReceiptItemView 是采购单详情页展示的一条收货明细（含入库批次信息）。
type OrderReceiptItemView struct {
	ID            string
	ReceiptCode   string
	WarehouseName string
	SKUCode       string
	Quantity      int
	UnitPrice     string
	BaseUnitCost  string
	BatchID       string
	BatchNo       string
	ReceivedAt    string
}

// CorrectionFieldView 是更正抽屉里的一个可改字段。
type CorrectionFieldView struct {
	Key   string
	Label string
	Value string
}

// CorrectionVersionView 是一条更正历史。
type CorrectionVersionView struct {
	Version      int
	CreateTime   string
	OperatorName string
	Reason       string
	Diff         string
}

// OrderBillView 是采购单详情页展示的一条关联账单。
type OrderBillView struct {
	BillNo     string
	Currency   string
	Amount     string
	BaseAmount string
	BookedAt   string
	DueAt      string
	Remark     string
}

// OrderPaymentView 是采购单详情页展示的一条关联付款。
type OrderPaymentView struct {
	PaymentNo  string
	Method     string
	Currency   string
	Amount     string
	BaseAmount string
	PaidAt     string
	Remark     string
}

// OrderFinancePanelResp 是采购单「账单与付款」按需片段数据。
type OrderFinancePanelResp struct {
	SelectedProject string
	OrderID         string
	SourceID        string
	Bills           []OrderBillView
	Payments        []OrderPaymentView
}

// OrderReturnsPanelResp 包含采购单退货记录和关联凭证的去重数量。
type OrderReturnsPanelResp struct {
	SelectedProject string
	OrderID         string
	Returns         []OrderReturnView
	AttachmentCount int
}

// ApplyCapabilities 按单据状态填充可用动作。
// 收齐或关单后单据已冻结，只允许走更正，因此除 resume 外的动作一律不可用。
func (d *PurchaseDetailPageResp) ApplyCapabilities(status string) {
	d.CanPlace = status == purchaseenums.PurchaseStatusDraft
	d.CanReceipt = purchaseenums.IsReceivableStatus(status)
	d.CanFinish = status == purchaseenums.PurchaseStatusPartial
	d.CanCancel = status == purchaseenums.PurchaseStatusDraft ||
		status == purchaseenums.PurchaseStatusOrdered ||
		status == purchaseenums.PurchaseStatusPartial ||
		status == purchaseenums.PurchaseStatusException
	d.CanException = status == purchaseenums.PurchaseStatusOrdered ||
		status == purchaseenums.PurchaseStatusPartial
	d.CanResume = status == purchaseenums.PurchaseStatusException
}

// PurchaseReceiptPageResp 是采购单登记入库页的渲染数据。
type PurchaseReceiptPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	Order    PurchaseOrderViewResp
	HasOrder bool

	RequestID string
	ListQuery string

	// Warehouses 是收货落仓候选：换仓收货时从这里选。
	Warehouses []ReceiptWarehouseOption
}

// ReceiptWarehouseOption 是收货仓下拉项。
type ReceiptWarehouseOption struct {
	ID        string
	Code      string
	Name      string
	IsDefault bool
}

// PurchaseProductionPageResp 是生产入库页的渲染数据。
type PurchaseProductionPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	InternalSources []SourceOptionViewResp
	Warehouses      []WarehouseOptionViewResp
	VariantOptions  []VariantOptionViewResp

	RequestID  string
	ListQuery  string
	CancelHref string
}

// SourceFormPageResp 是货源新建 / 编辑页的渲染数据。
type SourceFormPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string

	IsEdit bool
	ID     string
	Row    SourceRowResp
	HasRow bool

	TypeOptions    []OptionResp
	RelatedOptions []OptionResp
	StatusOptions  []OptionResp

	ListQuery  string
	CancelHref string
}

// SourcesPageResp 是采购来源管理整页的渲染数据。
type SourcesPageResp struct {
	Title           string `view:"title"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Sources         []SourceRowResp
	HasSummary      bool
	Summary         SourceSummaryView
	FilterType      string
	FilterRelated   string
	FilterStatus    string
	FilterKeyword   string

	Pagination pagination.Page

	TypeOptions    []OptionResp
	StatusOptions  []OptionResp
	RelatedOptions []OptionResp

	FilterStatusAll string

	ListQuery string
}

// ThreeWayMatchView 是三单对照的页面视图。
type ThreeWayMatchView struct {
	OrderedQty    int
	ReceivedQty   int
	BilledQty     int
	OverTolerance bool
}

// PurchaseReturnRow 是退货抽屉里可退的一行（带原收货成本、已收数量及原收货批次线索）。
type PurchaseReturnRow struct {
	ReturnableQty int
	SKUCode       string
	ReceivedQty   int
	BaseUnitCost  string
	ReceiptItemID string
	SourceBatchID string
	SourceBatchNo string
}

// PurchaseReturnPageResp 是采购退货抽屉的渲染数据。
type PurchaseReturnPageResp struct {
	Warehouses      []ReceiptWarehouseOption
	SelectedProject string
	OrderID         string
	WarehouseID     string
	Rows            []PurchaseReturnRow
}

// OrderReturnView 是采购单的一行退货记录。
type OrderReturnView struct {
	ID            string
	ReturnNo      string
	WarehouseID   string
	WarehouseName string
	Currency      string
	BaseCurrency  string
	BaseTotal     float64
	Reason        string
	OperatorName  string
	CreateTime    string
}

// PurchaseReturnDetailResp 是采购退货只读详情抽屉的渲染数据。
type PurchaseReturnDetailResp struct {
	ID            string
	ReturnNo      string
	OrderID       string
	OrderCode     string
	SourceName    string
	WarehouseID   string
	WarehouseName string
	Currency      string
	BaseCurrency  string
	OrigTotal     string
	HasOrigTotal  bool
	BaseTotal     string
	FXRate        string
	Reason        string
	OperatorName  string
	CreateTime    string
	Attachments   []ReturnAttachmentView
	Items         []PurchaseReturnDetailItemView
}

// ReturnAttachmentView 是退货单关联的一条凭证附件。
type ReturnAttachmentView struct {
	ID       int64
	FileName string
	URL      string
	IsImage  bool
}

// PurchaseReturnDetailItemView 是退货单详情的一行明细。
type PurchaseReturnDetailItemView struct {
	ID            string
	SKUCode       string
	Quantity      int
	ReceiptItemID string
	SourceBatchID string
	SourceBatchNo string
	UnitCost      string
	BaseAmount    string
}

// FinanceDrawerPageResp 是记账单 / 登记付款抽屉的渲染数据。
type FinanceDrawerPageResp struct {
	SelectedProject string
	SourceID        string
	SourceName      string
	OrderID         string
	BillID          string
	// Bills 是该供应商（或该采购单）当前的未结账单，付款抽屉据此下拉选择。
	Bills      []FinanceBillOption
	Currencies []FinanceValueOption
	Methods    []FinanceValueOption
}

// FinanceBillOption 是未结账单下拉项，未结金额使用账单原币。
type FinanceBillOption struct {
	Value        string
	BillNo       string
	Currency     string
	UnpaidAmount float64
}

// FinanceValueOption 是币种 / 支付方式下拉项；标签由模板按请求语言取词或直接显示值。
type FinanceValueOption struct {
	Value string
}

// PurchaseSettingsPageResp 是采购设置页的渲染数据。
type PurchaseSettingsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Settings        any
}
