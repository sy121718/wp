package membershipservice

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"gorm.io/gorm"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

func (s *Service) AssignManual(ctx context.Context, req *membershipdto.AssignManualReq) (res *membershipdto.AssignmentResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	if err = requireUser(req.UserID); err != nil {
		return nil, err
	}
	if err = requireTier(req.TierID); err != nil {
		return nil, err
	}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {

		tier, gerr := s.model.GetTierTx(ctx, tx, req.ProjectID, req.TierID)
		if gerr != nil {
			return gerr
		}
		if uerr := s.model.UpsertManualTx(ctx, tx, req.ProjectID, req.UserID, req.TierID); uerr != nil {
			return uerr
		}
		row, rerr := s.model.GetAssignmentTx(ctx, tx, req.ProjectID, req.UserID)
		if rerr != nil {
			return rerr
		}
		res = toAssignmentResp(row, tier.Name)
		return nil
	})
	if isNotFound(err) {
		return nil, tierNotFound(req.TierID)
	}
	if err != nil {
		return nil, err
	}
	logger.Scene(errScene).
		With("projectId", req.ProjectID).With("userId", req.UserID).With("tierId", req.TierID).
		Info("会员归属已手工指定（自动重算不再覆盖）")
	return res, nil
}

func (s *Service) UnlockManual(ctx context.Context, req *membershipdto.UnlockManualReq) (err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return err
	}
	if err = requireUser(req.UserID); err != nil {
		return err
	}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {

		if _, gerr := s.model.GetAssignmentTx(ctx, tx, req.ProjectID, req.UserID); gerr != nil {
			return gerr
		}
		n, uerr := s.model.UnlockManualTx(ctx, tx, req.ProjectID, req.UserID)
		if uerr != nil {
			return uerr
		}
		if n == 0 {
			return membershipenums.ErrDetail(membershipenums.ErrManualNotLocked,
				formatUser(req.UserID))
		}
		return nil
	})
	if isNotFound(err) {
		return membershipenums.ErrDetail(membershipenums.ErrNotFound, formatUser(req.UserID))
	}
	if err != nil {
		return err
	}
	logger.Scene(errScene).
		With("projectId", req.ProjectID).With("userId", req.UserID).
		Info("会员归属已解除手工锁定（下次日结按消费额重算）")
	return nil
}

