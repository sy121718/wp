package presentationservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/internal/builder/publish"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	pendingReceiptConvergeBatch = 20
	// 未切换的前驱先留出独立登记窗口。超时只允许在锁内撤销，并不替代锁内状态校验。
	rollbackReceiptWindow = 5 * time.Second

	pendingReceiptConvergeMaxBatches = 50

	pendingReceiptStartupMaxBatches = 0

	pendingReceiptConvergeInterval = time.Minute

	pendingReceiptConvergeTimeout = 2 * time.Minute

	pendingReceiptStartupTimeout = 5 * time.Minute

	convergeRequeueCooldown = 5 * time.Minute
)

var presentationReceiptActions = []string{

	presentationReceiptAction,
	activateCommittedDetail,
	pubcontract.ReceiptActionRollback,

	pubcontract.ReceiptActionDeactivate,

	pubcontract.ReceiptActionUpdateURL,
}

func isPresentationReceiptAction(action string) bool {
	for _, known := range presentationReceiptActions {
		if known == action {
			return true
		}
	}
	return false
}

type pendingReceiptConvergeResult struct {
	claimed    int
	completed  int
	rolledBack int
	failed     int
	batches    int
}

func (r pendingReceiptConvergeResult) converged() int { return r.completed + r.rolledBack }

func (s *Service) ConvergePendingReceipts(ctx context.Context) (converged int, err error) {
	res, claimErr, itemErrs := s.convergePendingReceipts(ctx, pendingReceiptConvergeMaxBatches)
	wDone, wErr := 0, error(nil)
	if s.targets != nil {
		wDone, wErr = s.targets.ConvergePendingWithdrawals(ctx)
	}
	allErrs := append([]error{claimErr, wErr}, itemErrs...)
	return res.converged() + wDone, errors.Join(allErrs...)
}

func (s *Service) RecoverPendingPublications(ctx context.Context) (recovered, rolledBack int, err error) {
	res, claimErr, _ := s.convergePendingReceipts(ctx, pendingReceiptStartupMaxBatches)
	wDone, wErr := 0, error(nil)
	if s.targets != nil {
		wDone, wErr = s.targets.ConvergePendingWithdrawals(ctx)
	}
	return res.completed + wDone, res.rolledBack, errors.Join(claimErr, wErr)
}

