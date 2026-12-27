package orderdto

import productcontract "go_wp/internal/module/product/contract"

const (
	// OrderImportModeSelf 表示后台 Excel 批量导入自建订单。
	OrderImportModeSelf = "self"
	// OrderImportModeDropship 表示后台 Excel 批量导入一件代发订单。
	OrderImportModeDropship = "dropship"
)

// OrderImportFormQuery 是打开导入抽屉的查询参数。
type OrderImportFormQuery struct {
	Project string `form:"project"`
}

// OrderImportPreviewQuery 是从媒体库选择表格附件解析预览的查询参数。
type OrderImportPreviewQuery struct {
	ProjectID    string  `form:"projectId"`
	OrderMode    string  `form:"orderMode"`
	AttachmentID []int64 `form:"attachmentId" binding:"required"`
}

// FirstAttachmentID 取请求里的第一个有效附件 id；没有则返回 0。
func (q *OrderImportPreviewQuery) FirstAttachmentID() int64 {
	for _, id := range q.AttachmentID {
		if id > 0 {
			return id
		}
	}
	return 0
}

// OrderImportCommitReq 是预览确认后整批建单的 JSON 提交入参。
type OrderImportCommitReq struct {
	ProjectID       string                   `json:"projectId"`
	OrderMode       string                   `json:"orderMode"`
	AllowUnreserved bool                     `json:"allowUnreserved"`
	Orders          []OrderImportCommitOrder `json:"orders"`

	IPAddress string `json:"-"`
	UserAgent string `json:"-"`
	CreateBy  uint64 `json:"-"`
}

// OrderImportCommitOrder 是整批导入中的一张确认订单。
type OrderImportCommitOrder struct {
	SheetName     string                  `json:"sheetName"`
	CustomerName  string                  `json:"customerName"`
	CustomerEmail string                  `json:"customerEmail"`
	CustomerPhone string                  `json:"customerPhone"`
	ShipCountry   string                  `json:"shipCountry"`
	ShipProvince  string                  `json:"shipProvince"`
	ShipCity      string                  `json:"shipCity"`
	ShipDistrict  string                  `json:"shipDistrict"`
	ShipAddress   string                  `json:"shipAddress"`
	ShipZip       string                  `json:"shipZip"`
	Currency      string                  `json:"currency"`
	ShippingFee   string                  `json:"shippingFee"`
	Remark        string                  `json:"remark"`
	Items         []OrderImportCommitItem `json:"items"`
}

// OrderImportCommitItem 是确认订单中的一行商品明细。
type OrderImportCommitItem struct {
	Selections []productcontract.PurchaseSelectionReq `json:"selections,omitempty"`
	VariantID  string                                 `json:"variantId"`
	Quantity   int                                    `json:"quantity"`
	// UnitPrice 为元字符串，留空时回退匹配变体原价；服务端按十进制精确换算为 int64 分。
	UnitPrice string `json:"unitPrice"`
}