func mergeTierIDs(single int64, list []int64) []int64 {
	var out []int64
	seen := make(map[int64]struct{}, len(list)+1)
	if single > 0 {
		seen[single] = struct{}{}
		out = append(out, single)
	}
	for _, v := range list {
		if v <= 0 {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func (s *Service) ListAssignments(ctx context.Context, req *membershipdto.ListAssignmentsReq) (list []*membershipdto.AssignmentResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	page, size := normalizePage(req.Page, req.Size)
	tierIDs := mergeTierIDs(req.TierID, req.TierIDs)
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		rows, lerr := s.model.ListAssignmentsTx(ctx, tx, req.ProjectID, tierIDs, req.Source, req.UserID, page, size)
		if lerr != nil {
			return lerr
		}

		tiers, terr := s.model.ListTiersTx(ctx, tx, req.ProjectID)
		if terr != nil {
			return terr
		}
		list = make([]*membershipdto.AssignmentResp, 0, len(rows))
		for _, row := range rows {
			list = append(list, toAssignmentResp(row, tierNameOf(tiers, row.TierID)))
		}
		return nil
	})
	return list, err
}

// ListAssignmentsPage 在同一事务快照内完成计数、页码夹页与本页取数。
func (s *Service) ListAssignmentsPage(ctx context.Context, req *membershipdto.ListAssignmentsReq) (res *membershipdto.AssignmentPageResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	page, size := normalizePage(req.Page, req.Size)
	tierIDs := mergeTierIDs(req.TierID, req.TierIDs)
	res = &membershipdto.AssignmentPageResp{Items: []*membershipdto.AssignmentResp{}, Page: 1, Size: size}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		total, cerr := s.model.CountAssignmentsTx(ctx, tx, req.ProjectID, tierIDs, req.Source, req.UserID)
		if cerr != nil {
			return cerr
		}
		res.Total = total
		if total == 0 {
			return nil
		}
		res.Page = pagination.ClampPage(page, size, total)
		rows, lerr := s.model.ListAssignmentsTx(ctx, tx, req.ProjectID, tierIDs, req.Source, req.UserID, res.Page, size)
		if lerr != nil {
			return lerr
		}
		tiers, terr := s.model.ListTiersTx(ctx, tx, req.ProjectID)
		if terr != nil {
			return terr
		}
		res.Items = make([]*membershipdto.AssignmentResp, 0, len(rows))
		for _, row := range rows {
			res.Items = append(res.Items, toAssignmentResp(row, tierNameOf(tiers, row.TierID)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) CountAssignments(ctx context.Context, req *membershipdto.CountAssignmentsReq) (total int64, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return 0, err
	}
	tierIDs := mergeTierIDs(req.TierID, req.TierIDs)
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		var cerr error
		total, cerr = s.model.CountAssignmentsTx(ctx, tx, req.ProjectID, tierIDs, req.Source, req.UserID)
		return cerr
	})
	return total, err
}

func formatUser(userID uint64) string {
	return fmt.Sprintf("user_id=%d", userID)
}

const (
	recalcInterval = 24 * time.Hour

	recalcBatchSize = 500

	recalcTimeout = 30 * time.Minute
)

func (s *Service) RecalcProject(ctx context.Context, req *membershipdto.RecalcProjectReq) (res *membershipdto.RecalcResult, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	return s.recalcProject(ctx, req.ProjectID)
}

func (s *Service) recalcProject(ctx context.Context, projectID string) (res *membershipdto.RecalcResult, err error) {
	if s.purchases == nil {

		return nil, membershipenums.Err(membershipenums.ErrRecalcUnavailable)
	}

	totals, terr := s.purchases.SpentTotalsByUser(ctx, projectID)
	if terr != nil {
		return nil, terr
	}

	var tiers []*membershipmodel.TierEntity
	if lerr := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var ierr error
		tiers, ierr = s.model.ListTiersTx(ctx, tx, projectID)
		return ierr
	}); lerr != nil {
		return nil, lerr
	}
	defaultTier := pickDefaultTier(tiers)
	if defaultTier == nil {

		return nil, membershipenums.ErrDetail(membershipenums.ErrDefaultTierMissing, projectID)
	}

	result := &membershipdto.RecalcResult{Scanned: len(totals)}

	batch := make([]recalcCandidate, 0, recalcBatchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		changed, skipped, ferr := s.applyRecalcBatch(ctx, projectID, batch)
		if ferr != nil {
			return ferr
		}
		result.Changed += changed
		result.Skipped += skipped
		batch = batch[:0]
		return nil
	}

	userIDs := make([]uint64, 0, len(totals))
	for userID := range totals {
		userIDs = append(userIDs, userID)
	}
	sort.Slice(userIDs, func(i, j int) bool { return userIDs[i] < userIDs[j] })
	for _, userID := range userIDs {
		tier := resolveSpendTier(tiers, defaultTier, totals[userID])
		batch = append(batch, recalcCandidate{userID: userID, tierID: tier.ID})
		if len(batch) >= recalcBatchSize {
			if ferr := flush(); ferr != nil {
				return nil, ferr
			}
		}
	}
	if ferr := flush(); ferr != nil {
		return nil, ferr
	}
	return result, nil
}

type recalcCandidate struct {
	userID uint64
	tierID int64
}

func (s *Service) applyRecalcBatch(ctx context.Context, projectID string, batch []recalcCandidate) (changed, skipped int, err error) {
	err = s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		for _, item := range batch {

			ok, uerr := s.model.UpsertAutoTx(ctx, tx, projectID, item.userID, item.tierID)
			if uerr != nil {
				return uerr
			}
			if ok {
				changed++
			} else {
				skipped++
			}
		}
		return nil
	})
	return changed, skipped, err
}

