package pageservice

import (
	"context"
	"errors"
	"fmt"
	pagecontract "go_wp/internal/module/page/contract"
	pagemodel "go_wp/internal/module/page/model"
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

func (s *Service) recoverSwitchActiveReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {

	expectedVersion := item.CapturedInputVersion
	page, perr := s.locatePageInProjects(ctx, item.SourceID)
	if perr != nil {
		s.abortPublishReceipt(ctx, item.ID, "页面不存在")
		return false, nil
	}
	expectedHash, herr := s.pageArtifactHashByID(ctx, item.ToArtifactID)
	if herr != nil || expectedHash == "" {

		s.abortPublishReceipt(ctx, item.ID, "读取回执产物失败")
		return false, nil
	}

	if s.activeArtifactHashAtForSite(page.SiteID, item.Path) != expectedHash {
		logger.Scene("publication").With("receiptId", item.ID).With("path", item.Path).
			With("expected", expectedHash).Warn("未结案的发布回执判定为「未生效」，标记回滚")
		s.abortPublishReceipt(ctx, item.ID, "访问面未指向本次产物")
		return false, nil
	}
	lang := buildLang(item.Lang)
	siteLangs, lerr := s.publishLangsOf(ctx, page.ProjectID)
	if lerr != nil {
		return false, lerr
	}
	requiredLangs := pageExcludedFiltered(siteLangs, page)

	ownSeq, seqErr := parseReceiptID(item.ID)
	if seqErr != nil {
		return false, seqErr
	}
	converged, superseded, expired := false, false, false

	var versionAtLock int64
	txErr := s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {

		snap, lerr := s.model.LockPageForActivationTx(ctx, tx, page.ProjectID, page.ID)
		if lerr != nil {
			return lerr
		}

		curID, cerr := s.model.PublicationArtifactIDTx(ctx, tx, page.ID, lang)
		if cerr != nil {
			return cerr
		}
		curSeq, serr := s.model.PublicationReceiptIDTx(ctx, tx, page.ID, lang)
		if serr != nil {
			return serr
		}

		if s.activeArtifactHashAtForSite(page.SiteID, item.Path) != expectedHash {
			superseded = true
			return nil
		}
		if curID != "" && curID != item.FromArtifactID {

			superseded = true
			return nil
		}

		switch receiptIdentityVerdict(item.FromReceiptID, ownSeq, curSeq) {
		case identitySuperseded:
			logger.Scene("publication").With("receiptId", item.ID).With("pageId", page.ID).
				With("ledgerReceiptId", curSeq).With("fromReceiptId", item.FromReceiptID).
				Warn("账本上的成功身份属于另一条回执：本次判定为已被替代")
			superseded = true
			return nil
		}

		versionAtLock = snap.InputVersion
		if expectedVersion > 0 && snap.InputVersion != expectedVersion {

			expired = true
			return nil
		}
		written, werr := s.model.WritePageForwardCompletionTx(ctx, tx, page.ProjectID, pagemodel.PublicationRecord{
			PageID: page.ID, Lang: lang, ActivePath: item.Path,
			ArtifactID: item.ToArtifactID, ArtifactHash: expectedHash, PublishedAt: time.Now().UTC(),
			InputVersion: snap.InputVersion,
			ReceiptID:    ownSeq,
		}, snap.InputVersion, item.FromArtifactID, requiredLangs...)
		if werr != nil {
			return werr
		}
		if !written {

			superseded = true
			return nil
		}

		if err := s.activatePageRouteTx(ctx, tx, page, item.OldPath, item.Path, item.ToArtifactID); err != nil {
			return err
		}
		converged = true
		return nil
	})
	if txErr != nil {
		return false, txErr
	}
	if superseded {
		logger.Scene("publication").With("receiptId", item.ID).With("pageId", page.ID).
			Warn("发布回执判定为已被替代：不写数据库，只结案")
		s.abortPublishReceipt(ctx, item.ID, "本次激活已被替代")
		return false, nil
	}
	if expired || !converged {

		if s.enqueueStalePageRebuild(ctx, page) {
			logger.Scene("publication").With("receiptId", item.ID).With("pageId", page.ID).
				With("captured", expectedVersion).With("actual", versionAtLock).
				Warn("发布回执的产物已过期（own 链接仍在线），已入队重建")
			s.abortPublishReceipt(ctx, item.ID, "产物已过期，已入队重建")
			return false, nil
		}
		s.logPublishReceiptPending(item.ID, "产物已过期但未入队，等待重建收敛")
		return false, nil
	}

	if derr := s.settleOldPathLockedForSite(ctx, page.ID, page.ProjectID, page.SiteID, item.Path, item.OldPath, item.Redirect); derr != nil && !errors.Is(derr, errOldPathTaken) {
		s.logPublishReceiptPending(item.ID, "旧路径访问面处置失败")
		logger.Scene("publication").With("receiptId", item.ID).With("oldPath", item.OldPath).
			Error(derr, "收敛补齐后旧路径处置失败（回执留 pending 重放）")

		return false, nil
	}
	if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
		return false, cerr
	}
	logger.Scene("publication").With("pageId", page.ID).With("path", item.Path).
		Info("发布在崩溃前已生效，已在实体锁内补齐数据库状态")
	return true, nil
}

