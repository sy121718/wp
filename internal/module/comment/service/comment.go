package commentservice

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/internal/module/comment/contract"
	"go_wp/internal/module/comment/dto"
	"go_wp/internal/module/comment/enums"
	"go_wp/internal/module/comment/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/queue"
	"go_wp/pkg/ratelimit"
	"go_wp/pkg/utils"
)

const TaskCommentReviewed = "comment:reviewed"

// CommentReviewedPayload 是评论审核后同步钩子的持久化任务载荷。
type CommentReviewedPayload struct {
	ProjectID string                          `json:"project_id"`
	Events    []commentcontract.ReviewedEvent `json:"events"`
}

// RegisterTaskHandlers 注册评论审核联动任务处理器（使用持久化 PG 队列时由组合根调用）。
func (s *Service) RegisterTaskHandlers() {
	queue.Register(TaskCommentReviewed, s.handleCommentReviewed)
}

func (s *Service) handleCommentReviewed(ctx context.Context, raw []byte) error {
	if s == nil || s.reviewHook == nil {
		return nil
	}
	var p CommentReviewedPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if len(p.Events) == 0 {
		return nil
	}
	return s.reviewHook.OnCommentReviewed(ctx, p.Events)
}

func (s *Service) ListApproved(ctx context.Context, req *commentdto.ListReq) (res *commentdto.ListResp, err error) {
	if req == nil {
		return nil, errParam(commentenums.ErrInvalidParam)
	}
	if err = s.validateTarget(req.ProjectID, req.EntityType, req.EntityID); err != nil {
		return nil, err
	}
	page, pageSize := pagination.NormalizePageParams(req.Page, req.PageSize, commentenums.DefaultPageSize, commentenums.MaxPageSize)

	var (
		pageFacts    pagination.Page
		tops         []*commentmodel.Entity
		replies      []*commentmodel.Entity
		total        int64
		ratingCounts map[int]int
	)
	if err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		var qerr error
		total, qerr = s.model.CountTopLevelTx(ctx, tx, req.ProjectID, req.EntityType, req.EntityID)
		if qerr != nil {
			return qerr
		}
		pageFacts = pagination.NewPage(total, page, pageSize)
		offset := pagination.PageOffset(pageFacts.Page, pageSize)
		tops, qerr = s.model.ListTopLevelTx(ctx, tx, req.ProjectID, req.EntityType, req.EntityID, pageSize, offset)
		if qerr != nil {
			return qerr
		}
		topIDs := make([]int64, 0, len(tops))
		for _, top := range tops {
			topIDs = append(topIDs, top.ID)
		}
		replies, qerr = s.model.ListRepliesOfTx(ctx, tx, req.ProjectID, req.EntityType, req.EntityID, topIDs)
		if qerr != nil {
			return qerr
		}
		if counts, rerr := s.model.RatingCountsTx(ctx, tx, req.ProjectID, req.EntityType, req.EntityID); rerr == nil {
			ratingCounts = counts
		}
		return nil
	}); err != nil {
		return nil, err
	}
	names := s.authorNames(ctx, collectCommentUserIDs(tops, replies))
	ratingSummary := buildRatingSummaryFromCounts(ratingCounts)

	res = &commentdto.ListResp{
		Items:           assembleItems(tops, replies, names),
		Total:           total,
		Page:            pageFacts.Page,
		PageSize:        pageSize,
		HasMore:         pageFacts.HasNext,
		CommentsEnabled: s.commentsEnabled(ctx, req.ProjectID, req.EntityType),
		RatingSummary:   ratingSummary,
	}
	return res, nil
}

func (s *Service) commentsEnabled(ctx context.Context, projectID, entityType string) bool {
	if s == nil || s.policy == nil {
		return true
	}
	if sw, ok := s.policy.(commentcontract.EntitySwitchPolicy); ok {
		return sw.CommentsEnabled(ctx, strings.TrimSpace(projectID), strings.TrimSpace(entityType))
	}
	return true
}