func (s *Service) convergePendingReceipts(ctx context.Context, maxBatches int) (res pendingReceiptConvergeResult, claimErr error, itemErrs []error) {

	if s == nil || s.routes == nil || s.publication == nil {
		return res, nil, nil
	}
	start := time.Now()

	s.converging.Add(1)
	defer s.converging.Add(-1)

	touched := make(map[string]string)

	lastBatch := ""
	for batch := 0; maxBatches <= 0 || batch < maxBatches; batch++ {
		if cerr := ctx.Err(); cerr != nil {
			itemErrs = append(itemErrs, cerr)
			break
		}
		items, cerr := s.routes.ClaimPendingReceipts(ctx, &pubcontract.ReceiptsQueryReq{
			SourceType: pubcontract.ReceiptSourcePresentation,
			Actions:    presentationReceiptActions,
			Limit:      pendingReceiptConvergeBatch,
		})
		if cerr != nil {
			claimErr = cerr
			logger.Scene("publication").Error(cerr, "领取未结案的多语言发布回执失败（本轮收敛中止）")
			break
		}
		if len(items) == 0 {
			break
		}

		batchKey := presentationReceiptBatchKey(items)
		if batchKey == lastBatch {
			logger.Scene("publication").With("batch", batch).With("items", len(items)).
				Debug("多语言发布回执收敛：本批与上一批完全相同（本轮无进展，收手等下一轮）")
			break
		}
		lastBatch = batchKey
		res.claimed += len(items)
		res.batches++
		handled, failed := 0, 0
		seen := make(map[string]bool)
		for _, item := range items {

			if item.SourceType != pubcontract.ReceiptSourcePresentation || !isPresentationReceiptAction(item.Action) {
				continue
			}
			handled++
			var done bool
			var rerr error
			if item.BatchID != "" || item.BatchSize != 0 {
				if seen[item.BatchID] {
					continue
				}
				seen[item.BatchID] = true
				completed, replaced, err := s.applyDetailBatch(ctx, item.BatchID)
				if err == nil {
					res.completed += completed
					res.rolledBack += replaced
					continue
				}
				rerr = err
			} else {
				switch item.Action {
				case activateCommittedDetail:
					done, rerr = s.applyCommittedDetail(ctx, item)
				case pubcontract.ReceiptActionUpdateURL:
					done, rerr = s.replayOldPathReceipt(ctx, item)
				case pubcontract.ReceiptActionDeactivate:
					done, rerr = s.recoverDeactivateReceipt(ctx, item)
				case pubcontract.ReceiptActionRollback:
					done, rerr = s.recoverArtifactRollback(ctx, item)
					if errors.Is(rerr, errRollbackDeferred) {
						continue
					}
				default:
					done, rerr = s.recoverOneReceipt(ctx, item)
				}
			}
			if rerr != nil {
				failed++
				logger.Scene("publication").With("receiptId", item.ID).With("action", item.Action).
					With("path", item.Path).Error(rerr, "多语言发布回执收敛失败（保留 pending，下一轮重试）")
				itemErrs = append(itemErrs, fmt.Errorf("回执 %s(%s): %w", item.ID, item.Action, rerr))
				continue
			}
			// 单语言回滚已经按前驱补账；不能把恢复的历史版本当成未完成的多语言构建。
			if item.Action != pubcontract.ReceiptActionRollback && item.Action != activateCommittedDetail {
				touched[item.SourceID] = item.ProjectID
			}
			if done {
				res.completed++
			} else {
				res.rolledBack++
			}
		}
		res.failed += failed

		if failed > 0 {
			break
		}

		if handled == 0 {
			break
		}
	}

	for instanceID, projectID := range touched {
		if ctx.Err() != nil {
			break
		}
		s.convergeInstanceBatch(ctx, projectID, instanceID)
	}
	s.lastConvergeAt.Store(time.Now().Unix())
	s.logPendingReceiptConverge(res, time.Since(start))
	return res, claimErr, itemErrs
}

func presentationReceiptBatchKey(items []pubcontract.PendingReceiptResp) string {
	if len(items) == 0 {
		return ""
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

func (s *Service) logPendingReceiptConverge(res pendingReceiptConvergeResult, cost time.Duration) {
	publish.LogReceiptConverge(publish.ReceiptConvergeLog{
		SourceType: pubcontract.ReceiptSourcePresentation,
		Claimed:    res.claimed, Converged: res.converged(), Completed: res.completed,
		RolledBack: res.rolledBack, Failed: res.failed, Batches: res.batches, Cost: cost,
		WarnMsg:  "多语言发布回执收敛完成（有仍未成功的行，保留 pending 等待下一轮）",
		InfoMsg:  "多语言发布回执收敛完成",
		DebugMsg: "多语言发布回执收敛空转（没有未结案的回执）",
	})
}

func (s *Service) NotifyPendingReceipt() {
	if s == nil || s.convergeWake == nil || s.converging.Load() > 0 {
		return
	}
	select {
	case s.convergeWake <- struct{}{}:
	default:
	}
}

func (s *Service) countPendingReceipts(ctx context.Context) (int64, error) {
	n, err := s.routes.CountPendingReceipts(ctx, &pubcontract.ReceiptsQueryReq{
		SourceType: pubcontract.ReceiptSourcePresentation,
		Actions:    presentationReceiptActions,
	})
	if err != nil {
		return 0, err
	}
	if s.targets != nil {
		wn, werr := s.routes.CountPendingReceipts(ctx, &pubcontract.ReceiptsQueryReq{
			SourceType: pubcontract.ReceiptSourceProject,
			Actions:    []string{pubcontract.ReceiptActionWithdrawTarget},
		})
		if werr != nil {
			return 0, werr
		}
		n += wn
	}
	return n, nil
}

func (s *Service) listReceiptSummaryItems(ctx context.Context) ([]publish.ReceiptSummaryItem, error) {
	items, err := s.routes.ListPendingReceipts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]publish.ReceiptSummaryItem, len(items))
	for i, it := range items {
		out[i] = publish.ReceiptSummaryItem{SourceType: it.SourceType, Action: it.Action, CreatedAt: it.CreatedAt}
	}
	return out, nil
}