func (s *Service) enqueueStalePageRebuild(ctx context.Context, page *pagemodel.PageEntity) bool {
	if s == nil || page == nil {
		return false
	}
	if s.buildQueue == nil {
		logger.Scene("publication").With("pageId", page.ID).
			Warn("收敛入队失败：构建队列未接入，页面保持 stale 等待后续触发")
		return false
	}
	inputHash := hash(page.DraftDocument)
	if qerr := s.buildQueue.EnqueuePageBuild(ctx, page.ID, page.ProjectID, "",
		pagecontract.BuildIntentDependency, page.DraftVersion, inputHash); qerr != nil {
		logger.Scene("publication").With("pageId", page.ID).
			Error(qerr, "收敛入队失败：重建任务未排上队")
		return false
	}
	return true
}

func (s *Service) ledgerReceiptIDOf(ctx context.Context, projectID, pageID, lang string) (int64, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(pageID) == "" {
		return 0, nil
	}
	var seq int64
	terr := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		cur, cerr := s.model.PublicationReceiptIDTx(ctx, tx, pageID, lang)
		if cerr != nil {
			return cerr
		}
		seq = cur
		return nil
	})
	return seq, terr
}

func (s *Service) recoverUpdateURLReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	page, perr := s.locatePageInProjects(ctx, item.SourceID)
	if perr != nil {
		s.abortPublishReceipt(ctx, item.ID, "页面不存在")
		return false, nil
	}
	_, hash, ok := s.updateURLArtifactAtForSite(page.SiteID, item.Path)
	if !ok {

		seq, seqErr := parseReceiptID(item.ID)
		if seqErr != nil {
			return false, seqErr
		}
		cur, cerr := s.ledgerReceiptIDOf(ctx, item.ProjectID, item.SourceID, buildLang(item.Lang))
		if cerr != nil {
			return false, cerr
		}
		if cur == 0 || cur == seq {
			s.logPublishReceiptPending(item.ID, "新路径暂无产物，且账本尚未记入其它回执身份")
			logger.Scene("publication").With("receiptId", item.ID).With("path", item.Path).
				Warn("改 URL 回执：新路径暂无产物但账本未前进，保留 pending 交下一轮")
			return false, nil
		}
		logger.Scene("publication").With("receiptId", item.ID).With("path", item.Path).
			With("ledgerReceiptId", cur).Warn("未结案的改 URL 回执判定为「未生效」，标记回滚")
		s.abortPublishReceipt(ctx, item.ID, "访问面未指向本次改 URL 的新产物")
		return false, nil
	}
	lang := buildLang(item.Lang)
	itemSeq, seqErr := parseReceiptID(item.ID)
	if seqErr != nil {
		return false, seqErr
	}

	rowID, deps, aerr := s.ensureUpdateURLArtifactRow(ctx, page, hash, item.FromArtifactID, lang)
	if aerr != nil {
		return false, aerr
	}
	rule := s.langURLRuleOf(ctx, page.ProjectID)

	routeLangs, lerr := s.publishLangsOf(ctx, page.ProjectID)
	if lerr != nil {
		return false, lerr
	}

	var superseded, expired bool
	var versionAtLock int64
	txErr := s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		snap, lerr := s.model.LockPageForActivationTx(ctx, tx, page.ProjectID, page.ID)
		if lerr != nil {
			return lerr
		}
		versionAtLock = snap.InputVersion

		_, curHash, live := s.updateURLArtifactAtForSite(page.SiteID, item.Path)
		if !live || curHash != hash {
			superseded = true
			return nil
		}

		curID, cerr := s.model.PublicationArtifactIDTx(ctx, tx, page.ID, lang)
		if cerr != nil {
			return cerr
		}
		curSeq, serr := s.model.PublicationReceiptIDTx(ctx, tx, page.ID, lang)
		if serr != nil {
			return serr
		}
		if curID != "" && curID != item.FromArtifactID && curID != rowID {
			superseded = true
			return nil
		}

		if receiptIdentityVerdict(item.FromReceiptID, itemSeq, curSeq) == identitySuperseded {
			logger.Scene("publication").With("receiptId", item.ID).With("pageId", page.ID).
				With("ledgerReceiptId", curSeq).With("fromReceiptId", item.FromReceiptID).
				Warn("改 URL 回执：账本上的成功身份属于另一条回执，本次判定为已被替代")
			superseded = true
			return nil
		}

		if item.CapturedInputVersion > 0 && snap.InputVersion != item.CapturedInputVersion {

			expired = true
			return nil
		}

		aerr := s.applyUpdateURL(ctx, tx, updateURLApplyInput{
			Page: page, ArtifactRowID: rowID, ArtifactHash: hash, Lang: lang,
			KernelNewPath:  item.Path,
			NewLogicalPath: rule.Strip(lang, item.Path),

			OldLogicalPath: page.DraftPath,
			OldKernelPath:  item.OldPath,
			WithRedirect:   item.Redirect,
			Deps:           deps,
			RouteLangs:     routeLangs,

			ReceiptID: itemSeq,
		})
		if aerr != nil {
			return aerr
		}
		return nil
	})
	if txErr != nil {

		return false, txErr
	}
	if superseded {
		logger.Scene("publication").With("receiptId", item.ID).With("pageId", page.ID).
			Warn("改 URL 回执判定为已被替代 / 访问面已非本次产物：不写数据库，只结案")
		s.abortPublishReceipt(ctx, item.ID, "改 URL 已被替代")
		return false, nil
	}
	if expired {
		if s.enqueueStalePageRebuild(ctx, page) {
			logger.Scene("publication").With("receiptId", item.ID).With("pageId", page.ID).
				With("captured", item.CapturedInputVersion).With("actual", versionAtLock).
				Warn("改 URL 回执的产物已过期（新路径仍在线），已入队重建")
			s.abortPublishReceipt(ctx, item.ID, "产物已过期，已入队重建")
			return false, nil
		}
		s.logPublishReceiptPending(item.ID, "产物已过期但未入队，等待重建收敛")
		return false, nil
	}
	if derr := s.settleOldPathLockedForSite(ctx, page.ID, page.ProjectID, page.SiteID, item.Path, item.OldPath, item.Redirect); derr != nil && !errors.Is(derr, errOldPathTaken) {
		s.logPublishReceiptPending(item.ID, "旧路径访问面处置失败")
		logger.Scene("publication").With("receiptId", item.ID).With("oldPath", item.OldPath).
			Error(derr, "改 URL 收敛后旧路径处置失败（回执留 pending 重放）")

		return false, nil
	}
	if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
		return false, cerr
	}
	logger.Scene("page").With("pageId", page.ID).With("path", item.Path).
		Info("改 URL 在崩溃前已生效，已补齐数据库状态")
	s.invalidateActionTarget(ctx, page.ID)
	return true, nil
}