func (s *Service) verifyPurchase(ctx context.Context, req *commentdto.SubmitReq) bool {
	if s == nil || s.policy == nil || req == nil || req.UserID == 0 {
		return false
	}
	if pv, ok := s.policy.(commentcontract.PurchaseVerifier); ok {
		return pv.VerifyPurchase(ctx, strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.EntityType), strings.TrimSpace(req.EntityID), req.UserID)
	}
	return false
}

func (s *Service) authorNames(ctx context.Context, userIDs []uint64) map[uint64]string {
	if s == nil || s.authors == nil || len(userIDs) == 0 {
		return nil
	}
	names, err := s.authors.DisplayNamesByIDs(ctx, userIDs)
	if err != nil {
		return nil
	}
	return names
}

func collectCommentUserIDs(groups ...[]*commentmodel.Entity) []uint64 {
	seen := make(map[uint64]struct{})
	out := make([]uint64, 0)
	for _, g := range groups {
		for _, e := range g {
			if e == nil || e.UserID == 0 {
				continue
			}
			if _, ok := seen[e.UserID]; ok {
				continue
			}
			seen[e.UserID] = struct{}{}
			out = append(out, e.UserID)
		}
	}
	return out
}

func buildRatingSummaryFromCounts(counts map[int]int) *commentdto.RatingSummary {
	if len(counts) == 0 {
		return nil
	}
	total, weighted := 0, 0
	for star := 1; star <= 5; star++ {
		c := counts[star]
		total += c
		weighted += star * c
	}
	if total == 0 {
		return nil
	}
	tiers := make([]commentdto.RatingTier, 0, 5)
	for star := 5; star >= 1; star-- {
		c := counts[star]
		pct := (c*100 + total/2) / total
		tiers = append(tiers, commentdto.RatingTier{Stars: star, Count: c, Pct: pct})
	}
	avg := float64(int(float64(weighted)*10/float64(total)+0.5)) / 10.0
	return &commentdto.RatingSummary{Average: avg, Total: total, Tiers: tiers}
}

func assembleItems(tops, replies []*commentmodel.Entity, names map[uint64]string) []commentdto.Item {
	out := make([]commentdto.Item, 0, len(tops))
	index := make(map[int64]int, len(tops))
	for _, top := range tops {
		index[top.ID] = len(out)
		out = append(out, itemOf(top, false, names))
	}
	for _, reply := range replies {
		if reply.ParentID == nil {
			continue
		}
		pos, ok := index[*reply.ParentID]
		if !ok {

			out = append(out, itemOf(reply, true, names))
			continue
		}
		out[pos].Replies = append(out[pos].Replies, itemOf(reply, true, names))
	}
	return out
}

func itemOf(e *commentmodel.Entity, isReply bool, names map[uint64]string) commentdto.Item {
	if e == nil {
		return commentdto.Item{}
	}
	var rating *int
	if e.Rating != nil && *e.Rating >= 1 && *e.Rating <= 5 {
		r := *e.Rating
		rating = &r
	}
	return commentdto.Item{
		ID:               e.ID,
		AuthorName:       names[e.UserID],
		Body:             e.Body,
		Rating:           rating,
		VerifiedPurchase: e.VerifiedPurchase,
		IsReply:          isReply,
		CreatedAt:        jsonTime(e.CreateTime),
	}
}