func (s *Service) PendingReceiptStatus(ctx context.Context) (pending int64, lastConvergeAt time.Time, err error) {
	if s == nil || s.routes == nil {
		return 0, time.Time{}, nil
	}
	return publish.PendingReceiptStatus(ctx, s.countPendingReceipts, s.lastConvergeAt.Load())
}

func (s *Service) PendingReceiptBacklog(ctx context.Context) (pending int64, oldestAge time.Duration, lastConvergeAt time.Time, err error) {
	if s == nil || s.routes == nil {
		return 0, 0, time.Time{}, nil
	}
	pending, oldestAge, lastConvergeAt, err = publish.PendingReceiptBacklog(ctx, s.countPendingReceipts, s.listReceiptSummaryItems,
		pubcontract.ReceiptSourcePresentation, isPresentationReceiptAction, s.lastConvergeAt.Load(),
		"读取最老未结案的多语言发布回执失败（积压条数仍可用，年龄暂缺）")
	if err == nil && s.targets != nil && pending > 0 {
		if _, wAge, _, werr := publish.PendingReceiptBacklog(ctx, func(ctx context.Context) (int64, error) {
			return s.routes.CountPendingReceipts(ctx, &pubcontract.ReceiptsQueryReq{
				SourceType: pubcontract.ReceiptSourceProject,
				Actions:    []string{pubcontract.ReceiptActionWithdrawTarget},
			})
		}, s.listReceiptSummaryItems,
			pubcontract.ReceiptSourceProject, func(action string) bool { return action == pubcontract.ReceiptActionWithdrawTarget },
			s.lastConvergeAt.Load(),
			"读取最老未结案的撤回回执失败（积压条数仍可用，年龄暂缺）"); werr == nil && wAge > oldestAge {
			oldestAge = wAge
		}
	}
	return pending, oldestAge, lastConvergeAt, err
}

func StartPendingReceiptConvergenceScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() {
		return func() {}
	}
	return startPendingReceiptConvergenceScheduler(ctx, svc, pendingReceiptConvergeInterval)
}

func StartPendingReceiptConvergenceSchedulerWithInterval(ctx context.Context, svc *Service, interval time.Duration) func() {
	return startPendingReceiptConvergenceScheduler(ctx, svc, interval)
}

func startPendingReceiptConvergenceScheduler(ctx context.Context, svc *Service, interval time.Duration) func() {
	if svc == nil {
		return func() {}
	}
	return publish.StartReceiptConvergenceScheduler(ctx,
		interval, pendingReceiptConvergeInterval, pendingReceiptStartupTimeout, pendingReceiptConvergeTimeout,
		svc.convergeWake,
		func(startupCtx context.Context) { _, _, _ = svc.RecoverPendingPublications(startupCtx) },
		func(convergeCtx context.Context) { _, _ = svc.ConvergePendingReceipts(convergeCtx) },
	)
}

const (
	presentationReceiptAction = pubcontract.ReceiptActionSwitchActive

	artifactLocatorKeyPrefix = "artifacts/"
)