func resolveSpendTier(tiers []*membershipmodel.TierEntity, defaultTier *membershipmodel.TierEntity, spent int64) *membershipmodel.TierEntity {
	if tier := selectTierBySpend(tiers, spent); tier != nil {
		return tier
	}
	return defaultTier
}

func (s *Service) RecalcReady() bool {
	if s == nil {
		return false
	}
	return s.purchases != nil
}

func (s *Service) RecalcAllProjects(ctx context.Context) (total *membershipdto.RecalcResult, err error) {
	total = &membershipdto.RecalcResult{}
	if s.purchases == nil {
		return total, membershipenums.Err(membershipenums.ErrRecalcUnavailable)
	}
	if s.projects == nil {
		return total, membershipenums.Err(membershipenums.ErrProjectRequired)
	}
	projectIDs, perr := s.projects.ListProjectIDs(ctx)
	if perr != nil {
		return total, perr
	}
	var lastErr error
	for _, pid := range projectIDs {
		res, rerr := s.recalcProject(ctx, pid)
		if rerr != nil {
			lastErr = rerr
			logger.Scene(errScene).With("projectId", pid).Error(rerr, "会员归属重算失败（该工程已跳过）")
			continue
		}
		total.Scanned += res.Scanned
		total.Changed += res.Changed
		total.Skipped += res.Skipped
	}
	return total, lastErr
}

// StartRecalcScheduler 启动会员归属日结；返回的 stop 取消循环并等待在途一轮结束。
//
// ctx 是进程/装配级上下文：收尾时先 cancel，再 stop 等待，最后关数据库。
// 每轮超时从父 ctx 派生，取消后不再启动新轮。
func (s *Service) StartRecalcScheduler(ctx context.Context) func() {
	if utils.IsTestProcess() {
		return func() {}
	}
	if s == nil {
		return func() {}
	}
	if s.purchases == nil {
		logger.Scene(errScene).Warn(
			"会员归属日结未启动：消费额批量只读端口（membershipcontract.PurchaseSource）尚未注入，" +
				"归属重算整体不可用（启动层构造会员服务时传入订单的 PurchaseSource 后日结才会启动）")
		return func() {}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// 停止句柄归实例持有：重复 Start 返回同一幂等句柄，不会启动第二个循环。
	s.recalcMu.Lock()
	defer s.recalcMu.Unlock()
	if s.recalcStop != nil {
		return s.recalcStop
	}

	s.recalcStop = startRecalcLoop(ctx, recalcInterval, s.runRecalcRound)
	return s.recalcStop
}

// runRecalcRound 是日结的一轮业务：每轮超时由循环原语从父 ctx 派生。
func (s *Service) runRecalcRound(runCtx context.Context) {
	res, err := s.RecalcAllProjects(runCtx)
	if err != nil {
		logger.Scene(errScene).Error(err, "会员归属日结执行失败（部分工程已跳过）")
	}
	logger.Scene(errScene).
		With("scanned", res.Scanned).With("changed", res.Changed).With("skipped", res.Skipped).
		Info("会员归属日结完成")
}

// startRecalcLoop 启动可等待的日结循环：返回的 stop 取消循环并等待在途一轮结束。
//
// 循环 ctx 从应用 ctx 派生：父 ctx 取消后不再启动新轮；
// stop 只等任务真正退出，不因 ctx 已取消而提前返回（调用方之后才关数据库）。
func startRecalcLoop(ctx context.Context, interval time.Duration, round func(context.Context)) func() {
	if interval <= 0 {
		interval = recalcInterval
	}
	loopCtx, cancelLoop := context.WithCancel(ctx)
	wait := lifecycle.PeriodicTask{
		Interval: interval,
		Timeout:  recalcTimeout,
		Round:    round,
	}.Start(loopCtx)

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() {
			cancelLoop()
			wait()
		})
	}
}
