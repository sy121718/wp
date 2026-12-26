package orderdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

// PendingWorkbenchQuery 是待处理页的快捷筛与分页。
type PendingWorkbenchQuery struct {
	Project string `form:"project"`
	Status  string `form:"status"`
	Page    int    `form:"page" binding:"omitempty,min=1"`
}

// PendingWorkbenchView 是待处理页面的脱敏数据。
type PendingWorkbenchView struct {
	Pagination                                                pagination.Page
	SelectedProject                                           string
	Projects                                                  []projectcontract.ProjectResp
	Orders                                                    []WorkbenchOrder
	Status                                                    string
	StatusLabels                                              map[string]StatusLabelFact
	CanFinish, CanBulkFinish, CanAftersale, CanStartAftersale bool
	CanDispatch, CanReplace, CanPay, CanCancel, CanAddress    bool
	Total                                                     int64
	Page, Limit                                               int
}

// BulkFinishForm 接收待处理列表的订单勾选项。
type BulkFinishForm struct {
	ProjectID    string   `form:"projectId" binding:"required,uuid"`
	IDs          []uint64 `form:"ids" binding:"required,min=1,max=100,dive,gt=0"`
	OperatorID   uint64   `form:"-"`
	OperatorName string   `form:"-"`
}

// BulkFinishFailure 保留可定位的单笔失败原因。
type BulkFinishFailure struct {
	OrderID uint64
	Reason  facing.Fact
}

// BulkFinishResult 是逐笔执行后的回执。
type BulkFinishResult struct {
	ProjectID string
	Succeeded int
	Failed    []BulkFinishFailure
}

// OrderWorkbenchCards 是订单概览页按权限筛出的工作台汇总（快捷卡）。
type OrderWorkbenchCards struct {
	Pending, Aftersale, Completed                               bool
	PendingCount, UnshippedCount, AwaitingFinishCount           int64
	AftersaleCount, AwaitingWarehouseCount, AwaitingRefundCount int64
	CompletedCount, CompletedRevenue                            int64
	Currency                                                    string
}

// AftersaleWorkbenchQuery 是售后列表查询。
type AftersaleWorkbenchQuery struct {
	Project      string   `form:"project"`
	OrderID      uint64   `form:"orderId"`
	Status       string   `form:"status"`
	ServiceType  string   `form:"-"`
	ServiceTypes []string `form:"serviceType"`
	Stage        string   `form:"stage"`
	Keyword      string   `form:"keyword" binding:"max=100"`
	// ProductID 按商品筛售后单（来自商品概览页的带参跳转）。
	ProductID string `form:"productId"`
	Page      int    `form:"page" binding:"omitempty,min=1"`
}

// HasFilter 判断售后工作台当前是否启用了任意筛选条件。
func (q AftersaleWorkbenchQuery) HasFilter() bool {
	return q.Status != "" || len(q.ServiceTypes) > 0 || q.ServiceType != "" || q.Stage != "" || q.Keyword != "" || q.OrderID > 0 || q.ProductID != ""
}

// AftersaleWorkbenchView 是客服可见售后列表和分页数据。
type AftersaleWorkbenchView struct {
	SelectedProject string
	Projects        []projectcontract.ProjectResp
	Rows            []AftersaleRow
	Counts          map[string]int64
	Query           AftersaleWorkbenchQuery
	HasFilter       bool
	Page            pagination.Page
}

// AftersaleRow 是后台售后列表的业务事实。
type AftersaleRow struct {
	ID, OrderID                                                 uint64
	ReturnNo, OrderNo, CustomerName, Status, ServiceType, Stage string
	RefundAmount                                                int64
	CanCancel, CanRefund                                        bool
}

// AftersaleDrawerQuery 是处于选单或编辑状态的抽屉查询。
type AftersaleDrawerQuery struct {
	Project string `form:"project" binding:"required,uuid"`
	OrderID uint64 `form:"orderId"`
	Keyword string `form:"q" binding:"max=100"`
}

// AftersaleDrawerView 包含选单结果和选中订单允许显示的字段。
type AftersaleDrawerView struct {
	Project string
	Keyword string
	Matches []WorkbenchOrder
	Order   *WorkbenchOrder
}

// OrderQuickActionView 是付款、取消或备注抽屉的订单摘要。
type OrderQuickActionView struct {
	ProjectID                  string
	Shipping                   OrderAddress
	Action, OrderNo, AdminNote string
	OrderID                    uint64
}