func (s *Service) recoverRollbackReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	page, perr := s.locatePageInProjects(ctx, item.SourceID)
	if perr != nil {
		s.abortPublishReceipt(ctx, item.ID, "页面不存在")
		return false, nil
	}
	expectedHash, herr := s.pageArtifactHashByID(ctx, item.ToArtifactID)
	if herr != nil {
		s.abortPublishReceipt(ctx, item.ID, "读取回执产物失败")
		return false, nil
	}
	if expectedHash == "" {

		s.abortPublishReceipt(ctx, item.ID, "回滚目标产物缺失")
		return false, nil
	}
	if s.activeArtifactHashAtForSite(page.SiteID, item.Path) != expectedHash {
		logger.Scene("publication").With("receiptId", item.ID).With("path", item.Path).
			With("expected", expectedHash).Warn("未结案的回滚回执判定为「未生效」，标记回滚")
		s.abortPublishReceipt(ctx, item.ID, "访问面未指向回滚目标产物")
		return false, nil
	}
	lang := buildLang(item.Lang)
	itemSeq, seqErr := parseReceiptID(item.ID)
	if seqErr != nil {
		return false, seqErr
	}
	converged, superseded := false, false
	txErr := s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		if _, lerr := s.model.LockPageForActivationTx(ctx, tx, page.ProjectID, page.ID); lerr != nil {
			return lerr
		}
		curID, cerr := s.model.PublicationArtifactIDTx(ctx, tx, page.ID, lang)
		if cerr != nil {
			return cerr
		}

		if s.activeArtifactHashAtForSite(page.SiteID, item.Path) != expectedHash {
			superseded = true
			return nil
		}
		if curID != "" && curID != item.FromArtifactID {

			superseded = true
			return nil
		}
		if aerr := s.applyRollbackTx(ctx, tx, page.ProjectID, page.SiteID, pagemodel.PublicationRecord{
			PageID: page.ID, Lang: lang, ActivePath: item.Path,
			ArtifactID: item.ToArtifactID, ArtifactHash: expectedHash, PublishedAt: time.Now().UTC(),

			ReceiptID: itemSeq,
		}, item.OldPath); aerr != nil {
			return aerr
		}

		converged = true
		return nil
	})
	if txErr != nil {
		return false, txErr
	}
	if superseded {
		logger.Scene("publication").With("receiptId", item.ID).With("pageId", page.ID).
			Warn("回滚回执判定为已被替代：不写数据库，只结案")
		s.abortPublishReceipt(ctx, item.ID, "回滚已被替代")
		return false, nil
	}
	if !converged {
		s.logPublishReceiptPending(item.ID, "回滚未收敛")
		return false, nil
	}
	if derr := s.settleOldPathLockedForSite(ctx, page.ID, page.ProjectID, page.SiteID, item.Path, item.OldPath, false); derr != nil && !errors.Is(derr, errOldPathTaken) {
		s.logPublishReceiptPending(item.ID, "旧路径访问面处置失败")
		logger.Scene("publication").With("receiptId", item.ID).With("oldPath", item.OldPath).
			Error(derr, "回滚收敛后旧路径处置失败（回执留 pending 重放）")

		return false, nil
	}
	if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
		return false, cerr
	}
	logger.Scene("publication").With("pageId", page.ID).With("path", item.Path).
		Info("回滚在崩溃前已生效，已在实体锁内补齐数据库状态")
	return true, nil
}