func (s *Service) AdminList(ctx context.Context, req *commentdto.AdminListReq) (res *commentdto.AdminListResp, err error) {
	if req == nil {
		return nil, errParam(commentenums.ErrInvalidParam)
	}

	if err = s.validateProject(req.ProjectID); err != nil {
		return nil, err
	}
	q := commentmodel.ReviewQuery{
		ProjectID:    strings.TrimSpace(req.ProjectID),
		IDs:          req.IDs,
		Rating:       req.Rating,
		VerifiedOnly: req.VerifiedOnly,
	}
	for _, st := range utils.MergeTrimmed(req.Status, req.Statuses) {
		if !commentenums.IsValidStatus(st) {
			return nil, errParam(commentenums.ErrInvalidParam)
		}
		q.Statuses = append(q.Statuses, st)
	}
	for _, et := range utils.MergeTrimmed(req.EntityType, req.EntityTypes) {
		if !s.IsRegisteredEntityType(et) {
			return nil, errParam(commentenums.ErrEntityTypeUnknown)
		}
		q.EntityTypes = append(q.EntityTypes, et)
	}
	if len(q.EntityTypes) == 1 {
		q.EntityType = q.EntityTypes[0]
	}
	q.EntityIDs, err = normalizeEntityFilter(req.EntityID, req.EntityIDs)
	if err != nil {
		return nil, err
	}
	kw := strings.TrimSpace(req.Keyword)
	if len([]rune(kw)) > commentenums.MaxKeywordLen {
		return nil, errParam(commentenums.ErrInvalidParam)
	}
	q.Keyword = kw

	page, pageSize := pagination.NormalizePageParams(req.Page, req.PageSize, commentenums.DefaultPageSize, commentenums.MaxPageSize)
	var rows []*commentmodel.Entity
	var total int64
	var paging pagination.Page
	err = s.model.TransactionScoped(ctx, q.ProjectID, func(tx *gorm.DB) error {
		var err error
		rows, total, err = s.model.ListForReviewTx(ctx, tx, q, pagination.ByPage(page, pageSize))
		if err != nil {
			return err
		}
		paging = pagination.NewPage(total, page, pageSize)
		page = paging.Page
		return nil
	})
	if err != nil {
		return nil, err
	}
	names := s.authorNames(ctx, collectCommentUserIDs(rows))
	items := make([]commentdto.AdminItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, adminItemOf(row, names))
	}
	return &commentdto.AdminListResp{Pagination: paging,
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func adminItemOf(e *commentmodel.Entity, names map[uint64]string) commentdto.AdminItem {
	if e == nil {
		return commentdto.AdminItem{}
	}
	var rating *int
	if e.Rating != nil && *e.Rating >= 1 && *e.Rating <= 5 {
		r := *e.Rating
		rating = &r
	}
	item := commentdto.AdminItem{
		CanApprove:       e.Status != commentenums.StatusApproved,
		CanReject:        e.Status != commentenums.StatusRejected,
		CanMarkSpam:      e.Status != commentenums.StatusSpam,
		ID:               e.ID,
		Body:             e.Body,
		EntityType:       e.EntityType,
		EntityID:         e.EntityID,
		UserID:           e.UserID,
		AuthorName:       names[e.UserID],
		Rating:           rating,
		VerifiedPurchase: e.VerifiedPurchase,
		Locale:           e.Locale,
		Status:           e.Status,
		CreateTime:       jsonTime(e.CreateTime),
		IsReply:          e.ParentID != nil,
	}
	if e.ReviewedAt != nil {
		item.ReviewedAt = utils.NewJSONTimePtr(e.ReviewedAt)
	}
	item.ReviewerID = e.ReviewedBy
	return item
}

func jsonTime(t time.Time) utils.JSONTime { return utils.NewJSONTime(t) }

func (s *Service) Submit(ctx context.Context, req *commentdto.SubmitReq) (res *commentdto.SubmitResp, err error) {
	if req == nil {
		return nil, errParam(commentenums.ErrInvalidParam)
	}

	if req.UserID == 0 {
		return nil, errParam(commentenums.ErrLoginRequired)
	}

	if err = s.checkSubmitRate(req.UserID, req.IPHash); err != nil {
		logger.Scene(errScene).
			With("user_id", req.UserID).
			With("entity_type", req.EntityType).
			Warn("评论提交被限流拒绝")
		return nil, err
	}

	if err = s.validateTarget(req.ProjectID, req.EntityType, req.EntityID); err != nil {
		return nil, err
	}

	body, err := normalizeBody(req.Body)
	if err != nil {
		return nil, err
	}

	parentID, err := s.resolveParent(ctx, req)
	if err != nil {
		return nil, err
	}

	rating, err := normalizeRating(req.Rating, req.EntityType, parentID)
	if err != nil {
		return nil, err
	}

	if err = s.checkPolicy(ctx, req); err != nil {
		return nil, err
	}

	verifiedPurchase := s.verifyPurchase(ctx, req)
	locale := normalizeCommentLocale(req.Locale)

	now := s.now()
	row := &commentmodel.Entity{
		ProjectID:        strings.TrimSpace(req.ProjectID),
		EntityType:       strings.TrimSpace(req.EntityType),
		EntityID:         strings.TrimSpace(req.EntityID),
		UserID:           req.UserID,
		ParentID:         parentID,
		Body:             body,
		Rating:           rating,
		VerifiedPurchase: verifiedPurchase,
		Locale:           locale,
		Status:           commentenums.StatusPending,
		AuthorIPHash:     strings.TrimSpace(req.IPHash),
		CreateTime:       now,
		UpdateTime:       now,
	}
	if err = s.model.TransactionScoped(ctx, row.ProjectID, func(tx *gorm.DB) error {
		return s.model.InsertTx(ctx, tx, row)
	}); err != nil {

		logger.Scene(errScene).
			With("user_id", req.UserID).
			With("project_id", row.ProjectID).
			With("entity_type", row.EntityType).
			With("entity_id", row.EntityID).
			Error(err, "评论写入失败")
		return nil, err
	}
	logger.Scene(errScene).
		With("comment_id", row.ID).
		With("user_id", row.UserID).
		With("entity_type", row.EntityType).
		Info("评论已提交，待审核")
	return &commentdto.SubmitResp{
		ID:      row.ID,
		Status:  row.Status,
		Message: commentenums.MsgSubmitPending,
	}, nil
}

func (s *Service) resolveParent(ctx context.Context, req *commentdto.SubmitReq) (parent *int64, err error) {
	if req.ParentID <= 0 {
		return nil, nil
	}
	entityType := strings.TrimSpace(req.EntityType)
	entityID := strings.TrimSpace(req.EntityID)
	projectID := strings.TrimSpace(req.ProjectID)
	parentRow, err := s.model.GetByID(ctx, projectID, req.ParentID)
	if err != nil {
		return nil, err
	}
	if parentRow == nil ||
		parentRow.EntityType != entityType ||
		parentRow.EntityID != entityID ||
		parentRow.Status != commentenums.StatusApproved {
		// 统一返回 ErrParentInvalid，避免通过不同错误码探测未过审或跨实体 commentId。
		return nil, errParam(commentenums.ErrParentInvalid)
	}
	if parentRow.ParentID != nil {
		rootRow, err := s.model.GetByID(ctx, projectID, *parentRow.ParentID)
		if err != nil {
			return nil, err
		}
		if rootRow == nil ||
			rootRow.EntityType != entityType ||
			rootRow.EntityID != entityID ||
			rootRow.Status != commentenums.StatusApproved {
			return nil, errParam(commentenums.ErrParentInvalid)
		}
		return parentRow.ParentID, nil
	}
	id := parentRow.ID
	return &id, nil
}

func (s *Service) checkPolicy(ctx context.Context, req *commentdto.SubmitReq) error {
	if s.policy == nil {
		return nil
	}
	denial, err := s.policy.AllowComment(ctx, PolicyReqOf(req))
	if err != nil {

		logger.Scene(errScene).
			With("entity_type", req.EntityType).
			With("entity_id", req.EntityID).
			Error(err, "评论差异化规则判定失败（端口实现报错）")

		return fmt.Errorf("评论差异化规则判定失败: %w", err)
	}
	if denial != nil {

		key := strings.TrimSpace(denial.Message)
		fallback := strings.TrimSpace(denial.Fallback)
		if key == "" && fallback == "" {

			return errParam(commentenums.ErrNotAllowed)
		}
		return &PolicyDeniedError{Key: key, Fallback: fallback}
	}
	return nil
}

type PolicyDeniedError struct {
	Key string

	Fallback string
}

const policyDeniedFallbackKey = "comment.err.policyDenied"

func (e *PolicyDeniedError) Facing() (key, fallback string) {
	if e == nil {
		return "", ""
	}
	key, fallback = strings.TrimSpace(e.Key), strings.TrimSpace(e.Fallback)
	if key == "" {
		key = policyDeniedFallbackKey
	}
	return key, fallback
}

func (e *PolicyDeniedError) Error() string {
	if e == nil {
		return ""
	}
	if key := strings.TrimSpace(e.Key); key != "" {
		return key
	}
	return strings.TrimSpace(e.Fallback)
}

func PolicyReqOf(req *commentdto.SubmitReq) *commentcontract.PolicyReq {
	return &commentcontract.PolicyReq{
		ProjectID:  strings.TrimSpace(req.ProjectID),
		EntityType: strings.TrimSpace(req.EntityType),
		EntityID:   strings.TrimSpace(req.EntityID),
		UserID:     req.UserID,
	}
}

func (s *Service) Review(ctx context.Context, req *commentdto.ReviewReq) (res *commentdto.ReviewResp, err error) {
	if req == nil {
		return nil, errParam(commentenums.ErrInvalidParam)
	}
	targets, terr := req.Targets()
	if terr != nil {
		// Targets 已经给出可对外的事实（空选择 / 非法状态），原样上抛，
		// 不再压成通用参数错 —— 压了以后前端只会看到「参数错误」。
		return nil, terr
	}
	if len(targets) > commentenums.MaxReviewIDs {
		return nil, errParam(commentenums.ErrInvalidParam)
	}
	if err = s.validateProject(req.ProjectID); err != nil {
		return nil, err
	}
	// 按目标状态分组，一次事务落定：同一屏里「通过」和「驳回」可以混着点，
	// 半批生效会让审核人无法复述结果。
	// 若队列支持事务入队（PG 持久队列），同事务入队联动事件以防提交后崩溃丢同步。
	groups := make(map[string][]int64, 2)
	labels := make(map[string]struct{}, 2)
	for _, t := range targets {
		groups[t.Status] = append(groups[t.Status], t.ID)
		labels[t.Status] = struct{}{}
	}
	var (
		affected      int64
		pendingEvents []commentcontract.ReviewedEvent
		enqueuedInTx  bool
	)
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		var uerr error
		affected, uerr = s.model.UpdateStatusGroupsTx(ctx, tx, req.ProjectID, groups, req.ReviewerID)
		if uerr != nil {
			return uerr
		}
		if s.reviewHook == nil || len(targets) == 0 {
			return nil
		}
		ids := make([]int64, 0, len(targets))
		targetStatus := make(map[int64]string, len(targets))
		for _, t := range targets {
			ids = append(ids, t.ID)
			targetStatus[t.ID] = t.Status
		}
		rows, lerr := s.model.ListByIDsTx(ctx, tx, req.ProjectID, ids)
		if lerr != nil || len(rows) == 0 {
			return lerr
		}
		events := make([]commentcontract.ReviewedEvent, 0, len(rows))
		for _, r := range rows {
			st := r.Status
			if want, ok := targetStatus[r.ID]; ok {
				st = want
			}
			events = append(events, commentcontract.ReviewedEvent{
				CommentID:  r.ID,
				ProjectID:  r.ProjectID,
				EntityType: r.EntityType,
				EntityID:   r.EntityID,
				Rating:     r.Rating,
				Status:     st,
			})
		}
		qerr := queue.EnqueueTx(ctx, tx, TaskCommentReviewed, CommentReviewedPayload{
			ProjectID: req.ProjectID,
			Events:    events,
		}, queue.WithQueue("default"), queue.WithMaxRetry(5))
		if qerr == nil {
			enqueuedInTx = true
			return nil
		}
		if errors.Is(qerr, queue.ErrTxEnqueueUnsupported) {
			pendingEvents = events
			return nil
		}
		return qerr
	})
	if err != nil {
		logger.Scene(errScene).
			With("reviewer_id", req.ReviewerID).
			With("statuses", strings.Join(sortedKeys(labels), ",")).
			With("count", len(targets)).
			Error(err, "批量审核写入失败")
		return nil, err
	}
	if !enqueuedInTx && s.reviewHook != nil && len(pendingEvents) > 0 {
		if herr := s.reviewHook.OnCommentReviewed(ctx, pendingEvents); herr != nil {
			logger.Scene(errScene).Error(herr, "评论审核后联动钩子执行失败")
		}
	}
	status := ""
	if len(labels) == 1 {
		status = sortedKeys(labels)[0]
	}
	logger.Scene(errScene).
		With("reviewer_id", req.ReviewerID).
		With("statuses", strings.Join(sortedKeys(labels), ",")).
		With("requested", len(targets)).
		With("affected", affected).
		Info("批量审核完成")
	return &commentdto.ReviewResp{Affected: affected, Status: status}, nil
}

