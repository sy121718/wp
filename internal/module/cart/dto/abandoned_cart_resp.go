package cartdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"time"
)

// CartSettingsResp 是购物车/弃购设置。
type CartSettingsResp struct {
	TrackingEnabled          bool
	AbandonAfterMinutes      int
	RecoveryEnabled          bool
	RecoveryCouponEnabled    bool
	RecoveryCouponType       string
	RecoveryCouponAmount     int
	RecoveryCouponExpireDays int
	RecoveryEmailEnabled     bool
	RecoverySteps            []RecoveryStepConfig
	RecoverySequenceEnabled  bool
	RecoverySequenceSince    *time.Time
}

// RecoveryTemplateOption 是挽回邮件模板下拉的一项。
type RecoveryTemplateOption struct {
	Key  string
	Name string
}

// AbandonedCartRow 是后台「弃购购物车」列表的一行。
type AbandonedCartRow struct {
	CanCreateCoupon      bool `json:"-"`
	EmailRecoveryEnabled bool `json:"-"`
	CanSendEmail         bool `json:"-"`
	ID                   string
	VisitorKey           string
	Items                []*CartItem
	LineCount            int
	ItemCount            int
	Total                int64
	Currency             string
	Status               string
	LastActiveAt         utils.JSONTime
	CreateTime           utils.JSONTime

	Email               string          `json:"email,omitempty"`
	UserID              *uint64         `json:"userId,omitempty"`
	CustomerID          uint64          `json:"-"`
	LastOrderID         *uint64         `json:"lastOrderId,omitempty"`
	OrderID             uint64          `json:"-"`
	RecoveryCouponCode  string          `json:"recoveryCouponCode,omitempty"`
	RecoveryEmailSentAt *utils.JSONTime `json:"recoveryEmailSentAt,omitempty"`
	RecoveredAt         *utils.JSONTime `json:"recoveredAt,omitempty"`
	RecoveryAttempts    int             `json:"recoveryAttempts"`
	RecoveryLogCount    int64           `json:"recoveryLogCount"`
}

// AbandonedCartListResp 是弃购列表页的数据。
type AbandonedCartListResp struct {
	Rows   []*AbandonedCartRow
	Total  int64
	Page   int
	Limit  int
	Status string
}

// AbandonedCartsQuery 是后台「弃购购物车」列表页的查询参数。
type AbandonedCartsQuery struct {
	Project string `form:"project"`
	Status  string `form:"status"`
	Page    int    `form:"page"`
}

// CartSettingsFormReq 是购物车/弃购设置表单。
type CartSettingsFormReq struct {
	ProjectID                string `form:"projectId"`
	TrackingEnabled          string `form:"trackingEnabled"`
	AbandonAfterMinutes      string `form:"abandonAfterMinutes"`
	RecoveryEnabled          string `form:"recoveryEnabled"`
	RecoveryCouponEnabled    string `form:"recoveryCouponEnabled"`
	RecoveryCouponType       string `form:"recoveryCouponType"`
	RecoveryCouponAmount     string `form:"recoveryCouponAmount"`
	RecoveryCouponExpireDays string `form:"recoveryCouponExpireDays"`
	RecoveryEmailEnabled     string `form:"recoveryEmailEnabled"`
	RecoverySequenceEnabled  string `form:"recoverySequenceEnabled"`
	FirstDelay               string `form:"firstDelay"`
	FirstTemplate            string `form:"firstTemplate"`
	FollowupEnabled          string `form:"followupEnabled"`
	FollowupDelay            string `form:"followupDelay"`
	FollowupTemplate         string `form:"followupTemplate"`
	FinalEnabled             string `form:"finalEnabled"`
	FinalDelay               string `form:"finalDelay"`
	FinalTemplate            string `form:"finalTemplate"`
}

// CartRecoveryCouponReq 是「为弃购快照生成召回优惠券」的表单。
type CartRecoveryCouponReq struct {
	ProjectID  string `form:"projectId" binding:"required,uuid"`
	SnapshotID string `form:"snapshotId" binding:"required,uuid"`
}

// CartRecoveryEmailReq 用于启动序列及核对单个持久步骤，操作人来自可信请求上下文。
type CartRecoveryEmailReq struct {
	ProjectID  string `form:"projectId" binding:"required,uuid"`
	SnapshotID string `form:"snapshotId" binding:"required,uuid"`
	RunID      string `form:"runId" binding:"omitempty,uuid"`
	StepID     string `form:"stepId" binding:"omitempty,uuid"`
	Round      int    `form:"round"`
	Decision   string `form:"decision"`
	Confirmed  bool   `form:"confirmed"`
	ReviewNote string `form:"reviewNote" binding:"max=500"`
}