func (s *Service) beginPublishReceipt(ctx context.Context, in beginReceiptInput) (receiptID string, err error) {
	if s.routes == nil {
		return "", nil
	}
	inst := in.inst
	id, berr := s.routes.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID:      inst.ProjectID,
		SiteID:         inst.SiteID,
		Path:           in.path,
		PresentationID: inst.ID,
		FromArtifactID: strings.TrimSpace(in.fromArtifactID),
		ToArtifactID:   in.toArtifactID,
		Lang:           in.lang,
		Action:         in.action,
		OldPath:        strings.TrimSpace(in.oldPath),
		OldPaths:       publish.NormalizePathList(in.oldPaths),
		Redirect:       in.redirect,

		CapturedInputVersion: in.capturedInputVersion,

		SuccessfulReceipts: in.successfulReceipts,

		FromReceiptID: in.fromReceiptID,
	})
	if berr != nil {
		logger.Scene("publication").With("instanceId", inst.ID).With("url", in.path).
			Error(berr, "多语言发布回执登记失败（不切换访问面）")
		return "", berr
	}
	return id, nil
}

func (s *Service) completePublishReceipt(ctx context.Context, receiptID string) error {
	if s == nil || s.routes == nil || strings.TrimSpace(receiptID) == "" {
		return nil
	}
	return s.routes.CompletePublishReceipt(ctx, receiptID)
}

func (s *Service) abortPublishReceipt(ctx context.Context, receiptID, reason string) {
	if s == nil || s.routes == nil || strings.TrimSpace(receiptID) == "" {
		return
	}
	if err := s.routes.AbortPublishReceipt(ctx, receiptID); err != nil {
		logger.Scene("publication").With("receiptId", receiptID).
			Error(err, "多语言发布回执结案失败（"+reason+"）")
	}
}

func (s *Service) allowConvergeRequeue(instanceID string, now time.Time) bool {
	if s == nil || strings.TrimSpace(instanceID) == "" {
		return false
	}
	nowNano := now.UnixNano()
	if prev, ok := s.convergeRequeueAt.Load(instanceID); ok {
		if prevNano, isInt := prev.(int64); isInt && nowNano-prevNano < int64(convergeRequeueCooldown) {
			return false
		}
	}
	s.convergeRequeueAt.Store(instanceID, nowNano)
	return true
}

func (s *Service) convergeInstanceBatch(ctx context.Context, projectID, instanceID string) {
	inst, ierr := s.locateInstanceForReceipt(ctx, projectID, instanceID)
	if ierr != nil {
		return
	}
	if s.batchConverged(ctx, inst) {
		s.convergeRequeueAt.Delete(instanceID)
		return
	}
	if s.buildQueue != nil && !s.allowConvergeRequeue(instanceID, time.Now()) {
		logger.Scene("publication").With("instanceId", instanceID).
			Warn("实例近期已触发过批次收敛重建，跳过高频重复入队（保持 stale 等待冲突解决或冷却后重试）")
		return
	}
	s.markBatchUnconverged(ctx, inst, errors.New("多语言发布批次未收敛（启动恢复重跑一次）"))
	if s.buildQueue != nil {
		if qerr := s.buildQueue.EnqueuePresentationBuild(ctx, instanceID, projectID); qerr != nil {
			logger.Scene("publication").With("instanceId", instanceID).
				Error(qerr, "启动恢复入队重建失败（实例保持 stale）")
		}
		return
	}
	if rerr := s.RebuildInstance(ctx, instanceID); rerr != nil {
		logger.Scene("publication").With("instanceId", instanceID).
			Error(rerr, "启动恢复重建失败（实例保持 stale）")
		return
	}
	logger.Scene("publication").With("instanceId", instanceID).
		Info("启动恢复：多语言发布批次已收敛")
}

