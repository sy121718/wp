package membershipcontract

import (
	"context"
	"gorm.io/gorm"

	membershipdto "go_wp/internal/module/membership/dto"
	"go_wp/pkg/utils"
)

// Membership 是用户在指定工程生效的会员等级、归属和权益。
type Membership struct {
	UserID          uint64          `json:"userId"`
	ProjectID       string          `json:"projectId"`
	TierID          int64           `json:"tierId"`
	TierName        string          `json:"tierName"`
	Source          string          `json:"source"`
	AssignedAt      *utils.JSONTime `json:"assignedAt"`
	IsDefaultTier   bool            `json:"isDefaultTier"`
	FreeShipping    bool            `json:"freeShipping"`
	DiscountPercent int64           `json:"discountPercent"`
}

// Reader 按工程和用户查询生效的会员身份。
type Reader interface {
	Resolve(ctx context.Context, projectID string, userID uint64) (*Membership, error)
}

type Assigner interface {
	AssignManual(ctx context.Context, req *membershipdto.AssignManualReq) (res *membershipdto.AssignmentResp, err error)

	UnlockManual(ctx context.Context, req *membershipdto.UnlockManualReq) (err error)
}

type AssignmentAdminPort interface {
	ListAssignments(ctx context.Context, req *membershipdto.ListAssignmentsReq) (list []*membershipdto.AssignmentResp, err error)

	CountAssignments(ctx context.Context, req *membershipdto.CountAssignmentsReq) (total int64, err error)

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

type PurchaseSource interface {
	SpentTotalsByUserTx(ctx context.Context, tx *gorm.DB, projectID string) (totals map[uint64]int64, err error)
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
	Reader
	Assigner
	AssignmentAdminPort
	TierAdminPort
	RecalcPort
}

type QueryReader interface {
	ListTiers(ctx context.Context, req *membershipdto.ListTiersReq) (list []*membershipdto.TierResp, err error)

	ListAssignments(ctx context.Context, req *membershipdto.ListAssignmentsReq) (list []*membershipdto.AssignmentResp, err error)
}

type Writer interface {
	Assigner
	TierAdminPort
}
