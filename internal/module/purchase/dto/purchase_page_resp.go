package purchasedto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

// PurchasesPageResp 是采购单管理整页的渲染数据。
type PurchasesPageResp struct {
	Title           string `view:"title"`
	Menu            string `view:"menu"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Sources         []SourceOptionViewResp
	InternalSources []SourceOptionViewResp
	Warehouses      []WarehouseOptionViewResp
	VariantOptions  []VariantOptionViewResp
	Orders          []PurchaseOrderViewResp
	FilterStatus    string
	FilterSource    string
	FilterKeyword   string

	Err string

	LoadFailed bool

	Pagination pagination.Page

	DraftLines []DraftLineViewResp

	StatusOptions []OptionResp

	ReceiptRequestID    string `view:"ReceiptRequestID"`
	ProductionRequestID string `view:"ProductionRequestID"`

	ListQuery string
}

// SourcesPageResp 是采购来源管理整页的渲染数据。
type SourcesPageResp struct {
	Title           string `view:"title"`
	Menu            string `view:"menu"`
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Sources         []SourceRowResp
	HasSummary      bool
	Summary         SourceSummaryView
	FilterType      string
	FilterRelated   string
	FilterStatus    string
	FilterKeyword   string

	Err string

	LoadFailed bool

	Pagination pagination.Page

	TypeOptions    []OptionResp
	StatusOptions  []OptionResp
	RelatedOptions []OptionResp

	FilterStatusAll string

	ListQuery string

	SourceCreateForm *SourceFormResp
}