var errUpdateURLWithdrawn = errors.New("改 URL 提交段：新路径访问面已被其它激活替代")

var ErrPublishLedgerUnavailable = errors.New("发布回执登记失败，未切换访问面")

type publishReceiptInput struct {
	Action         string
	ProjectID      string
	SiteID         string
	PageID         string
	Path           string
	Lang           string
	FromArtifactID string

	ToArtifactID string

	OldPath string

	Redirect bool

	CapturedInputVersion int64

	PathArtifacts map[string]pubcontract.ReceiptPathIdentity

	FromReceiptID string
}

func (s *Service) capturedFromReceiptID(ctx context.Context, projectID, pageID, lang string) string {
	if s == nil || s.model == nil {
		return ""
	}
	id, err := s.model.PublicationReceiptIDTxAny(ctx, projectID, pageID, lang)
	if err != nil {
		logger.Scene("publication").With("pageId", pageID).With("lang", lang).
			Warn("捕获段读取账本成功身份失败：按未知（空串）登记")
		return ""
	}
	if id <= 0 {
		return "0"
	}
	return strconv.FormatInt(id, 10)
}

func (s *Service) beginPublishReceipt(ctx context.Context, in publishReceiptInput) (string, error) {
	if s == nil || s.routes == nil {
		return "", nil
	}
	action := strings.TrimSpace(in.Action)
	if action == "" {
		action = pubcontract.ReceiptActionSwitchActive
	}
	id, err := s.routes.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID: in.ProjectID, SiteID: in.SiteID, Path: in.Path, PageID: in.PageID,
		FromArtifactID: in.FromArtifactID, ToArtifactID: in.ToArtifactID, Lang: in.Lang,
		Action: action, OldPath: in.OldPath, Redirect: in.Redirect,

		CapturedInputVersion: in.CapturedInputVersion,

		FromReceiptID: in.FromReceiptID,

		PathArtifacts: in.PathArtifacts,
	})
	if err == nil && strings.TrimSpace(id) == "" {
		err = errors.New("发布回执登记未返回 id")
	}

	if err != nil {
		logger.Scene("publication").With("pageId", in.PageID).With("path", in.Path).With("action", action).
			Error(err, "发布回执登记失败（不切换访问面）")
		return "", ErrPublishLedgerUnavailable
	}
	return id, nil
}

func (s *Service) publishedArtifactIDOf(ctx context.Context, page *pagemodel.PageEntity, lang string) string {
	if s == nil || page == nil {
		return ""
	}
	pub, err := s.model.GetPublication(ctx, page.ID, lang)
	if err != nil || pub == nil || pub.ArtifactID == nil {
		return ""
	}
	return *pub.ArtifactID
}

func (s *Service) postSwitchFaultHit() error {
	if s == nil || s.postSwitchFault == nil {
		return nil
	}
	return s.postSwitchFault()
}

func (s *Service) publishWindowFaultHit() error {
	if s == nil || s.publishWindowFault == nil {
		return nil
	}
	return s.publishWindowFault()
}

func (s *Service) keepPublishReceiptPending(receiptID, reason string) {
	if s == nil || strings.TrimSpace(receiptID) == "" {
		return
	}
	logger.Scene("publication").With("receiptId", receiptID).
		Warn("发布中断在「已切换访问面、数据库未跟上」窗口，回执保持 pending 交收敛例程判定：" + reason)
	s.NotifyPendingReceipt()
}

// logPublishReceiptPending 仅在收敛例程内部调用：记录 pending 原因但不投递 Wake 信号，
// 防止收敛周期内自激唤醒导致无节流死循环。
func (s *Service) logPublishReceiptPending(receiptID, reason string) {
	if s == nil || strings.TrimSpace(receiptID) == "" {
		return
	}
	logger.Scene("publication").With("receiptId", receiptID).
		Warn("收敛例程本轮未结案，回执保持 pending 等待下一轮周期重试：" + reason)
}

