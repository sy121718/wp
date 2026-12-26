package cartdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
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
	RecoveryEmailTemplateKey string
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
	RecoveryCouponCode  string          `json:"recoveryCouponCode,omitempty"`
	RecoveryEmailSentAt *utils.JSONTime `json:"recoveryEmailSentAt,omitempty"`
	RecoveryAttempts    int             `json:"recoveryAttempts"`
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
	RecoveryEmailTemplateKey string `form:"recoveryEmailTemplateKey"`
}

// CartRecoveryCouponReq 是「为弃购快照生成召回优惠券」的表单。
type CartRecoveryCouponReq struct {
	ProjectID  string `form:"projectId"`
	SnapshotID string `form:"snapshotId"`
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
