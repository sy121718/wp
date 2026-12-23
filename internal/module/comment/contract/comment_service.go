package commentcontract

import (
	"context"

	commentdto "go_wp/internal/module/comment/dto"
)

type LabelPair struct {
	Key      string
	Fallback string
}

type EntityType struct {
	Type string

	Label LabelPair
}

type EntityPolicy interface {
	AllowComment(ctx context.Context, req *PolicyReq) (denial *PolicyDenial, err error)
}

// EntitySwitchPolicy 是可选的「按实体类型读评论总开关」端口：
// 未实现时默认开启，供 GET /api/site/comments 返回 commentsEnabled 标志。
type EntitySwitchPolicy interface {
	CommentsEnabled(ctx context.Context, projectID, entityType string) bool
}

// PurchaseVerifier 是可选的「提交评论时固化已购认证事实」端口：
// 与购买门槛解耦 —— 即使允许未购用户评论，也能准确标记哪些评论来自真实已购客户。
type PurchaseVerifier interface {
	VerifyPurchase(ctx context.Context, projectID, entityType, entityID string, userID uint64) bool
}

// ReviewedEvent 描述单条评论在审核落定后的同步事实，供业务模块联动评分等衍生数据。
type ReviewedEvent struct {
	CommentID  int64
	ProjectID  string
	EntityType string
	EntityID   string
	Rating     *int
	Status     string
}

// ReviewHook 在评论批量审核落库后被调用（如商品评论过审同步 product_ratings，驳回/垃圾撤回）。
type ReviewHook interface {
	OnCommentReviewed(ctx context.Context, events []ReviewedEvent) error
}

// AuthorNameReader 批量返回访客展示名（已脱敏，绝不含邮箱/手机号），供评论列表与导出使用。
type AuthorNameReader interface {
	DisplayNamesByIDs(ctx context.Context, userIDs []uint64) (map[uint64]string, error)
}

// CompositePolicy 把多个业务模块的评论策略合成为单一入口，组合根直接接线，无需二传手包。
type CompositePolicy struct {
	policies []EntityPolicy
}

// NewCompositePolicy 构造组合评论策略（忽略 nil 项）。
func NewCompositePolicy(policies ...EntityPolicy) EntityPolicy {
	out := make([]EntityPolicy, 0, len(policies))
	for _, p := range policies {
		if p != nil {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	if len(out) == 1 {
		return out[0]
	}
	return &CompositePolicy{policies: out}
}

func (c *CompositePolicy) AllowComment(ctx context.Context, req *PolicyReq) (*PolicyDenial, error) {
	for _, p := range c.policies {
		denial, err := p.AllowComment(ctx, req)
		if err != nil || denial != nil {
			return denial, err
		}
	}
	return nil, nil
}

func (c *CompositePolicy) CommentsEnabled(ctx context.Context, projectID, entityType string) bool {
	for _, p := range c.policies {
		if sw, ok := p.(EntitySwitchPolicy); ok && !sw.CommentsEnabled(ctx, projectID, entityType) {
			return false
		}
	}
	return true
}

func (c *CompositePolicy) VerifyPurchase(ctx context.Context, projectID, entityType, entityID string, userID uint64) bool {
	for _, p := range c.policies {
		if pv, ok := p.(PurchaseVerifier); ok && pv.VerifyPurchase(ctx, projectID, entityType, entityID, userID) {
			return true
		}
	}
	return false
}

type PolicyReq struct {
	ProjectID  string
	EntityType string
	EntityID   string

	UserID uint64
}

type PolicyDenial struct {
	Message string

	Fallback string
}

type FragmentPort interface {
	ListApproved(ctx context.Context, req *commentdto.ListReq) (res *commentdto.ListResp, err error)

	Submit(ctx context.Context, req *commentdto.SubmitReq) (res *commentdto.SubmitResp, err error)
}

type CommentService interface {
	FragmentPort

	AdminList(ctx context.Context, req *commentdto.AdminListReq) (res *commentdto.AdminListResp, err error)

	Review(ctx context.Context, req *commentdto.ReviewReq) (res *commentdto.ReviewResp, err error)

	EntityTypeLabels() []commentdto.EntityType

	IsRegisteredEntityType(entityType string) bool
}