type receiptIdentity int

const (
	identityAccepted receiptIdentity = iota

	identitySuperseded
)

func receiptIdentityVerdict(fromRaw string, ownSeq, curSeq int64) receiptIdentity {
	if ownSeq > 0 && curSeq == ownSeq {
		return identityAccepted
	}
	if ownSeq <= 0 {

		if curSeq > 0 {
			return identitySuperseded
		}
		return identityAccepted
	}
	raw := strings.TrimSpace(fromRaw)
	if raw == "" {
		if curSeq > 0 {
			return identitySuperseded
		}
		return identityAccepted
	}
	fromSeq, perr := strconv.ParseInt(raw, 10, 64)
	if perr != nil || fromSeq < 0 {

		if curSeq > 0 && curSeq != ownSeq {
			return identitySuperseded
		}
		return identityAccepted
	}
	if curSeq == fromSeq {
		return identityAccepted
	}
	return identitySuperseded
}

func (s *Service) CaptureFromReceiptIDForTest(ctx context.Context, projectID, pageID, lang string) string {
	return s.capturedFromReceiptID(ctx, projectID, pageID, lang)
}

func ReceiptIdentityVerdictForTest(fromRaw string, ownSeq, curSeq int64) string {
	if receiptIdentityVerdict(fromRaw, ownSeq, curSeq) == identitySuperseded {
		return "superseded"
	}
	return "accepted"
}

func ParseReceiptID(receiptID string) (int64, error) { return parseReceiptID(receiptID) }

func parseReceiptID(receiptID string) (int64, error) {
	raw := strings.TrimSpace(receiptID)
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("发布回执 id 不是十进制数值: %q: %w", raw, err)
	}
	if id <= 0 {
		return 0, fmt.Errorf("发布回执 id 必须为正数: %q", raw)
	}
	return id, nil
}

func (s *Service) completePublishReceipt(ctx context.Context, receiptID string) error {
	if s == nil || s.routes == nil || receiptID == "" {
		return nil
	}
	return s.routes.CompletePublishReceipt(ctx, receiptID)
}

func (s *Service) abortPublishReceipt(ctx context.Context, receiptID, reason string) {
	if s == nil || s.routes == nil || receiptID == "" {
		return
	}
	if err := s.routes.AbortPublishReceipt(ctx, receiptID); err != nil {
		logger.Scene("publication").With("receiptId", receiptID).
			Error(err, "发布回执结案失败（"+reason+"）")
	}
}

var recoverableReceiptActions = []string{
	pubcontract.ReceiptActionSwitchActive,
	pubcontract.ReceiptActionUpdateURL,
	pubcontract.ReceiptActionRollback,

	pubcontract.ReceiptActionDeactivate,
	pubcontract.ReceiptActionRetireLocales,
}

func recoverableReceiptAction(action string) bool {
	for _, known := range recoverableReceiptActions {
		if known == action {
			return true
		}
	}
	return false
}

func (s *Service) recoverOne(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {

	switch item.Action {
	case pubcontract.ReceiptActionUpdateURL:
		return s.recoverUpdateURLReceipt(ctx, item)
	case pubcontract.ReceiptActionRollback:
		return s.recoverRollbackReceipt(ctx, item)
	case pubcontract.ReceiptActionDeactivate:
		return s.recoverDeactivateReceipt(ctx, item)
	case pubcontract.ReceiptActionRetireLocales:
		return s.recoverLocaleRetireReceipt(ctx, item, strings.TrimSpace(item.ProjectID))
	}
	return s.recoverSwitchActiveReceipt(ctx, item)
}

const (
	pendingReceiptConvergeBatch = 20

	pendingReceiptConvergeMaxBatches = 50

	pendingReceiptStartupMaxBatches = 0

	pendingReceiptConvergeInterval = time.Minute

	pendingReceiptConvergeTimeout = 2 * time.Minute

	pendingReceiptStartupTimeout = 5 * time.Minute
)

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
	return res.converged(), errors.Join(append([]error{claimErr}, itemErrs...)...)
}

func (s *Service) RecoverPendingPublications(ctx context.Context) (recovered, rolledBack int, err error) {
	res, claimErr, _ := s.convergePendingReceipts(ctx, pendingReceiptStartupMaxBatches)
	return res.completed, res.rolledBack, claimErr
}

func (s *Service) convergePendingReceipts(ctx context.Context, maxBatches int) (res pendingReceiptConvergeResult, claimErr error, itemErrs []error) {

	if s == nil || s.routes == nil || s.publication == nil {
		return res, nil, nil
	}
	start := time.Now()

	for _, sourceType := range receiptClaimSourceTypes {
		s.convergeSource(ctx, sourceType, maxBatches, &res, &itemErrs, &claimErr)
	}
	s.lastConvergeAt.Store(time.Now().Unix())
	s.logPendingReceiptConverge(res, time.Since(start))
	return res, claimErr, itemErrs
}