func normalizeRating(raw *int, entityType string, parentID *int64) (*int, error) {
	if raw == nil {
		return nil, nil
	}
	// 仅商品顶层评论支持星级评分；非商品实体或回复评论一律拒绝。
	if strings.TrimSpace(entityType) != "product" || parentID != nil {
		return nil, errParam(commentenums.ErrRatingInvalid)
	}
	if *raw < 1 || *raw > 5 {
		return nil, errParam(commentenums.ErrRatingInvalid)
	}
	v := *raw
	return &v, nil
}

func normalizeCommentLocale(raw string) string {
	v := strings.TrimSpace(raw)
	if len(v) > 16 {
		v = v[:16]
	}
	return v
}

// ApprovedCounts 批量交「每实体已通过评论数」，列表页一屏只查一次。
func (s *Service) ApprovedCounts(ctx context.Context, projectID, entityType string, entityIDs []string) (map[string]int, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(entityType) == "" || len(entityIDs) == 0 {
		return map[string]int{}, nil
	}
	return s.model.CountApprovedByEntity(ctx, projectID, entityType, entityIDs)
}

func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// normalizeEntityFilter 归一「评论对象」筛选：显式 id 优先，其次用解析出的候选集合。
func normalizeEntityFilter(entityID string, entityIDs []string) ([]string, error) {
	if id := strings.TrimSpace(entityID); id != "" {
		if len(id) > commentenums.MaxEntityIDLen {
			return nil, errParam(commentenums.ErrEntityIDInvalid)
		}
		return []string{id}, nil
	}
	out := make([]string, 0, len(entityIDs))
	seen := make(map[string]struct{}, len(entityIDs))
	for _, raw := range entityIDs {
		id := strings.TrimSpace(raw)
		if id == "" || len(id) > commentenums.MaxEntityIDLen {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

const (
	submitPerIdentity = 5

	submitPerSource = 15

	submitWindow = time.Minute
)

type submitLimiter struct {
	lmt *ratelimit.KeyLimiter
}

func newLimiter(limit int, window time.Duration) *submitLimiter {
	return &submitLimiter{
		lmt: ratelimit.NewKeyLimiter(limit, window, ratelimit.BucketTTL),
	}
}

func (l *submitLimiter) allow(key string) bool {
	if l == nil || l.lmt == nil || key == "" {
		return true
	}
	ok, _ := l.lmt.Allow(key)
	return ok
}

func (s *Service) checkSubmitRate(userID uint64, ipHash string) error {
	if !s.identityLimiter.allow("u:" + strconv.FormatUint(userID, 10)) {
		return commentenums.Err(commentenums.ErrRateLimited)
	}
	if ipHash != "" && !s.sourceLimiter.allow("ip:"+ipHash) {
		return commentenums.Err(commentenums.ErrRateLimited)
	}
	return nil
}