func (s *Service) batchConverged(ctx context.Context, inst *presentationmodel.InstanceEntity) bool {

	langs, lerr := s.publishLangsOf(ctx, inst.ProjectID)
	if lerr != nil {
		logger.Scene("publication").With("instanceId", inst.ID).
			Error(lerr, "读取站点语言清单失败，跳过本轮批次收敛判定（不宣称收敛，下轮重来）")
		return true
	}
	if len(langs) == 0 {
		return true
	}
	pubs, perr := s.m.ListPublications(ctx, inst.ID)
	if perr != nil {
		logger.Scene("publication").With("instanceId", inst.ID).
			Error(perr, "读取语言账本失败，跳过批次收敛判定")
		return true
	}
	byLang := make(map[string]string, len(pubs))
	for _, pub := range pubs {
		if pub.ArtifactID != nil && strings.TrimSpace(*pub.ArtifactID) != "" {
			byLang[pub.Lang] = *pub.ArtifactID
		}
	}
	defaultLang := projectcontract.DefaultLocale(ctx, s.project, inst.ProjectID)
	primary := byLang[defaultLang]
	if primary == "" {
		primary = byLang[langs[0]]
	}
	for _, lang := range langs {
		if byLang[lang] == "" {
			return false
		}
	}
	if primary == "" || inst.ActiveArtifactID == nil || *inst.ActiveArtifactID != primary {
		return false
	}
	return !inst.Stale
}

var errRollbackDeferred = errors.New("回滚尚在登记窗口或已由其他请求处理")

// 回滚只能补已经发生的 FS 切换，不能重新激活历史产物或跨到实例的新工程。
func (s *Service) recoverArtifactRollback(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	var done bool
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		inst, err := s.m.LockInstanceForActivationTx(ctx, tx, item.ProjectID, item.SourceID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s.routes.AbortRollbackReceiptTx(ctx, tx, item.SourceID, item.ID)
		}
		if err != nil {
			return err
		}
		pending, err := s.routes.LockRollbackReceiptTx(ctx, tx, inst.ID, item.ID)
		if err != nil {
			return err
		}
		if pending == nil {
			return errRollbackDeferred
		}
		item = *pending
		abort := func() error { return s.routes.AbortRollbackReceiptTx(ctx, tx, inst.ID, item.ID) }
		if item.ProjectID != inst.ProjectID || item.SiteID != inst.SiteID {
			return abort()
		}
		rows, err := s.m.ListPublicationsTx(tx, inst.ID)
		if err != nil {
			return err
		}
		current := publicationForLang(rows, item.Lang)
		if current == nil || current.ActivePath != item.Path || current.ArtifactID == nil {
			return abort()
		}
		owner := receiptIDText(current.ReceiptID)
		if owner == item.ID && *current.ArtifactID == item.ToArtifactID {
			done = true // 业务事务已提交，可能只有结案失败；不重复写路由或重置时间。
			return nil
		}
		if owner != item.FromReceiptID || *current.ArtifactID != item.FromArtifactID {
			return abort() // 即使后来又发布了相同字节，也不能夺回它的回执。
		}
		var hash string
		if err := s.withPath(inst.SiteID+":"+item.Path, func() error {
			scopedPub, perr := publish.PublicationStoreForSpace(publish.ActiveRoot(), inst.SiteID)
			if perr != nil {
				return perr
			}
			active, _, err := scopedPub.ActiveArtifact(s.store, item.Path)
			if err != nil {
				return err
			}
			if !rollbackTargetMatches(active, item.ProjectID, inst.ID, item.Lang) || active.CanonicalPath != item.Path {
				return nil
			}
			if active.Hash == current.ArtifactHash {
				createdAt, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
				if err != nil {
					return err
				}
				if time.Now().Before(createdAt.Add(rollbackReceiptWindow)) {
					return errRollbackDeferred
				}
				return nil
			}
			if err := s.reverifyOldPathOwnershipTx(ctx, tx, inst, item.Path); err != nil {
				if errors.Is(err, errOldPathFSTargetForeign) {
					return nil
				}
				return err
			}
			hash = active.Hash
			return nil
		}); err != nil {
			return err
		}
		if hash == "" {
			return abort()
		}
		art, err := s.m.GetArtifactByHashTx(tx, inst.ID, hash)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return abort()
		}
		if err != nil {
			return err
		}
		if art.ID != item.ToArtifactID {
			return abort()
		}
		done = true
		return s.applyArtifactRollbackTx(ctx, tx, inst, item.FromArtifactID, item.CapturedInputVersion, presentationmodel.PublicationRecord{
			PresentationID: inst.ID, Lang: item.Lang, ActivePath: item.Path, ArtifactID: art.ID,
			ArtifactHash: hash, ReceiptID: item.ID, PublishedAt: time.Now().UTC(),
		})
	})
	if err != nil {
		return false, err // 读盘或补账失败均保留 pending，下轮重试。
	}
	if done {
		return true, s.completePublishReceipt(ctx, item.ID)
	}
	return false, nil
}

