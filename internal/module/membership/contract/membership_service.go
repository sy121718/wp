package membershipcontract

import (
	"context"
	"time"

	"gorm.io/gorm"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	projectcontract "go_wp/internal/module/project/contract"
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

type Assigner interface {
	AssignManual(ctx context.Context, req *membershipdto.AssignManualReq) (res *membershipdto.AssignmentResp, err error)

	UnlockManual(ctx context.Context, req *membershipdto.UnlockManualReq) (err error)
}

type TierUserFilter struct {
	IncludeUserIDs []int64
	ExcludeUserIDs []int64
}
type AssignmentAdminPort interface {
	FilterUserIDs(ctx context.Context, projectID string, tierIDs []int64) (TierUserFilter, error)
	ListAssignments(ctx context.Context, req *membershipdto.ListAssignmentsReq) (list []*membershipdto.AssignmentResp, err error)

	// ListAssignmentsPage 在同一事务内统计总数、夹页并取本页行。
	ListAssignmentsPage(ctx context.Context, req *membershipdto.ListAssignmentsReq) (res *membershipdto.AssignmentPageResp, err error)
}

type TierAdminPort interface {
	ListTiers(ctx context.Context, req *membershipdto.ListTiersReq) (list []*membershipdto.TierResp, err error)

	GetTier(ctx context.Context, req *membershipdto.GetTierReq) (res *membershipdto.TierResp, err error)

	CreateTier(ctx context.Context, req *membershipdto.CreateTierReq) (res *membershipdto.TierResp, err error)

	UpdateTier(ctx context.Context, req *membershipdto.UpdateTierReq) (res *membershipdto.TierResp, err error)

	DeleteTier(ctx context.Context, req *membershipdto.DeleteTierReq) (err error)

	SaveEntitlements(ctx context.Context, req *membershipdto.SaveEntitlementsReq) (res *membershipdto.SaveEntitlementsResp, err error)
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

type RecalcPort interface {
	// StartRecalcScheduler 返回的 stop 取消日结并等待在途一轮结束。
	StartRecalcScheduler(ctx context.Context) func()

	RecalcProject(ctx context.Context, req *membershipdto.RecalcProjectReq) (res *membershipdto.RecalcResult, err error)
}

type MembershipService interface {
	ContentCatalog(ctx context.Context, req *membershipdto.ContentQuery, projects []projectcontract.ProjectResp) (*membershipdto.ContentCatalog, error)
	SaveContent(ctx context.Context, req *membershipdto.ContentSaveReq) error
	Library(ctx context.Context, project, site string, user uint64, req *membershipdto.LibraryQuery) (*membershipdto.Library, error)
	Reader
	Assigner
	AssignmentAdminPort
	TierAdminPort
	RecalcPort
}
