package membershipcontract

import (
	"context"
	"time"

	"gorm.io/gorm"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	"go_wp/pkg/utils"
)

// ErrNotConfigured 明确表示工程尚未配置会员默认等级，区别于存储或身份读取失败。
const ErrNotConfigured = membershipenums.ErrDefaultTierMissing

type (
	ListAssignmentsReq = membershipdto.ListAssignmentsReq
	ListTiersReq       = membershipdto.ListTiersReq
	TierResp           = membershipdto.TierResp
)

// Membership 是用户在指定工程生效的会员等级、归属和权益。
type Membership struct {
	UserID          uint64          `json:"userId"`
	ProjectID       string          `json:"projectId"`
	TierID          int64           `json:"tierId"`
	TierName        string          `json:"tierName"`
	Source          string          `json:"source"`
	AssignedAt      *utils.JSONTime `json:"assignedAt"`
	ExpiresAt       *utils.JSONTime `json:"expiresAt"`
	IsDefaultTier   bool            `json:"isDefaultTier"`
	FreeShipping    bool            `json:"freeShipping"`
	DiscountPercent int64           `json:"discountPercent"`
}

// PreviewReader 为后台只读页面评估当前身份，不创建或更新自动定级记录。
type PreviewReader interface {
	PreviewMembership(ctx context.Context, projectID string, userID uint64) (*Membership, error)
}

// Reader 按工程和用户核定生效的会员身份，并持久化变化的自动定级。
type Reader interface {
	Resolve(ctx context.Context, projectID string, userID uint64) (*Membership, error)
}

type TierUserFilter struct {
	IncludeUserIDs []int64
	ExcludeUserIDs []int64
}
type AssignmentAdminPort interface {
	FilterUserIDs(ctx context.Context, projectID string, tierIDs []int64) (TierUserFilter, error)
}

type TierAdminPort interface {
	ListTiers(ctx context.Context, req *membershipdto.ListTiersReq) (list []*membershipdto.TierResp, err error)
}

// PurchaseStats 是订单域按已支付净额和有效订单交付的事实，金额单位分。
type PurchaseStats struct {
	Amount int64
	Orders int64
}

// PurchaseStatsQuery 使用同一时点批量计算多个滚动窗口，0 表示累计；空 UserIDs 表示工程全体。
type PurchaseStatsQuery struct {
	WindowDays []int
	AsOf       time.Time
	UserIDs    []uint64
}
type PurchaseStatsSource interface {
	PurchaseStatsByUserTx(ctx context.Context, tx *gorm.DB, projectID string, query PurchaseStatsQuery) (map[int]map[uint64]PurchaseStats, error)
}

type ContentSource interface {
	ContentPurchasesTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, userID uint64, products []string, asOf time.Time) (map[string][]time.Time, error)
}

type PurchaseSource interface {
	PurchaseStatsSource
	ContentSource
}

// PurchaseSourceLink 由 order 模块在构造完成后调用，回接会员的消费额来源。
// 这是 membership ↔ order 真环的晚接边，编译器强制由 order 的模块入口传入。
type PurchaseSourceLink func(PurchaseSource)