var receiptClaimSourceTypes = []string{
	pubcontract.ReceiptSourcePage,
	pubcontract.ReceiptSourceProject,
}

func claimableReceiptSource(sourceType, action string) bool {
	switch sourceType {
	case pubcontract.ReceiptSourcePage:
		return true
	case pubcontract.ReceiptSourceProject:
		return action == pubcontract.ReceiptActionDeactivate || action == pubcontract.ReceiptActionRetireLocales
	default:
		return false
	}
}

func (s *Service) convergeSource(ctx context.Context, sourceType string, maxBatches int, res *pendingReceiptConvergeResult, itemErrs *[]error, claimErr *error) {

	lastBatch := ""
	for batch := 0; maxBatches <= 0 || batch < maxBatches; batch++ {
		if cerr := ctx.Err(); cerr != nil {
			*itemErrs = append(*itemErrs, cerr)
			return
		}
		items, cerr := s.routes.ClaimPendingReceipts(ctx, &pubcontract.ReceiptsQueryReq{
			SourceType: sourceType,
			Actions:    recoverableReceiptActions,
			Limit:      pendingReceiptConvergeBatch,
		})
		if cerr != nil {
			*claimErr = cerr
			logger.Scene("publication").With("sourceType", sourceType).Error(cerr, "领取未结案发布回执失败（本轮收敛中止）")
			return
		}
		if len(items) == 0 {
			break
		}

		batchKey := receiptBatchKey(items)
		if batchKey == lastBatch {
			logger.Scene("publication").With("sourceType", sourceType).With("batch", batch).
				With("items", len(items)).Debug("发布回执收敛：本批与上一批完全相同（本轮无进展，收手等下一轮）")
			break
		}
		lastBatch = batchKey
		res.claimed += len(items)
		res.batches++
		handled, failed := 0, 0
		for _, item := range items {

			if !claimableReceiptSource(item.SourceType, item.Action) || !recoverableReceiptAction(item.Action) {
				continue
			}
			handled++
			done, rerr := s.recoverOne(ctx, item)
			if rerr != nil {
				failed++
				logger.Scene("publication").With("receiptId", item.ID).With("action", item.Action).
					With("path", item.Path).Error(rerr, "发布回执收敛失败（保留 pending，下一轮重试）")
				*itemErrs = append(*itemErrs, fmt.Errorf("回执 %s(%s): %w", item.ID, item.Action, rerr))
				continue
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
			return
		}
	}
}

func receiptBatchKey(items []pubcontract.PendingReceiptResp) string {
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
		Claimed: res.claimed, Converged: res.converged(), Completed: res.completed,
		RolledBack: res.rolledBack, Failed: res.failed, Batches: res.batches, Cost: cost,
		WarnMsg:  "发布回执收敛完成（有仍未成功的行，保留 pending 等待下一轮）",
		InfoMsg:  "发布回执收敛完成",
		DebugMsg: "发布回执收敛空转（没有未结案的回执）",
	})
}

func (s *Service) NotifyPendingReceipt() {
	if s == nil || s.convergeWake == nil {
		return
	}
	select {
	case s.convergeWake <- struct{}{}:
	default:
	}
}

func (s *Service) countPendingReceipts(ctx context.Context) (int64, error) {
	return s.routes.CountPendingReceipts(ctx, &pubcontract.ReceiptsQueryReq{
		SourceType: pubcontract.ReceiptSourcePage,
		Actions:    recoverableReceiptActions,
	})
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
	return publish.PendingReceiptBacklog(ctx, s.countPendingReceipts, s.listReceiptSummaryItems,
		pubcontract.ReceiptSourcePage, recoverableReceiptAction, s.lastConvergeAt.Load(),
		"读取最老未结案回执失败（积压条数仍可用，年龄暂缺）")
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

type deactivationIntent struct {
	ReceiptID     string
	ProjectID     string
	SiteID        string
	PageID        string
	Paths         []string
	PathArtifacts map[string]pubcontract.ReceiptPathIdentity
}

func pageReceiptOwner(pageID string) pubcontract.ReceiptOwner {
	return pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourcePage, SourceID: pageID}
}

func projectReceiptOwner(projectID string) pubcontract.ReceiptOwner {
	return pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourceProject, SourceID: projectID}
}