func (s *Service) recoverOneReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	inst, ierr := s.locateInstanceForReceipt(ctx, item.ProjectID, item.SourceID)
	if ierr != nil {
		s.abortPublishReceipt(ctx, item.ID, "实例不存在")
		return false, nil
	}
	expectedHash, herr := s.artifactHashByID(ctx, item.ToArtifactID)
	if herr != nil || expectedHash == "" {
		s.abortPublishReceipt(ctx, item.ID, "回执记录的产物行不存在")
		return false, nil
	}

	if !s.receiptPathStillCurrent(ctx, inst, item) {
		logger.Scene("publication").With("instanceId", inst.ID).With("url", item.Path).
			Warn("未结案的多语言发布回执路径已过期，标记回滚")
		s.abortPublishReceipt(ctx, item.ID, "回执路径已非该语言的当前访问路径")
		return false, nil
	}

	actualHash := s.activeArtifactHashForSite(inst.SiteID, item.Path)
	if actualHash != expectedHash {
		ledgerCommitted, lerr := s.receiptLedgerCommitted(ctx, inst.ID, item.Lang, item.ID, expectedHash)
		if lerr != nil {
			return false, lerr
		}
		if !ledgerCommitted {
			logger.Scene("publication").With("instanceId", inst.ID).With("url", item.Path).
				With("actual", actualHash).With("expected", expectedHash).
				Warn("未结案的多语言发布回执判定为「未生效」，标记回滚")
			s.abortPublishReceipt(ctx, item.ID, "访问面未指向本次产物")
			return false, nil
		}
		// 先账本后切链：数据库账本已提交但磁盘软链未切换（或切换中途失败），由收敛补齐访问面。
		if aerr := s.activate(inst, item.Path, builtArtifact{Hash: expectedHash, Loc: publish.ArtifactLocator(expectedHash)}); aerr != nil {
			logger.Scene("publication").With("instanceId", inst.ID).With("url", item.Path).
				Error(aerr, "未结案回执补切换访问面失败，保留 pending 继续收敛")
			return false, aerr
		}
		if s.activeArtifactHashForSite(inst.SiteID, item.Path) != expectedHash {
			return false, fmt.Errorf("访问面未指向回执 %s 的产物", item.ID)
		}
	}

	var converged bool
	txErr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		locked, lerr := s.m.LockInstanceForActivationTx(ctx, tx, inst.ProjectID, inst.ID)
		if lerr != nil {
			return lerr
		}
		*inst = *locked

		captured := capturedInputVersionOf(item)
		versionMoved := captured > 0 && captured != locked.InputVersion
		superseded := s.langLedgerSupersededTx(ctx, tx, inst.ID, item)
		if versionMoved || superseded {

			return s.convergeSupersededAttemptTx(ctx, tx, inst, item, expectedHash, versionMoved, superseded)
		}

		if rerr := s.registerRouteTx(ctx, tx, inst, item.Path, item.ToArtifactID); rerr != nil {
			return rerr
		}

		if merr := s.m.MarkPublishedLangTx(tx, presentationmodel.PublicationRecord{
			PresentationID: inst.ID, Lang: strings.TrimSpace(item.Lang), ActivePath: item.Path,
			ArtifactID: item.ToArtifactID, ArtifactHash: expectedHash,
			ReceiptID: strings.TrimSpace(item.ID), PublishedAt: time.Now().UTC(),
		}); merr != nil {
			return merr
		}
		converged = true
		return nil
	})
	if txErr != nil {

		return false, txErr
	}
	if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
		return false, cerr
	}
	if converged {
		logger.Scene("publication").With("instanceId", inst.ID).With("url", item.Path).
			Info("多语言发布在失败/崩溃前已切换访问面，已补齐路由登记与语言账本")
	}
	return true, nil
}