// CartRecoveryLogsQuery 是挽回流水抽屉的查询参数。
type CartRecoveryLogsQuery struct {
	Project    string `form:"project"`
	SnapshotID string `form:"snapshotId"`
}

// CartRecoveryNoteReq 是人工挽回动作登记表单。
type CartRecoveryNoteReq struct {
	ProjectID  string `form:"projectId" binding:"required"`
	SnapshotID string `form:"snapshotId" binding:"required"`
	ActionType string `form:"actionType"`
	Status     string `form:"status"`
	Note       string `form:"note" binding:"required,max=500"`
}

// CartRecoveryLogRow 是单条挽回动作流水。
type CartRecoveryLogRow struct {
	ID           string         `json:"id"`
	SnapshotID   string         `json:"snapshotId"`
	UserID       *uint64        `json:"userId,omitempty"`
	OrderID      *uint64        `json:"orderId,omitempty"`
	ActionType   string         `json:"actionType"`
	CouponCode   string         `json:"couponCode,omitempty"`
	Status       string         `json:"status"`
	Note         string         `json:"note,omitempty"`
	OperatorID   uint64         `json:"operatorId"`
	OperatorName string         `json:"operatorName,omitempty"`
	CreateTime   utils.JSONTime `json:"createTime"`
}

// CartRecoveryLogsView 是挽回流水抽屉的渲染数据。
type CartRecoveryLogsView struct {
	ProjectID string
	Snapshot  *AbandonedCartRow
	Logs      []*CartRecoveryLogRow
	Runs      []RecoveryRunView
}

// AbandonedMonitorReq 是跨模块只读监控弃购列表的查询参数。
type AbandonedMonitorReq struct {
	ProjectID string
	Status    string
	Keyword   string
	From      string
	To        string
	Page      int
	Limit     int
}

// AbandonedMonitorItem 是跨模块只读监控弃购的一行事实。
type AbandonedMonitorItem struct {
	ID                   string
	SiteID               string
	VisitorKey           string
	Email                string
	UserID               *uint64
	LastOrderID          *uint64
	HasCustomer          bool
	LineCount            int
	ItemCount            int
	Total                int64
	Currency             string
	Status               string
	LastActiveAt         utils.JSONTime
	RecoveryCouponCode   string
	RecoveryEmailSentAt  *utils.JSONTime
	RecoveredAt          *utils.JSONTime
	RecoveryAttempts     int
	RecoveryLogCount     int64
	CanCreateCoupon      bool
	EmailRecoveryEnabled bool
	CanSendEmail         bool
}

// AbandonedMonitorResp 是跨模块只读监控弃购列表的返回结果。
type AbandonedMonitorResp struct {
	ProjectID  string
	Rows       []*AbandonedMonitorItem
	Total      int64
	Page       int
	Limit      int
	Pagination pagination.Page
	Stats      map[string]int64
}

// CustomerAbandonedCartsReq 是按客户查询关联弃购记录的参数。
type CustomerAbandonedCartsReq struct {
	ProjectID string
	UserID    uint64
	Email     string
	Limit     int
}

// CustomerAbandonedCartsResp 是单客户关联弃购记录的结果。
type CustomerAbandonedCartsResp struct {
	Rows []*AbandonedMonitorItem
}

// AbandonedCartsPageResp 是后台「弃购购物车」列表页的完整渲染数据。
type AbandonedCartsPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Rows            []*AbandonedCartRow
	Total           int64
	Page            int
	Limit           int
	Pagination      pagination.Page
	Status          string
	Settings        *CartSettingsResp
	TemplateOptions []*RecoveryTemplateOption
	Stats           map[string]int64
}

// RecoveryStepConfig 的Key是步骤业务身份，Minutes表示首封进入弃购后的等待、后续步骤前封实际accepted后的等待。
type RecoveryStepConfig struct {
	Key         string `json:"key"`
	Minutes     int    `json:"minutes"`
	TemplateKey string `json:"template_key"`
	Enabled     bool   `json:"enabled"`
}
type RecoveryRunView struct {
	ID, SiteID, Revision, State, FailureKind, Email string
	Steps                                           []RecoveryStepView
}
type RecoveryStepView struct {
	WaitingForPrevious, Scheduled, Dispatched           bool
	Attempts                                            []RecoveryAttemptView
	ID, Key, TemplateKey, State, FailureKind, MessageID string
	Round                                               int
	DueAt                                               utils.JSONTime
	CanRetry, NeedsReview, CanConfirm                   bool
}

type RecoveryAttemptView struct {
	ID, State, FailureKind, MessageID, Resolution, ReviewNote string
	Round                                                     int
	OperatorID                                                uint64
	CreateTime, UpdateTime                                    utils.JSONTime
}