func (s *Service) pathIdentities(ctx context.Context, projectID, pageID string, paths []string) map[string]pubcontract.ReceiptPathIdentity {
	out := make(map[string]pubcontract.ReceiptPathIdentity, len(paths))

	pubs, perr := s.model.ListPublicationsInProject(ctx, projectID, pageID)
	if perr != nil {
		logger.Scene("publication").With("pageId", pageID).
			Warn("读取页面语言账本失败，下线意图的路径归属按链接事实记录: " + perr.Error())
		pubs = nil
	}
	page, gerr := s.model.GetByID(ctx, pageID, projectID)
	if gerr != nil || page == nil || strings.TrimSpace(page.SiteID) == "" {
		return out
	}
	pub, perr := s.publicationForSite(page.SiteID)
	if perr != nil {
		logger.Scene("publication").With("pageId", pageID).With("siteId", page.SiteID).
			Warn("解析站点发布空间失败，路径归属跳过访问面定位器: " + perr.Error())
		return out
	}
	for _, p := range paths {
		key := strings.TrimSpace(p)
		if key == "" {
			continue
		}
		var id pubcontract.ReceiptPathIdentity
		for _, pub := range pubs {
			if strings.TrimSpace(pub.ActivePath) != key {
				continue
			}
			if pub.ArtifactID != nil {
				id.ArtifactID = strings.TrimSpace(*pub.ArtifactID)
			}
			if pub.ReceiptID != nil && *pub.ReceiptID > 0 {
				id.ReceiptID = strconv.FormatInt(*pub.ReceiptID, 10)
			}
			break
		}
		if pub != nil {
			if st, ierr := pub.Inspect(key); ierr == nil && st != nil && st.Locator != nil {
				id.Locator = strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key)
			}
		}
		if id.ArtifactID != "" || id.ReceiptID != "" || id.Locator != "" {
			out[key] = id
		}
	}
	return out
}

func (s *Service) registerDeactivationIntent(ctx context.Context, projectID, pageID, primaryPath string, paths []string) (*deactivationIntent, error) {
	if s == nil || s.routes == nil {
		return nil, errors.New("下线意图登记端口未装配")
	}
	cleaned := normalizeOldPaths(paths)

	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(pageID) == "" {
		return nil, errors.New("下线意图缺少页面归属事实")
	}
	page, gerr := s.model.GetByID(ctx, pageID, projectID)
	if gerr != nil || page == nil || strings.TrimSpace(page.SiteID) == "" {
		return nil, errors.New("下线意图缺少页面站点归属事实")
	}
	siteID := strings.TrimSpace(page.SiteID)
	ids := s.pathIdentities(ctx, projectID, pageID, cleaned)
	path := strings.TrimSpace(primaryPath)
	if path == "" {
		path = firstNonEmptyPath(cleaned)
	}
	id, rerr := s.routes.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID: projectID, SiteID: siteID, Path: path, PageID: pageID,
		Action:        pubcontract.ReceiptActionDeactivate,
		OldPaths:      cleaned,
		OldPath:       firstNonEmptyPath(cleaned),
		PathArtifacts: ids,
	})
	if rerr != nil {
		return nil, fmt.Errorf("登记下线意图失败（未改动访问面）: %w", rerr)
	}
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("登记下线意图失败（未改动访问面）: 回执登记未返回 id")
	}
	return &deactivationIntent{
		ReceiptID: id, ProjectID: projectID, SiteID: siteID, PageID: pageID,
		Paths: cleaned, PathArtifacts: ids,
	}, nil
}

func (s *Service) registerProjectDeactivationIntent(ctx context.Context, projectID, siteID, path string) (*deactivationIntent, error) {
	if s == nil || s.routes == nil {
		return nil, errors.New("下线意图登记端口未装配")
	}
	projectID = strings.TrimSpace(projectID)
	siteID = strings.TrimSpace(siteID)
	path = strings.TrimSpace(path)
	if projectID == "" || siteID == "" || path == "" {
		return nil, errors.New("下线意图缺少工程、站点或路径事实")
	}
	ids := s.redirectPathIdentities(ctx, projectID, siteID, path)
	id, rerr := s.routes.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID:     projectID,
		SiteID:        siteID,
		Path:          path,
		Action:        pubcontract.ReceiptActionDeactivate,
		OldPaths:      []string{path},
		OldPath:       path,
		PathArtifacts: ids,
		Owner: &pubcontract.ReceiptOwner{
			SourceType: pubcontract.ReceiptSourceProject,
			SourceID:   projectID,
		},
	})
	if rerr != nil {
		return nil, fmt.Errorf("登记下线意图失败（未改动访问面）: %w", rerr)
	}
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("登记下线意图失败（未改动访问面）: 回执登记未返回 id")
	}
	return &deactivationIntent{
		ReceiptID: id, ProjectID: projectID, SiteID: siteID, Paths: []string{path}, PathArtifacts: ids,
	}, nil
}