// receiptLedgerCommitted 判断该回执是否已在数据库语言账本中落定（先账本后切链的判定）。
func (s *Service) receiptLedgerCommitted(ctx context.Context, instID, lang, receiptID, expectedHash string) (bool, error) {
	if s == nil || s.m == nil {
		return false, nil
	}
	pub, err := s.m.GetPublication(ctx, instID, strings.TrimSpace(lang))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if pub == nil {
		return false, nil
	}
	return strings.TrimSpace(derefString(pub.ReceiptID)) == strings.TrimSpace(receiptID) &&
		strings.TrimSpace(pub.ArtifactHash) == strings.TrimSpace(expectedHash), nil
}

func (s *Service) replayOldPathReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	return s.runOldPathDisposal(ctx, item, "", nil)
}

type oldPathOutcome int

const (
	oldPathRetry oldPathOutcome = iota

	oldPathAbandon

	oldPathExecute
)

func (s *Service) runOldPathDisposal(ctx context.Context, item pubcontract.PendingReceiptResp,
	artifactID string, fastPathReceipts map[string]string) (bool, error) {
	if s == nil || s.publication == nil {
		return false, nil
	}

	newPath := strings.TrimSpace(item.Path)
	oldPaths := receiptOldPaths(item)
	if len(oldPaths) == 0 || newPath == "" {
		s.abortPublishReceipt(ctx, item.ID, "旧路径处置回执缺少旧/新路径事实")
		return false, nil
	}
	inst, ierr := s.locateInstanceForReceipt(ctx, item.ProjectID, item.SourceID)
	if ierr != nil {
		s.abortPublishReceipt(ctx, item.ID, "实例不存在")
		return false, nil
	}

	links := fastPathReceipts
	if len(links) == 0 {
		links = item.SuccessfulReceipts
	}
	if len(links) == 0 {
		logger.Scene("publication").With("instanceId", inst.ID).With("receiptId", item.ID).
			Warn("旧路径处置回执没有关联的成功回执，无法证明激活成功（保留 pending 不处置）")
		return false, errOldPathWithoutSuccessEvidence
	}

	var (
		outcome  = oldPathRetry
		earlyErr error
	)
	txErr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		locked, lerr := s.m.LockInstanceForActivationTx(ctx, tx, inst.ProjectID, inst.ID)
		if lerr != nil {
			if errors.Is(lerr, gorm.ErrRecordNotFound) {

				outcome = oldPathAbandon
				return nil
			}
			return lerr
		}

		owned := make(map[string]string, len(links))
		for lang := range links {
			got, gerr := s.m.PublishedReceiptIDTx(tx, locked.ID, lang)
			if gerr != nil {
				return gerr
			}
			owned[lang] = got
		}
		verdict, verr := s.routes.ReceiptAttemptVerdictTx(ctx, tx, links, owned)
		if verr != nil {
			return verr
		}
		switch verdict {
		case pubcontract.ReceiptAttemptSucceeded:

		case pubcontract.ReceiptAttemptFailed:

			outcome = oldPathAbandon
			return nil
		default:

			outcome = oldPathRetry
			return nil
		}

		idVerdict, yerr := s.receiptIdentityVerdictTx(ctx, tx, locked.ID, item, links)
		if yerr != nil {
			return yerr
		}
		switch idVerdict {
		case receiptIdentityOwned, receiptIdentityCurrent:

		case receiptIdentitySuperseded:
			logger.Scene("publication").With("instanceId", locked.ID).With("receiptId", item.ID).
				Warn("旧路径处置意图已被后来的成功 attempt 取代，结案不处置")
			outcome = oldPathAbandon
			return nil
		default:

			logger.Scene("publication").With("instanceId", locked.ID).With("receiptId", item.ID).
				Warn("旧路径处置意图的身份事实无法判定（保留 pending）")
			outcome = oldPathRetry
			return nil
		}

		wantLogical := pipeline.LogicalPathOf(ctx, s.project, locked.ProjectID, newPath)
		current := pipeline.LogicalPathOf(ctx, s.project, locked.ProjectID, locked.URLPath)
		if current != wantLogical && current != newPath {
			logger.Scene("publication").With("instanceId", locked.ID).With("wanted", newPath).
				With("current", current).
				Warn("旧路径处置回执的目标路径已过期，结案不再重放")
			outcome = oldPathAbandon
			return nil
		}

		if derr := s.disposeOldPathsTx(ctx, tx, locked, oldPaths, newPath,
			firstNonEmpty(artifactID, strings.TrimSpace(item.ToArtifactID)), item.Redirect); derr != nil {
			earlyErr = derr
			outcome = oldPathRetry
			return nil
		}
		outcome = oldPathExecute
		return nil
	})
	if txErr != nil {
		return false, txErr
	}
	switch outcome {
	case oldPathAbandon:
		s.abortPublishReceipt(ctx, item.ID, "关联的激活回执未成功或目标已过期，旧路径处置不再执行")
		return false, nil
	case oldPathExecute:
		if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
			return false, cerr
		}
		logger.Scene("publication").With("instanceId", inst.ID).With("oldPaths", oldPaths).
			With("newPath", newPath).With("redirect", item.Redirect).
			Info("旧路径处置已在实体锁内执行并结案")
		return true, nil
	}
	if earlyErr != nil {
		logger.Scene("publication").With("instanceId", inst.ID).With("oldPaths", oldPaths).
			With("receiptId", item.ID).Error(earlyErr, "旧路径处置失败（保留 pending，下一轮重试）")
		return false, earlyErr
	}
	return false, errOldPathWithoutSuccessEvidence
}

