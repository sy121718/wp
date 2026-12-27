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
	if req.ExpiresAt != nil && !req.ExpiresAt.After(time.Now()) {
		return nil, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	if s.users == nil {
		return nil, membershipenums.Err(membershipenums.ErrRecalcUnavailable)
	}
	customer, uerr := s.users.GetBasic(ctx, req.UserID)
	if uerr != nil {
		return nil, uerr
	}
	if customer == nil {
		return nil, membershipenums.Err(membershipenums.ErrNotFound)
	}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		if _, e := s.model.AssessmentTiersTx(ctx, tx, req.ProjectID); e != nil {
			return e
		}
		// 对目标等级加 FOR UPDATE 锁，避免与 DeleteTier 并发形成 TOCTOU 产生孤儿归属。
		tier, gerr := s.model.GetTierTx(ctx, tx, req.ProjectID, req.TierID)
		if gerr != nil {
			return gerr
		}
		if uerr := s.model.UpsertManualTx(ctx, tx, req.ProjectID, req.UserID, req.TierID, req.ExpiresAt); uerr != nil {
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
		Info("会员等级已手工指定（未到期前保留）")
	return res, nil
}

func (s *Service) UnlockManual(ctx context.Context, req *membershipdto.UnlockManualReq) error {
	if err := requireProject(req.ProjectID); err != nil {
		return err
	}
	if err := requireUser(req.UserID); err != nil {
		return err
	}
	return s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		tiers, err := s.model.AssessmentTiersTx(ctx, tx, req.ProjectID)
		if err != nil {
			return err
		}
		def := pickDefaultTier(tiers)
		if def == nil {
			return membershipenums.Err(membershipenums.ErrDefaultTierMissing)
		}
		rows, err := s.model.LockAssignmentsTx(ctx, tx, req.ProjectID, []uint64{req.UserID})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return membershipenums.Err(membershipenums.ErrNotFound)
		}
		if rows[0].Source != membershipmodel.SourceManual {
			return membershipenums.Err(membershipenums.ErrManualNotLocked)
		}
		now := time.Now()
		stats, err := s.purchaseStats(ctx, tx, req.ProjectID, tiers, []uint64{req.UserID}, now)
		if err != nil {
			return err
		}
		if _, err = s.model.UnlockManualTx(ctx, tx, req.ProjectID, req.UserID); err != nil {
			return err
		}
		row := evaluateAssignment(req.ProjectID, req.UserID, tiers, def, stats, nil, now)
		_, err = s.model.UpsertAutoBatchTx(ctx, tx, []membershipmodel.AssignmentEntity{*row})
		return err
	})
}

func (s *Service) ListAssignments(ctx context.Context, req *membershipdto.ListAssignmentsReq) (list []*membershipdto.AssignmentResp, err error) {
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	page, size := pagination.NormalizePageParams(req.Page, req.Size, defaultPageSize, maxPageSize)
	tierIDs := utils.MergePositive(req.TierID, req.TierIDs)
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		rows, lerr := s.model.ListAssignmentsTx(ctx, tx, req.ProjectID, tierIDs, req.Source, req.UserID, pagination.PageOffset(page, size), size)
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
	page, size := pagination.NormalizePageParams(req.Page, req.Size, defaultPageSize, maxPageSize)
	tierIDs := utils.MergePositive(req.TierID, req.TierIDs)
	res = &membershipdto.AssignmentPageResp{Items: []*membershipdto.AssignmentResp{}, Page: 1, Size: size}
	err = s.model.TransactionScoped(ctx, req.ProjectID, func(tx *gorm.DB) error {
		total, cerr := s.model.CountAssignmentsTx(ctx, tx, req.ProjectID, tierIDs, req.Source, req.UserID)
		if cerr != nil {
			return cerr
		}
		res.Total = total
		res.Pagination = pagination.NewPage(total, page, size)
		res.Page = res.Pagination.Page
		if total == 0 {
			return nil
		}

		rows, lerr := s.model.ListAssignmentsTx(ctx, tx, req.ProjectID, tierIDs, req.Source, req.UserID, res.Pagination.Start-1, size)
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

func formatUser(userID uint64) string {
	return fmt.Sprintf("user_id=%d", userID)
}

const (
	recalcInterval = 24 * time.Hour

	recalcBatchSize = 500

	recalcTimeout = 30 * time.Minute
)

func (s *Service) RecalcProject(ctx context.Context, req *membershipdto.RecalcProjectReq) (res *membershipdto.RecalcResult, err error) {
	if req == nil {
		return nil, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	if err = requireProject(req.ProjectID); err != nil {
		return nil, err
	}
	return s.recalcProject(ctx, req.ProjectID)
}

func (s *Service) recalcProject(ctx context.Context, projectID string) (res *membershipdto.RecalcResult, err error) {
	result := &membershipdto.RecalcResult{}
	err = s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		tiers, err := s.model.AssessmentTiersTx(ctx, tx, projectID)
		if err != nil {
			return err
		}
		def := pickDefaultTier(tiers)
		if def == nil {
			return membershipenums.ErrDetail(membershipenums.ErrDefaultTierMissing, projectID)
		}
		now := time.Now()
		stats, err := s.purchaseStats(ctx, tx, projectID, tiers, nil, now)
		if err != nil {
			return err
		}
		existingIDs, err := s.model.AssignmentUserIDsTx(ctx, tx, projectID)
		if err != nil {
			return err
		}
		seen := map[uint64]bool{}
		for _, users := range stats {
			for id := range users {
				seen[id] = true
			}
		}
		for _, id := range existingIDs {
			seen[id] = true
		}
		ids := make([]uint64, 0, len(seen))
		for id := range seen {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		result.Scanned = len(ids)
		for start := 0; start < len(ids); start += recalcBatchSize {
			group := ids[start:min(start+recalcBatchSize, len(ids))]
			rows, err := s.model.LockAssignmentsTx(ctx, tx, projectID, group)
			if err != nil {
				return err
			}
			existing := make(map[uint64]membershipmodel.AssignmentEntity, len(rows))
			for _, row := range rows {
				existing[row.UserID] = row
			}
			batch := make([]membershipmodel.AssignmentEntity, 0, len(group))
			for _, id := range group {
				var old *membershipmodel.AssignmentEntity
				if found, ok := existing[id]; ok {
					copy := found
					old = &copy
				}
				row := evaluateAssignment(projectID, id, tiers, def, stats, old, now)
				if !assignmentChanged(old, row) {
					result.Skipped++
					continue
				}
				batch = append(batch, *row)
			}
			changed, err := s.model.UpsertAutoBatchTx(ctx, tx, batch)
			if err != nil {
				return err
			}
			if changed < len(batch) {
				// 并发新增了手工指派，未覆盖行记入 Skipped，不回滚整工程重算。
				result.Skipped += len(batch) - changed
			}
			result.Changed += changed
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) RecalcReady() bool {
	if s == nil {
		return false
	}
	return s.purchases != nil
}

func (s *Service) RecalcAllProjects(ctx context.Context) (total *membershipdto.RecalcResult, err error) {
	total = &membershipdto.RecalcResult{}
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