func (s *Service) redirectPathIdentities(ctx context.Context, projectID, siteID, path string) map[string]pubcontract.ReceiptPathIdentity {
	out := make(map[string]pubcontract.ReceiptPathIdentity, 1)
	key := strings.TrimSpace(path)
	sid := strings.TrimSpace(siteID)
	if key == "" || sid == "" {
		return out
	}
	var id pubcontract.ReceiptPathIdentity
	pub, perr := s.publicationForSite(sid)
	if perr != nil {
		logger.Scene("publication").With("projectId", projectID).With("path", key).With("siteId", sid).
			Warn("解析站点发布空间失败，重定向路径归属跳过访问面定位器: " + perr.Error())
		out[key] = id
		return out
	}
	if st, ierr := pub.Inspect(key); ierr == nil && st != nil && st.Locator != nil {
		id.Locator = strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key)
	}
	out[key] = id
	return out
}

func (s *Service) recoverProjectDeactivateReceipt(ctx context.Context, item pubcontract.PendingReceiptResp, projectID string) (bool, error) {
	if _, perr := parseReceiptID(item.ID); perr != nil {
		return false, perr
	}
	if werr := s.withdrawProjectDeactivatedLinks(ctx, projectID, item.ID); werr != nil {
		logger.Scene("publication").With("receiptId", item.ID).With("projectId", projectID).
			Warn("项目级下线回执的撤链被归属复验拒绝，保持 pending 待下一轮: " + werr.Error())
		return false, werr
	}
	if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
		return false, cerr
	}
	return true, nil
}

func normalizeOldPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		v := strings.TrimSpace(p)
		if v == "" {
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

func firstNonEmptyPath(paths []string) string {
	for _, p := range paths {
		if v := strings.TrimSpace(p); v != "" {
			return v
		}
	}
	return ""
}

func deactivationPathsUnchanged(registered []string, current []string) error {
	want := normalizeOldPaths(registered)
	got := normalizeOldPaths(current)
	if len(want) != len(got) {
		return fmt.Errorf("%w: 登记的下线路径集合与当前不一致", errOldPathTaken)
	}
	index := make(map[string]struct{}, len(got))
	for _, p := range got {
		index[p] = struct{}{}
	}
	for _, p := range want {
		if _, ok := index[p]; !ok {
			return fmt.Errorf("%w: 登记的下线路径集合与当前不一致", errOldPathTaken)
		}
	}
	return nil
}

func (s *Service) markDeactivationCommitted(ctx context.Context, tx *gorm.DB, in *deactivationIntent) error {
	if s == nil || s.routes == nil || in == nil {
		return nil
	}
	if tx == nil {
		return errors.New("下线意图提交标记必须在业务事务内")
	}

	owner := projectReceiptOwner(in.ProjectID)
	if strings.TrimSpace(in.PageID) != "" {
		owner = pageReceiptOwner(in.PageID)
	}
	return s.routes.MarkDeactivationCommittedTx(ctx, tx, owner,
		in.ProjectID, in.ReceiptID, in.PathArtifacts)
}

func (s *Service) recoverDeactivateReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	if s == nil || s.publication == nil || s.routes == nil {
		return false, nil
	}
	projectID := strings.TrimSpace(item.ProjectID)
	pageID := strings.TrimSpace(item.SourceID)
	if item.SourceType == pubcontract.ReceiptSourceProject {

		pageID = ""
	}

	if projectID == "" || (item.SourceType == pubcontract.ReceiptSourcePage && pageID == "") {

		s.abortPublishReceipt(ctx, item.ID, "下线意图缺少工程/页面事实")
		return false, nil
	}
	if item.SourceType == pubcontract.ReceiptSourceProject {
		return s.recoverProjectDeactivateReceipt(ctx, item, projectID)
	}
	if _, perr := parseReceiptID(item.ID); perr != nil {
		return false, perr
	}
	var (
		abandon   bool
		committed bool
	)
	txErr := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		if aerr := s.model.LockPageEntityAdvisoryTx(ctx, tx, pageID); aerr != nil {
			return aerr
		}
		row, lerr := s.routes.LoadDeactivationReceiptTx(ctx, tx, pageReceiptOwner(pageID), projectID, item.ID)
		if lerr != nil {
			if errors.Is(lerr, gorm.ErrRecordNotFound) {
				abandon = true
				return nil
			}
			return lerr
		}
		if row.ReceiptState != "pending" {

			abandon = true
			return nil
		}
		if !deactivationBusinessCommittedFromData(row.ReceiptData) {

			return nil
		}
		committed = true
		return nil
	})
	if txErr != nil {
		return false, txErr
	}
	if abandon {
		return false, nil
	}
	if !committed {
		s.logPublishReceiptPending(item.ID, "下线意图的业务变更尚未提交")
		return false, nil
	}
	if werr := s.withdrawDeactivatedLinks(ctx, projectID, pageID, item.ID); werr != nil {

		logger.Scene("publication").With("receiptId", item.ID).With("pageId", pageID).
			Warn("下线回执的撤链被归属复验拒绝，保持 pending 待下一轮: " + werr.Error())
		return false, werr
	}
	if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
		return false, cerr
	}
	return true, nil
}