type receiptIdentityVerdict int

const (
	receiptIdentityUnknown receiptIdentityVerdict = iota

	receiptIdentityOwned

	receiptIdentityCurrent

	receiptIdentitySuperseded
)

func (s *Service) receiptIdentityVerdictTx(ctx context.Context, tx *gorm.DB, instanceID string,
	item pubcontract.PendingReceiptResp, links map[string]string) (receiptIdentityVerdict, error) {
	langs := make([]string, 0, len(links))
	for lang := range links {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	if len(langs) == 0 {
		return receiptIdentityUnknown, nil
	}
	own := strings.TrimSpace(item.ID)
	fromRaw := item.FromReceiptID
	var from int64 = -1
	if v := strings.TrimSpace(fromRaw); v != "" {
		parsed, perr := strconv.ParseInt(v, 10, 64)
		if perr != nil || parsed < 0 {

			return receiptIdentityUnknown, nil
		}
		from = parsed
	}
	sawOwn, sawFrom, sawOther := false, false, false
	for _, lang := range langs {
		ledger, lerr := s.m.PublishedReceiptIDTx(tx, instanceID, lang)
		if lerr != nil {
			return receiptIdentityUnknown, lerr
		}
		ledger = strings.TrimSpace(ledger)
		switch {
		case ledger == "":

			continue
		case own != "" && ledger == own:
			sawOwn = true
		case links[lang] != "" && ledger == strings.TrimSpace(links[lang]):

			sawOwn = true
		case from >= 0 && ledger == strconv.FormatInt(from, 10):
			sawFrom = true
		case from == -1:

			ledgerArtifact, aerr := s.m.PublishedArtifactIDTx(tx, instanceID, lang)
			if aerr != nil {
				return receiptIdentityUnknown, aerr
			}
			if strings.TrimSpace(ledgerArtifact) != "" &&
				strings.TrimSpace(ledgerArtifact) != strings.TrimSpace(item.ToArtifactID) {
				sawOther = true
			} else {
				sawFrom = true
			}
		default:
			sawOther = true
		}
	}
	switch {
	case sawOther:

		return receiptIdentitySuperseded, nil
	case sawOwn:
		return receiptIdentityOwned, nil
	default:
		_ = sawFrom
		return receiptIdentityCurrent, nil
	}
}
