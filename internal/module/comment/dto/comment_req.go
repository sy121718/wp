package commentdto

import (
	"strconv"
	"strings"

	commentenums "go_wp/internal/module/comment/enums"
)

type ListReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	EntityType string `json:"entityType" form:"entityType"`

	EntityID string `json:"entityId" form:"entityId"`

	Page int `json:"page" form:"page"`

	PageSize int `json:"pageSize" form:"pageSize"`
}

type SubmitReq struct {
	ProjectID  string
	EntityType string
	EntityID   string

	UserID uint64

	ParentID int64

	Body string

	Rating *int

	Locale string

	IPHash string
}

// PublicSubmitReq 是访客提交评论的 JSON 请求体。
type PublicSubmitReq struct {
	ProjectID  string `json:"projectId"`
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	ParentID   int64  `json:"parentId"`
	Body       string `json:"body"`
	Rating     *int   `json:"rating"`
	Locale     string `json:"locale"`
}

type AdminListReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	IDs []int64 `json:"-" form:"-"`

	Status   string   `json:"status" form:"-"`
	Statuses []string `json:"statuses" form:"status"`

	EntityType  string   `json:"entityType" form:"-"`
	EntityTypes []string `json:"entityTypes" form:"entityType"`

	// EntityID 精确定位一条实体（文章 / 商品的 id）；文章列表的「评论」入口按它深链进来。
	EntityID string `json:"entityId" form:"entityId"`

	// EntityIDs 是「按实体关键词解析出来的候选 id 集合」：服务层已把关键词翻成 id，
	// model 只做包含匹配，不再自己解释标题。
	EntityIDs []string `json:"-" form:"-"`

	Rating       *int `json:"rating" form:"rating"`
	VerifiedOnly bool `json:"verifiedOnly" form:"verifiedOnly"`

	Keyword  string `json:"keyword" form:"keyword"`
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"pageSize" form:"pageSize"`
}

// CommentsPageQueryReq 是评论管理页的查询串。
type CommentsPageQueryReq struct {
	ProjectID   string   `form:"project"`
	Status      string   `form:"-"`
	Statuses    []string `form:"status"`
	EntityType  string   `form:"-"`
	EntityTypes []string `form:"entityType"`

	// EntityID 是评论对象 id（深链入口传它）。
	EntityID string `form:"entityId"`

	Keyword string `form:"keyword"`
	Page    int    `form:"page"`
}

type CommentsExportQuery struct {
	CommentsPageQueryReq
	Format string   `form:"format"`
	Fields []string `form:"fields"`
	IDs    []string `form:"ids"`
}

// ReviewTarget 是一条待审核评论与它的落定状态。
type ReviewTarget struct {
	ID     int64
	Status string
}

type ReviewReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	IDs []int64 `json:"ids" form:"ids"`

	// Rows 是逐行审核的「id:status」重复字段：同一屏里「通过」与「驳回」可以混着点，
	// 落到同一次提交里。它优先于 ids+status；status 是整批同一目标的简写。
	Rows []string `json:"rows" form:"rows"`

	Status string `json:"status" form:"status"`

	ReviewerID uint64 `json:"-" form:"-"`
}

// Normalize 去空白并收窄状态值，绑定后由控制器显式调用。
func (r *ReviewReq) Normalize() {
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.Status = strings.TrimSpace(r.Status)
	for i := range r.Rows {
		r.Rows[i] = strings.TrimSpace(r.Rows[i])
	}
}

// Targets 把两种提交形状归一成「逐条 id + 状态」。
//
// rows 为空时退回 ids+status（列表批量条就是这么提交的）；任一行的状态非法即整批拒绝，
// 不做「跳过坏行」——审核结果必须能被复述成一句确定的话。
func (r *ReviewReq) Targets() ([]ReviewTarget, error) {
	if len(r.Rows) == 0 {
		if len(r.IDs) == 0 {
			return nil, commentenums.Err(commentenums.ErrNothingSelected)
		}
		if !commentenums.IsReviewableStatus(r.Status) {
			return nil, commentenums.Err(commentenums.ErrInvalidParam)
		}
		out := make([]ReviewTarget, 0, len(r.IDs))
		for _, id := range r.IDs {
			out = append(out, ReviewTarget{ID: id, Status: r.Status})
		}
		return out, nil
	}
	out := make([]ReviewTarget, 0, len(r.Rows))
	seen := make(map[int64]string, len(r.Rows))
	for _, raw := range r.Rows {
		id, status, ok := splitReviewRow(raw)
		if !ok || !commentenums.IsReviewableStatus(status) {
			return nil, commentenums.Err(commentenums.ErrInvalidParam)
		}
		// 同一行被重复提交且目标不一致：这是冲突而不是「后者覆盖」，直接打回。
		if prev, dup := seen[id]; dup {
			if prev != status {
				return nil, commentenums.Err(commentenums.ErrInvalidParam)
			}
			continue
		}
		seen[id] = status
		out = append(out, ReviewTarget{ID: id, Status: status})
	}
	if len(out) == 0 {
		return nil, commentenums.Err(commentenums.ErrNothingSelected)
	}
	return out, nil
}

func splitReviewRow(raw string) (int64, string, bool) {
	parts := strings.SplitN(raw, ":", 2)
	if len(parts) != 2 {
		return 0, "", false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || id <= 0 {
		return 0, "", false
	}
	return id, strings.TrimSpace(parts[1]), true
}
