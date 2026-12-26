package mailservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/assignment"
	"go_wp/pkg/database/retention"
	"go_wp/pkg/facing"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/queue"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/actor"
)

func (s *Service) SaveCampaign(ctx context.Context, req *maildto.SaveCampaignReq) (res *maildto.CampaignItem, err error) {
	if req == nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Subject) == "" {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if req.AccountID == 0 || req.TemplateID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if req.ID > 0 {
		old, gerr := s.m.GetCampaign(ctx, req.ID)
		if gerr != nil {
			return nil, mailenums.Err(mailenums.ErrCampaignNotFound)
		}
		if old.Status != mailmodel.CampaignStatusDraft {
			return nil, mailenums.Err(mailenums.ErrCampaignNotDraft)
		}
		fields := map[string]any{
			"name":        strings.TrimSpace(req.Name),
			"account_id":  req.AccountID,
			"template_id": req.TemplateID,
			"subject":     strings.TrimSpace(req.Subject),
			"update_time": time.Now(),
		}
		fields["segment_id"] = nullableSegmentID(req.SegmentID)
		if req.Variables != nil {
			fields["variables"] = mailmodel.JSONMap(req.Variables)
		}
		if err = s.m.UpdateCampaignFields(ctx, req.ID, fields); err != nil {
			return nil, err
		}
	} else {
		e := newCampaignDraft(req)
		if err = s.m.CreateCampaign(ctx, e); err != nil {
			return nil, err
		}
		req.ID = e.ID
	}
	row, err := s.m.GetCampaign(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return campaignItemOf(row), nil
}

// segmentNames 取一次分群名表（id→name）：列表要显示名字而不是 #id，
// 逐行去查就是 N+1；这里一次取全，缺失的 id 自然落空串。
func (s *Service) segmentNames(ctx context.Context) (map[uint64]string, error) {
	rows, err := s.ListSegments(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]string, len(rows))
	for _, row := range rows {
		if row != nil {
			out[row.ID] = row.Name
		}
	}
	return out, nil
}

const CampaignAssignModule = "mail_campaign"

// VisibleCampaignIDs 未分配时必须返回非 nil 的空集合，nil 在活动查询中表示不限范围。
func VisibleCampaignIDs(ctx context.Context, store *assignment.Store, uid uint64) ([]uint64, error) {
	if store == nil || uid == 0 {
		return []uint64{}, nil
	}
	roles, err := actor.RoleCodes(ctx, strconv.FormatUint(uid, 10))
	if err != nil {
		return nil, err
	}
	keys, err := store.VisibleRecordIDs(ctx, CampaignAssignModule, uid, roles)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(keys))
	for _, key := range keys {
		if id, err := strconv.ParseUint(key, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// CampaignAssignmentOptions 按当前可分配的管理员与角色核对已有授权。
func CampaignAssignmentOptions(ctx context.Context, store *assignment.Store, directory assignment.Directory, recordID string) ([]assignment.Option, []assignment.Option, error) {
	if store == nil || directory == nil {
		return nil, nil, mailenums.Err(mailenums.ErrInternal)
	}
	subjects, err := store.Subjects(ctx, CampaignAssignModule, recordID)
	if err != nil {
		return nil, nil, err
	}
	catalog, err := directory.AssignableSubjects(ctx)
	if err != nil {
		return nil, nil, err
	}
	admins, roles := assignment.FillOptions(catalog, assignment.Checked(subjects))
	return admins, roles, nil
}

func (s *Service) ListCampaigns(ctx context.Context, req *maildto.CampaignListReq) (res *maildto.CampaignListResp, err error) {
	if req == nil {
		req = &maildto.CampaignListReq{}
	}
	page, size := req.Page, req.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 20
	}
	filter := mailmodel.CampaignListFilter{
		Status:   req.Status,
		Statuses: utils.MergeTrimmed(req.Status, req.Statuses),
		Keyword:  req.Keyword,
		IDs:      req.IDs,
	}
	list, total, err := s.m.ListCampaigns(ctx, filter, pagination.PageOffset(page, size), size)
	if err != nil {
		return nil, err
	}
	if clamped := pagination.ClampPage(page, size, total); clamped != page {
		page = clamped
		if list, total, err = s.m.ListCampaigns(ctx, filter, pagination.PageOffset(page, size), size); err != nil {
			return nil, err
		}
	}
	res = &maildto.CampaignListResp{Statuses: filter.Statuses, Pagination: pagination.NewPage(total, page, size), Items: make([]maildto.CampaignItem, 0, len(list)), Total: total, Page: page, PageSize: size}
	if len(list) == 0 {
		return res, nil
	}
	names, err := s.segmentNames(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		item := campaignItemOf(e)
		res.HasDeletable = res.HasDeletable || item.CanDelete
		if e.SegmentID != nil {
			item.SegmentName = names[*e.SegmentID]
		}
		res.Items = append(res.Items, *item)
	}
	return res, nil
}

func (s *Service) GetCampaign(ctx context.Context, id uint64) (res *maildto.CampaignItem, err error) {
	row, err := s.m.GetCampaign(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	if err != nil {
		return nil, err
	}
	return campaignItemOf(row), nil
}

func (s *Service) DeleteCampaign(ctx context.Context, id uint64) (err error) {
	_, err = s.DeleteCampaigns(ctx, &maildto.DeleteIDsReq{IDs: []uint64{id}})
	return err
}

// DeleteCampaigns 整批原子删除活动：任一条不存在或正在发送则整批拒绝，
// 逐条原因进 data.items，不把其它 DB 错误改写成 notfound。
func (s *Service) DeleteCampaigns(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error) {
	if req == nil || len(req.IDs) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	ids, ok := dedupIDs(req.IDs)
	if !ok || len(ids) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		rows, lerr := s.m.CampaignsByIDsTx(ctx, tx, ids)
		if lerr != nil {
			return lerr
		}
		byID := make(map[uint64]*mailmodel.MailCampaignEntity, len(rows))
		for _, row := range rows {
			byID[row.ID] = row
		}
		items := make([]facing.BlockedItem, 0)
		for _, id := range ids {
			row, ok := byID[id]
			switch {
			case !ok:
				items = append(items, blockedIDItem(id, mailenums.ErrCampaignNotFound))
			case row.Status == mailmodel.CampaignStatusSending:
				items = append(items, blockedIDItem(id, mailenums.ErrCampaignSending))
			}
		}
		if len(items) > 0 {
			return rejectBatch(len(ids), items)
		}
		var derr error
		deleted, derr = s.m.DeleteCampaignsByIDsTx(ctx, tx, ids)
		if derr != nil {
			return derr
		}
		if deleted != int64(len(ids)) {
			return rejectBatch(len(ids), blockedIDs(ids, mailenums.ErrCampaignNotFound))
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}

func (s *Service) StartCampaign(ctx context.Context, req *maildto.StartCampaignReq) (res *maildto.StartCampaignResp, err error) {
	if req == nil || req.CampaignID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	c, err := s.m.GetCampaign(ctx, req.CampaignID)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	if c.Status != mailmodel.CampaignStatusDraft && c.Status != mailmodel.CampaignStatusFailed {
		return nil, mailenums.Err(mailenums.ErrCampaignNotDraft)
	}

	// 启动前用阻断原因做一次完整校验（缺模板/无受众/账号暂停/缺基址），有则直接给出明确业务错误。
	if blockers, berr := s.CampaignBlockers(ctx, req.CampaignID); berr == nil && len(blockers) > 0 {
		return nil, mailenums.BlockerErr(blockers[0])
	}
	tpl, terr := s.m.GetTemplateByID(ctx, c.TemplateID)
	if terr != nil {
		return nil, mailenums.Err(mailenums.ErrTemplateNotFound)
	}
	baseVars := map[string]any{}
	for k, v := range c.Variables {
		baseVars[k] = v
	}
	campHTML, campText := bodyOf(tpl)
	if _, _, _, rerr := RenderTemplate(messageSubject(c.Subject, tpl.Subject), campHTML, campText, withSampleVars(baseVars)); rerr != nil {
		return nil, rerr
	}

	cond, cerr := s.campaignAudienceCondition(ctx, c)
	if cerr != nil {
		return nil, cerr
	}
	total, err := s.m.CountContactsByCondition(ctx, cond.SQL, cond.Args, true)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, mailenums.Err(mailenums.ErrCampaignNoRecipient)
	}
	now := time.Now()
	claimed, err := s.m.ClaimCampaignSending(ctx, c.ID, map[string]any{
		"status":       mailmodel.CampaignStatusSending,
		"started_at":   now,
		"total_count":  total,
		"sent_count":   0,
		"failed_count": 0,
		"update_time":  now,
	})
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, mailenums.Err(mailenums.ErrCampaignNotDraft)
	}
	// 抢占发送锁后再快照受众，避免并发启动产生两份重复受众与重复投递任务。
	if err := s.snapshotAudience(ctx, c.ID, cond); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		clearErr := s.m.ClearSnapshotRecipients(cleanupCtx, c.ID)
		revertErr := s.m.UpdateCampaignFields(cleanupCtx, c.ID, map[string]any{"status": mailmodel.CampaignStatusDraft, "update_time": now})
		if clearErr != nil || revertErr != nil {
			entry := logger.Scene("mail").With("campaign_id", c.ID)
			if clearErr != nil {
				entry = entry.With("clear_err", clearErr)
			}
			if revertErr != nil {
				entry = entry.With("revert_err", revertErr)
			}
			entry.Error(err, "受众快照失败后清理残余快照或退回草稿失败")
		}
		return nil, err
	}
	startPhase := campaignPhaseFull
	if c.ABEnabled {
		startPhase = campaignPhaseTest
	}
	if err = enqueueCampaignDispatch(CampaignDispatchPayload{CampaignID: c.ID, AfterID: 0, Phase: startPhase}); err != nil {
		// 群发禁止同步兜底：入队失败把活动退回草稿并清理本次受众快照，避免修改分群后误发旧受众。
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		clearErr := s.m.ClearSnapshotRecipients(cleanupCtx, c.ID)
		revertErr := s.m.UpdateCampaignFields(cleanupCtx, c.ID, map[string]any{"status": mailmodel.CampaignStatusDraft, "update_time": now})
		if clearErr != nil || revertErr != nil {
			entry := logger.Scene("mail").With("campaign_id", c.ID)
			if clearErr != nil {
				entry = entry.With("clear_err", clearErr)
			}
			if revertErr != nil {
				entry = entry.With("revert_err", revertErr)
			}
			entry.Error(err, "启动入队失败后清理快照或状态退回草稿失败：活动可能停在发送中且无人投递")
		}
		return nil, err
	}
	return &maildto.StartCampaignResp{CampaignID: c.ID, Total: total, Queued: true}, nil
}

func withSampleVars(base map[string]any) map[string]any {
	out := map[string]any{}
	for k := range base {
		out[k] = base[k]
	}
	for _, k := range []string{"name", "email", "username"} {
		if _, ok := out[k]; !ok {
			out[k] = ""
		}
	}
	return out
}

func campaignItemOf(e *mailmodel.MailCampaignEntity) *maildto.CampaignItem {
	item := &maildto.CampaignItem{
		// 首次安排只针对草稿，失败活动不提供首次安排入口。
		CanPlan:           e.Status == mailmodel.CampaignStatusDraft,
		CanCancelSchedule: e.Status == mailmodel.CampaignStatusScheduled,
		CanDelete:         e.Status != mailmodel.CampaignStatusSending,
		ID:                e.ID,
		Name:              e.Name,
		Status:            e.Status,
		AccountID:         e.AccountID,
		TemplateID:        e.TemplateID,
		Subject:           e.Subject,
		TotalCount:        e.TotalCount,
		SentCount:         e.SentCount,
		FailedCount:       e.FailedCount,
	}
	if e.SegmentID != nil {
		item.SegmentID = *e.SegmentID
	}
	if e.StartedAt != nil {
		item.StartedAt = e.StartedAt.Format(time.RFC3339)
	}
	if e.FinishedAt != nil {
		item.FinishedAt = e.FinishedAt.Format(time.RFC3339)
	}
	if e.CreateTime != nil {
		item.CreateTime = e.CreateTime.Format(time.RFC3339)
	}
	return item
}

const campaignDispatchBatch = 2000

const campaignDispatchSubBatch = 200

// campaignClaimLeaseTTL 是执行器独占领取快照行的默认租约时长（覆盖进程 SIGKILL 场景）。
const campaignClaimLeaseTTL = 2 * time.Minute

var claimTokenSeq atomic.Uint64

func newClaimToken() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("ct-%d-%d", time.Now().UnixNano(), claimTokenSeq.Add(1))
}

func campaignOpKey(campaignID, contactID uint64, dispatchRound int) string {
	return fmt.Sprintf("mail:send:%d:%d:%d", campaignID, contactID, dispatchRound)
}

func dispatchRoundOf(row *mailmodel.MailCampaignRecipientEntity) int {
	if row == nil || row.DispatchRound <= 0 {
		return 1
	}
	return row.DispatchRound
}

// campaignPhaseTest 是 A/B 活动的测试阶段：只发样本组，其余受众留在快照里等胜者。
const campaignPhaseTest = "test"

// campaignPhaseFull 是 A/B 活动的补发阶段：用胜者给剩余受众发送。
const campaignPhaseFull = "full"

// CampaignPhaseTestForTest / CampaignPhaseFullForTest 导出阶段值（feature 测试构造 payload 用）。
const CampaignPhaseTestForTest = campaignPhaseTest
const CampaignPhaseFullForTest = campaignPhaseFull

type renderedCampaignItem struct {
	rowID     uint64
	contactID uint64
	opKey     string
	log       *mailmodel.MailLogEntity
	in        OutboundInput
}

// DispatchCampaign 按启动时固化的受众快照独占领取并发送，游标是快照行 id。
//
// A/B 活动分两阶段（payload.Phase）：
//   - test：只对样本内收件人发起独占领取，样本外严格保持 pending，发完不 finish（等选胜者）；
//   - full：胜者选出后用胜者主题/模板补发剩余行，所有行均解决后才 finish。
func (s *Service) DispatchCampaign(ctx context.Context, req CampaignDispatchPayload) error {
	campaignID, afterID, phase := req.CampaignID, req.AfterID, strings.TrimSpace(req.Phase)
	c, err := s.m.GetCampaign(ctx, campaignID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if c.Status != mailmodel.CampaignStatusSending {
		return nil
	}
	tpl, err := s.m.GetTemplateByID(ctx, c.TemplateID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		return s.failCampaign(ctx, campaignID, "模板不存在")
	}
	baseVars := map[string]any{}
	for k, v := range c.Variables {
		baseVars[k] = v
	}

	abEnabled := c.ABEnabled
	phase = normalizeCampaignPhase(phase, abEnabled)
	// 读取未进入终态的候选行（含 pending / claimed / enqueuing），支持崩溃恢复与 enqueuing 核对。
	snapshot, err := s.m.ListSnapshotRecipients(ctx, campaignID, afterID, []string{"pending", "claimed", "enqueuing"}, campaignDispatchBatch)
	if err != nil {
		return err
	}
	if len(snapshot) == 0 {
		return s.afterDispatchBatch(ctx, c, phase, afterID)
	}

	var abVariants []*mailmodel.MailCampaignVariantEntity
	var winner *mailmodel.MailCampaignVariantEntity
	if abEnabled {
		abVariants, err = s.m.ListVariants(ctx, campaignID)
		if err != nil {
			return err
		}
		if phase == campaignPhaseFull {
			for _, v := range abVariants {
				if v.IsWinner {
					winner = v
				}
			}
			// 非事务队列可能在选胜事务提交前就被消费。未看见胜者时先重试，不能回落基线。
			if winner == nil && len(abVariants) > 0 && c.ABSamplePct > 0 {
				return mailenums.Err(mailenums.ErrInvalidParam)
			}
		}
	}

	claimToken := newClaimToken()
	defer func() {
		relCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if rerr := s.m.ReleaseClaimToken(relCtx, campaignID, claimToken); rerr != nil {
			logger.Scene("mail").With("campaign_id", campaignID).With("claim_token", claimToken).
				Error(rerr, "释放活动快照领取租约失败")
		}
	}()

	contactIDs := make([]uint64, 0, len(snapshot))
	for _, r := range snapshot {
		contactIDs = append(contactIDs, r.ContactID)
	}
	contacts, cerr := s.m.ContactsByIDs(ctx, contactIDs)
	if cerr != nil {
		return cerr
	}
	byID := make(map[uint64]*mailmodel.MailContactEntity, len(contacts))
	for _, ct := range contacts {
		byID[ct.ID] = ct
	}
	emails := make([]string, 0, len(contacts))
	for _, ct := range byID {
		emails = append(emails, ct.Email)
	}
	suppressed, serr := s.m.SuppressedEmailsByPurpose(ctx, emails, nil)
	if serr != nil {
		return serr
	}

	// 游标只认快照行 id：联系人的行被删/跳过也要继续往后翻页，不能用 contact.ID 覆盖。
	lastID := snapshot[len(snapshot)-1].ID
	for start := 0; start < len(snapshot); start += campaignDispatchSubBatch {
		sub := snapshot[start:min(start+campaignDispatchSubBatch, len(snapshot))]
		now := time.Now()
		staleBefore := now.Add(-campaignClaimLeaseTTL)

		enqueuingIDs := make([]uint64, 0)
		claimableIDs := make([]uint64, 0, len(sub))
		for _, row := range sub {
			if row.Status == "enqueuing" {
				enqueuingIDs = append(enqueuingIDs, row.ID)
				continue
			}
			// A/B test 阶段仅对样本内收件人发起独占领取，样本外严格保持 pending。
			if abEnabled && phase == campaignPhaseTest {
				if ABVariantFor(row.ContactID, abVariants, c.ABSamplePct) == nil {
					continue
				}
			}
			claimableIDs = append(claimableIDs, row.ID)
		}

		if len(enqueuingIDs) > 0 {
			if rerr := s.reconcileEnqueuingRows(ctx, campaignID, enqueuingIDs, claimToken, now, staleBefore); rerr != nil {
				return rerr
			}
		}
		if len(claimableIDs) == 0 {
			continue
		}
		if perr := s.processClaimableRows(ctx, c, tpl, baseVars, abVariants, phase, winner, byID, suppressed, claimableIDs, claimToken, now, staleBefore); perr != nil {
			return perr
		}
	}

	// 末页判定按快照行数：本批没有取满就说明后面没有更多行。
	if len(snapshot) == campaignDispatchBatch {
		return enqueueCampaignDispatch(CampaignDispatchPayload{CampaignID: campaignID, AfterID: lastID, Phase: phase})
	}
	return s.afterDispatchBatch(ctx, c, phase, lastID)
}

// reconcileEnqueuingRows 接管并核对中断前留在 enqueuing 的快照行，避免重复投递或误判完成。
func (s *Service) reconcileEnqueuingRows(ctx context.Context, campaignID uint64, ids []uint64, claimToken string, now, staleBefore time.Time) error {
	reclaimed, err := s.m.ReclaimEnqueuingSnapshotRecipients(ctx, campaignID, ids, claimToken, now, staleBefore)
	if err != nil {
		return err
	}
	if len(reclaimed) == 0 {
		return nil
	}
	keys := make([]mailmodel.CampaignLogKey, 0, len(reclaimed))
	for _, r := range reclaimed {
		keys = append(keys, mailmodel.CampaignLogKey{ContactID: r.ContactID, DispatchRound: dispatchRoundOf(r)})
	}
	logsByKey, err := s.m.GetCampaignLogsByKeys(ctx, campaignID, keys)
	if err != nil {
		return err
	}
	txQueue := queue.SupportsTxEnqueue()
	for _, r := range reclaimed {
		round := dispatchRoundOf(r)
		lg := logsByKey[mailmodel.CampaignLogKey{ContactID: r.ContactID, DispatchRound: round}]
		if lg != nil && r.LogID != nil && *r.LogID != lg.ID {
			lg = nil
		}
		toStatus := "uncertain"
		var logIDPtr *uint64
		var variantID uint64
		if lg != nil {
			id := lg.ID
			logIDPtr = &id
			switch lg.Status {
			case mailmodel.LogStatusSent, mailmodel.LogStatusDelivered:
				toStatus = "queued"
				if lg.VariantID != nil && *lg.VariantID > 0 {
					variantID = *lg.VariantID
				}
			case mailmodel.LogStatusFailed:
				toStatus = "failed"
			case mailmodel.LogStatusSuppressed:
				toStatus = "suppressed"
			case mailmodel.LogStatusPending:
				if txQueue {
					opKey := campaignOpKey(campaignID, r.ContactID, round)
					exists, herr := s.m.HasQueueJob(ctx, TaskMailSend, opKey, lg.ID)
					if herr != nil {
						return herr
					}
					if exists {
						toStatus = "queued"
						if lg.VariantID != nil && *lg.VariantID > 0 {
							variantID = *lg.VariantID
						}
					}
				}
			}
		}
		if terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			affected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, r.ID, "enqueuing", claimToken, toStatus, logIDPtr, true, now)
			if uerr != nil {
				return uerr
			}
			if affected == 1 && toStatus == "queued" && variantID > 0 {
				return s.m.IncVariantSentCountsTx(ctx, tx, map[uint64]int{variantID: 1})
			}
			return nil
		}); terr != nil {
			return terr
		}
	}
	return nil
}

// processClaimableRows 独占领取并处理 pending/claimed 子批；未命中 RETURNING 集合的行绝不处理。
func (s *Service) processClaimableRows(
	ctx context.Context,
	c *mailmodel.MailCampaignEntity,
	tpl *mailmodel.MailTemplateEntity,
	baseVars map[string]any,
	abVariants []*mailmodel.MailCampaignVariantEntity,
	phase string,
	winner *mailmodel.MailCampaignVariantEntity,
	byID map[uint64]*mailmodel.MailContactEntity,
	suppressed map[string]bool,
	claimableIDs []uint64,
	claimToken string,
	now, staleBefore time.Time,
) error {
	campaignID := c.ID
	claimed, err := s.m.ClaimSnapshotRecipients(ctx, campaignID, claimableIDs, claimToken, now, staleBefore)
	if err != nil {
		return err
	}
	if len(claimed) == 0 {
		return nil
	}

	type nonSendEntry struct {
		rowID uint64
		log   *mailmodel.MailLogEntity
		err   string
	}
	skippedIDs := make([]uint64, 0)
	suppressedEntries := make([]nonSendEntry, 0)
	renderFailEntries := make([]nonSendEntry, 0)
	pendingLogs := make([]*mailmodel.MailLogEntity, 0, len(claimed))
	pendingItems := make([]renderedCampaignItem, 0, len(claimed))

	baseSubject := messageSubject(c.Subject, tpl.Subject)
	tplKey := strings.TrimSpace(tpl.TemplateKey)
	for _, row := range claimed {
		round := dispatchRoundOf(row)
		contact, ok := byID[row.ContactID]
		if !ok {
			skippedIDs = append(skippedIDs, row.ID)
			continue
		}
		if suppressed[strings.ToLower(strings.TrimSpace(contact.Email))] {
			suppressedEntries = append(suppressedEntries, nonSendEntry{
				rowID: row.ID,
				log:   newCampaignLogEntity(campaignID, contact.ID, contact.Email, tplKey, baseSubject, c.AccountID, mailmodel.LogStatusSuppressed, "", 0, round),
			})
			continue
		}
		subject, html, text, variantID, rerr := s.campaignBodyFor(ctx, c, tpl, contact, baseVars, abVariants, phase, winner)
		if rerr != nil {
			renderFailEntries = append(renderFailEntries, nonSendEntry{
				rowID: row.ID,
				log:   newCampaignLogEntity(campaignID, contact.ID, contact.Email, tplKey, baseSubject, c.AccountID, mailmodel.LogStatusPending, "", 0, round),
				err:   rerr.Error(),
			})
			continue
		}
		logEntity := newCampaignLogEntity(campaignID, contact.ID, contact.Email, tplKey, subject, c.AccountID, mailmodel.LogStatusPending, "", variantID, round)
		pendingLogs = append(pendingLogs, logEntity)
		pendingItems = append(pendingItems, renderedCampaignItem{
			rowID:     row.ID,
			contactID: contact.ID,
			opKey:     campaignOpKey(campaignID, contact.ID, round),
			log:       logEntity,
			in: OutboundInput{
				Source:      SendSourceCampaign,
				Purpose:     SendPurposeMarketing,
				AccountID:   c.AccountID,
				VariantID:   variantID,
				To:          contact.Email,
				Subject:     subject,
				HTML:        html,
				Text:        text,
				TemplateKey: tpl.TemplateKey,
				Locale:      tpl.Locale,
				CampaignID:  campaignID,
				ContactID:   contact.ID,
			},
		})
	}

	if len(skippedIDs) > 0 {
		if terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			_, uerr := s.m.BatchTransitionSnapshotRecipientsNoLogTx(ctx, tx, campaignID, skippedIDs, "claimed", claimToken, "skipped", now)
			return uerr
		}); terr != nil {
			return terr
		}
	}
	if len(suppressedEntries) > 0 {
		logs := make([]*mailmodel.MailLogEntity, len(suppressedEntries))
		for i, e := range suppressedEntries {
			logs[i] = e.log
		}
		if terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			if _, lerr := s.m.CreateOrGetCampaignLogsTx(ctx, tx, logs); lerr != nil {
				return lerr
			}
			updates := make([]mailmodel.SnapshotRowLogUpdate, len(suppressedEntries))
			for i, e := range suppressedEntries {
				updates[i] = mailmodel.SnapshotRowLogUpdate{ID: e.rowID, LogID: e.log.ID}
			}
			_, uerr := s.m.BatchTransitionSnapshotRecipientsWithLogTx(ctx, tx, campaignID, "claimed", claimToken, "suppressed", true, updates, now)
			return uerr
		}); terr != nil {
			return terr
		}
	}
	if len(renderFailEntries) > 0 {
		logs := make([]*mailmodel.MailLogEntity, len(renderFailEntries))
		for i, e := range renderFailEntries {
			logs[i] = e.log
		}
		if terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			if _, lerr := s.m.CreateOrGetCampaignLogsTx(ctx, tx, logs); lerr != nil {
				return lerr
			}
			failedCount := 0
			for _, e := range renderFailEntries {
				id := e.log.ID
				snapAffected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, e.rowID, "claimed", claimToken, "failed", &id, true, now)
				if uerr != nil {
					return uerr
				}
				if snapAffected != 1 {
					continue
				}
				logAffected, lerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, id, []string{mailmodel.LogStatusPending}, map[string]any{
					"status":        mailmodel.LogStatusFailed,
					"error_kind":    "render",
					"error_message": e.err,
				})
				if lerr != nil {
					return lerr
				}
				if logAffected == 1 {
					failedCount++
				}
			}
			if failedCount > 0 {
				return s.m.IncrCampaignCountsTx(ctx, tx, campaignID, 0, failedCount)
			}
			return nil
		}); terr != nil {
			return terr
		}
	}
	if len(pendingItems) == 0 {
		return nil
	}

	if queue.SupportsTxEnqueue() {
		return s.dispatchPendingTxMode(ctx, campaignID, claimToken, pendingLogs, pendingItems, now)
	}
	return s.dispatchPendingNonTxMode(ctx, campaignID, claimToken, pendingLogs, pendingItems, now)
}

// dispatchPendingTxMode 模式 A：PG 事务发件箱，日志/准备失败/入队/快照推进/计数在单事务内原子提交。
func (s *Service) dispatchPendingTxMode(
	ctx context.Context,
	campaignID uint64,
	claimToken string,
	pendingLogs []*mailmodel.MailLogEntity,
	pendingItems []renderedCampaignItem,
	now time.Time,
) error {
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if _, err := s.m.CreateOrGetCampaignLogsTx(ctx, tx, pendingLogs); err != nil {
			return err
		}
		variantCounts := make(map[uint64]int)
		failedCount := 0
		for _, item := range pendingItems {
			logID := item.log.ID
			switch item.log.Status {
			case mailmodel.LogStatusSent, mailmodel.LogStatusDelivered:
				affected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "queued", &logID, true, now)
				if uerr != nil {
					return uerr
				}
				if affected == 1 && item.log.VariantID != nil && *item.log.VariantID > 0 {
					variantCounts[*item.log.VariantID]++
				}
				continue
			case mailmodel.LogStatusSuppressed:
				if _, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "suppressed", &logID, true, now); uerr != nil {
					return uerr
				}
				continue
			case mailmodel.LogStatusFailed:
				if _, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "failed", &logID, true, now); uerr != nil {
					return uerr
				}
				continue
			}

			in, perr := s.PrepareOutbound(item.in, logID)
			if perr != nil {
				snapAffected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "failed", &logID, true, now)
				if uerr != nil {
					return uerr
				}
				if snapAffected != 1 {
					return errors.New("快照行领取租约已失效，回滚事务")
				}
				logAffected, lerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
					"status":        mailmodel.LogStatusFailed,
					"error_kind":    "prepare",
					"error_message": perr.Error(),
				})
				if lerr != nil {
					return lerr
				}
				if logAffected == 1 {
					failedCount++
				}
				continue
			}

			snapAffected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "queued", &logID, true, now)
			if uerr != nil {
				return uerr
			}
			if snapAffected != 1 {
				return errors.New("快照行领取租约已失效，回滚事务")
			}
			if qerr := queue.EnqueueTx(ctx, tx, TaskMailSend, mailSendPayloadOf(in, logID),
				queue.WithQueue("default"),
				queue.WithMaxRetry(3),
				queue.WithTaskID(item.opKey),
				queue.WithUnique(24*time.Hour),
			); qerr != nil {
				return qerr
			}
			if in.VariantID > 0 {
				variantCounts[in.VariantID]++
			}
		}
		if failedCount > 0 {
			if cerr := s.m.IncrCampaignCountsTx(ctx, tx, campaignID, 0, failedCount); cerr != nil {
				return cerr
			}
		}
		return s.m.IncVariantSentCountsTx(ctx, tx, variantCounts)
	})
}

// dispatchPendingNonTxMode 模式 B：非事务队列/队列关闭。严禁在入队前将快照标为 queued；
// 依次走 claimed（回填 log_id）→ enqueuing（入队围栏）→ queued/failed。
func (s *Service) dispatchPendingNonTxMode(
	ctx context.Context,
	campaignID uint64,
	claimToken string,
	pendingLogs []*mailmodel.MailLogEntity,
	pendingItems []renderedCampaignItem,
	now time.Time,
) error {
	ready := make([]renderedCampaignItem, 0, len(pendingItems))
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if _, lerr := s.m.CreateOrGetCampaignLogsTx(ctx, tx, pendingLogs); lerr != nil {
			return lerr
		}
		logIDUpdates := make([]mailmodel.SnapshotRowLogUpdate, 0, len(pendingItems))
		variantCounts := make(map[uint64]int)
		for _, item := range pendingItems {
			logID := item.log.ID
			switch item.log.Status {
			case mailmodel.LogStatusSent, mailmodel.LogStatusDelivered:
				affected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "queued", &logID, true, now)
				if uerr != nil {
					return uerr
				}
				if affected == 1 && item.log.VariantID != nil && *item.log.VariantID > 0 {
					variantCounts[*item.log.VariantID]++
				}
			case mailmodel.LogStatusSuppressed:
				if _, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "suppressed", &logID, true, now); uerr != nil {
					return uerr
				}
			case mailmodel.LogStatusFailed:
				if _, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "claimed", claimToken, "failed", &logID, true, now); uerr != nil {
					return uerr
				}
			default:
				logIDUpdates = append(logIDUpdates, mailmodel.SnapshotRowLogUpdate{ID: item.rowID, LogID: logID})
				ready = append(ready, item)
			}
		}
		if len(logIDUpdates) > 0 {
			updatedIDs, uerr := s.m.SetSnapshotRecipientLogIDsTx(ctx, tx, campaignID, "claimed", claimToken, logIDUpdates, now)
			if uerr != nil {
				return uerr
			}
			allowed := make(map[uint64]bool, len(updatedIDs))
			for _, id := range updatedIDs {
				allowed[id] = true
			}
			filtered := ready[:0]
			for _, item := range ready {
				if allowed[item.rowID] {
					filtered = append(filtered, item)
				}
			}
			ready = filtered
		}
		return s.m.IncVariantSentCountsTx(ctx, tx, variantCounts)
	}); err != nil {
		return err
	}

	for _, item := range ready {
		logID := item.log.ID
		in, perr := s.PrepareOutbound(item.in, logID)
		if perr != nil {
			if terr := s.markRecipientAndLogFailedTx(ctx, campaignID, item.rowID, "claimed", claimToken, logID, "prepare", perr.Error(), now); terr != nil {
				return terr
			}
			continue
		}

		// 队列未启用时本地即可确定无法入队，不进入 enqueuing，避免计数写瞬时失败回滚后误判为 uncertain。
		if !queue.IsInited() {
			if terr := s.markRecipientAndLogFailedTx(ctx, campaignID, item.rowID, "claimed", claimToken, logID, "enqueue", "队列未启用，无法异步投递邮件", now); terr != nil {
				return terr
			}
			continue
		}

		var markedEnqueuing bool
		if terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			affected, uerr := s.m.MarkSnapshotRecipientEnqueuingTx(ctx, tx, campaignID, item.rowID, logID, claimToken, now)
			if uerr != nil {
				return uerr
			}
			markedEnqueuing = affected == 1
			return nil
		}); terr != nil {
			return terr
		}
		if !markedEnqueuing {
			continue
		}

		if qerr := s.enqueueOutboundWithTaskID(in, logID, item.opKey); qerr != nil {
			if terr := s.markRecipientAndLogFailedTx(ctx, campaignID, item.rowID, "enqueuing", claimToken, logID, "enqueue", qerr.Error(), now); terr != nil {
				return terr
			}
			continue
		}

		// 入队已成功：若回执写库失败，保留 enqueuing 状态并返回错误，交由下次恢复核对。
		if terr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			affected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, item.rowID, "enqueuing", claimToken, "queued", &logID, true, now)
			if uerr != nil {
				return uerr
			}
			if affected == 1 && in.VariantID > 0 {
				return s.m.IncVariantSentCountsTx(ctx, tx, map[uint64]int{in.VariantID: 1})
			}
			return nil
		}); terr != nil {
			return terr
		}
	}
	return nil
}

func (s *Service) markRecipientAndLogFailedTx(ctx context.Context, campaignID, rowID uint64, fromStatus, claimToken string, logID uint64, errKind, errMsg string, now time.Time) error {
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		snapAffected, uerr := s.m.TransitionSnapshotRecipientTx(ctx, tx, campaignID, rowID, fromStatus, claimToken, "failed", &logID, true, now)
		if uerr != nil {
			return uerr
		}
		if snapAffected != 1 {
			return nil
		}
		logAffected, lerr := s.m.UpdateLogResultIfStatusTx(ctx, tx, logID, []string{mailmodel.LogStatusPending}, map[string]any{
			"status":        mailmodel.LogStatusFailed,
			"error_kind":    errKind,
			"error_message": errMsg,
		})
		if lerr != nil {
			return lerr
		}
		if logAffected == 1 {
			return s.m.IncrCampaignCountsTx(ctx, tx, campaignID, 0, 1)
		}
		return nil
	})
}

// afterDispatchBatch 在快照翻页结束后收尾：A/B 阶段 1 不结束（等胜者），
// 阶段 2 与普通活动直接 finish；A/B 无变体配置时按普通活动处理。
func (s *Service) afterDispatchBatch(ctx context.Context, c *mailmodel.MailCampaignEntity, phase string, lastID uint64) error {
	if c == nil {
		return nil
	}
	if c.ABEnabled && phase == campaignPhaseTest {
		variants, verr := s.m.ListVariants(ctx, c.ID)
		if verr != nil {
			return verr
		}
		if len(variants) == 0 {
			// 配了 A/B 却没有变体：按普通活动整批发送，避免活动永远停在 sending。
			return s.resumeFullDispatch(ctx, c.ID)
		}
		return nil
	}
	return s.finishCampaign(ctx, c.ID)
}

// resumeFullDispatch 把 A/B 活动切到补发阶段：把所有 pending 行（含阶段 1 未发的样本外）
// 用当前胜者/基线模板重新入队展开。
func (s *Service) resumeFullDispatch(ctx context.Context, campaignID uint64) error {
	if err := s.m.UpdateCampaignFields(ctx, campaignID, map[string]any{
		"ab_sample_pct": 0, "update_time": time.Now(),
	}); err != nil {
		return err
	}
	return enqueueCampaignDispatch(CampaignDispatchPayload{CampaignID: campaignID, AfterID: 0, Phase: campaignPhaseFull})
}

// campaignBodyFor 选择本条收件人的主题与正文：A/B 阶段 1 按分桶选变体，
// 阶段 2 固定用胜者（无胜者回落基线），并返回变体 ID 供日志回填。
func (s *Service) campaignBodyFor(ctx context.Context, c *mailmodel.MailCampaignEntity, tpl *mailmodel.MailTemplateEntity,
	contact *mailmodel.MailContactEntity, baseVars map[string]any,
	abVariants []*mailmodel.MailCampaignVariantEntity, phase string, winner *mailmodel.MailCampaignVariantEntity) (subject, html, text string, variantID uint64, err error) {
	vars := map[string]any{"email": contact.Email}
	for k, v := range baseVars {
		vars[k] = v
	}
	if contact.Name != nil {
		vars["name"] = *contact.Name
	}
	sendHTML, sendText := bodyOf(tpl)
	baseSubject := messageSubject(c.Subject, tpl.Subject)
	var v *mailmodel.MailCampaignVariantEntity
	if c.ABEnabled {
		if phase == campaignPhaseFull {
			v = winner
		} else {
			v = ABVariantFor(contact.ID, abVariants, c.ABSamplePct)
		}
	}
	if v != nil {
		variantID = v.ID
		if strings.TrimSpace(v.Subject) != "" {
			baseSubject = v.Subject
		}
		if v.TemplateID != nil {
			if vt, verr := s.m.GetTemplateByID(ctx, *v.TemplateID); verr == nil {
				sendHTML, sendText = bodyOf(vt)
			}
		}
	}
	// 正式发送用宽松渲染：缺变量留空并记日志，模板里写错一个变量不该让整批失败。
	subject, html, text, missing, rerr := RenderTemplateLenient(baseSubject, sendHTML, sendText, vars)
	if len(missing) > 0 {
		logger.Scene("mail").With("campaign_id", c.ID).With("contact_id", contact.ID).
			With("missing", missing).Warn("活动模板渲染缺少变量，已按空值处理")
	}
	return subject, html, text, variantID, rerr
}

// normalizeCampaignPhase 归一阶段：非 A/B 活动恒为 full；A/B 活动未指定时按 test。
func normalizeCampaignPhase(phase string, abEnabled bool) string {
	if !abEnabled {
		return campaignPhaseFull
	}
	if phase == campaignPhaseFull {
		return campaignPhaseFull
	}
	return campaignPhaseTest
}

// failCampaign 把活动置 failed 并留下原因。
func (s *Service) failCampaign(ctx context.Context, campaignID uint64, reason string) error {
	if err := s.m.UpdateCampaignFields(ctx, campaignID, map[string]any{
		"status": mailmodel.CampaignStatusFailed, "update_time": time.Now(),
	}); err != nil {
		return err
	}
	logger.Scene("mail").With("campaign_id", campaignID).Warn("活动已置失败：" + reason)
	return nil
}

func (s *Service) finishCampaign(ctx context.Context, campaignID uint64) error {
	unresolved, detail, err := s.settleCampaign(ctx, campaignID, false)
	if err != nil {
		return err
	}
	if unresolved > 0 {
		return fmt.Errorf("活动 %d 仍有 %d 条未解决受众（%v），禁止结束为 sent", campaignID, unresolved, detail)
	}
	return nil
}

// applyLateReceiptsTx 按终态批量迁移，仅对实际推进的成功行累计变体计数。
func (s *Service) applyLateReceiptsTx(ctx context.Context, tx *gorm.DB, campaignID uint64, receipts []mailmodel.LateReceipt, now time.Time) error {
	if len(receipts) == 0 {
		return nil
	}
	groups := map[string][]mailmodel.SnapshotRowLogUpdate{}
	variants := map[uint64]uint64{}
	for _, r := range receipts {
		var status string
		switch r.Status {
		case mailmodel.LogStatusSent, mailmodel.LogStatusDelivered:
			status = "queued"
			variants[r.RecipientID] = r.VariantID
		case mailmodel.LogStatusSuppressed:
			status = "suppressed"
		case mailmodel.LogStatusFailed:
			status = "failed"
		default:
			continue
		}
		groups[status] = append(groups[status], mailmodel.SnapshotRowLogUpdate{ID: r.RecipientID, LogID: r.LogID})
	}
	counts := map[uint64]int{}
	for status, items := range groups {
		ids, err := s.m.BatchTransitionSnapshotRecipientsWithLogTx(ctx, tx, campaignID, "uncertain", "", status, true, items, now)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if v := variants[id]; v != 0 {
				counts[v]++
			}
		}
	}
	return s.m.IncVariantSentCountsTx(ctx, tx, counts)
}

// settleCampaign 串行核对同一活动的迟到回执。即使仍有未知结果，也提交已核实的行和变体计数。
// 定时核对不能代替 A/B 选胜者，只有正式补发阶段才能结束活动。
func (s *Service) settleCampaign(ctx context.Context, campaignID uint64, scheduled bool) (unresolved int64, detail map[string]int64, err error) {
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		campaigns, e := s.m.CampaignsByIDsTx(ctx, tx, []uint64{campaignID})
		if e != nil {
			return e
		}
		if len(campaigns) == 0 || campaigns[0].Status != mailmodel.CampaignStatusSending {
			return nil
		}
		now := time.Now()
		receipts, e := s.m.LateReceiptsTx(ctx, tx, campaignID, campaignDispatchBatch)
		if e != nil {
			return e
		}
		if e = s.applyLateReceiptsTx(ctx, tx, campaignID, receipts, now); e != nil {
			return e
		}
		unresolved, detail, e = s.m.CountUnresolvedSnapshotRecipientsTx(ctx, tx, campaignID)
		if e != nil || unresolved > 0 {
			return e
		}
		if scheduled && campaigns[0].ABEnabled {
			variants, e := s.m.LockVariantsTx(ctx, tx, campaignID)
			if e != nil {
				return e
			}
			winner := false
			for _, v := range variants {
				winner = winner || v.IsWinner
			}
			if len(variants) > 0 && !winner {
				return nil
			}
		}
		_, e = s.m.FinishCampaignIfSendingTx(ctx, tx, campaignID, now)
		return e
	})
	return
}

func newCampaignLogEntity(campaignID, contactID uint64, to, templateKey, subject string, accountID uint64, status, errMsg string, variantID uint64, dispatchRound int) *mailmodel.MailLogEntity {
	e := &mailmodel.MailLogEntity{
		ToEmail:       strings.TrimSpace(to),
		Status:        status,
		CampaignID:    &campaignID,
		ContactID:     &contactID,
		DispatchRound: dispatchRound,
		TemplateKey:   strPtr(strings.TrimSpace(templateKey)),
	}
	if variantID > 0 {
		e.VariantID = &variantID
	}
	if strings.TrimSpace(subject) != "" {
		e.Subject = strPtr(subject)
	}
	if accountID > 0 {
		e.AccountID = &accountID
	}
	if strings.TrimSpace(errMsg) != "" {
		e.ErrorMessage = strPtr(errMsg)
		e.ErrorKind = strPtr("render")
	}
	return e
}

func (s *Service) writeCampaignLog(ctx context.Context, campaignID, contactID uint64, to, templateKey, subject string, accountID uint64, status, errMsg string) (id uint64, err error) {
	return s.writeCampaignLogFor(ctx, campaignID, contactID, to, templateKey, subject, accountID, status, errMsg, 0)
}

// writeCampaignLogFor 写入活动发送日志；variantID > 0 时记下 A/B 归属（事件回填用）。
func (s *Service) writeCampaignLogFor(ctx context.Context, campaignID, contactID uint64, to, templateKey, subject string, accountID uint64, status, errMsg string, variantID uint64) (id uint64, err error) {
	e := newCampaignLogEntity(campaignID, contactID, to, templateKey, subject, accountID, status, errMsg, variantID, 1)
	if err = s.m.CreateLog(ctx, e); err != nil {
		return 0, err
	}
	return e.ID, nil
}

const TaskMailSend = "mail:send"

type MailSendPayload struct {
	LogID     uint64            `json:"log_id"`
	AccountID uint64            `json:"account_id"`
	Purpose   string            `json:"purpose,omitempty"`
	To        string            `json:"to"`
	Subject   string            `json:"subject"`
	HTML      string            `json:"html"`
	Text      string            `json:"text"`
	Headers   map[string]string `json:"headers,omitempty"`
}

var mailSendTask = queue.NewTask(TaskMailSend, queue.WithQueue("default"), queue.WithMaxRetry(3))

func enqueueMailSend(p MailSendPayload) error {
	return enqueueMailSendWithOpts(p)
}

func enqueueMailSendWithOpts(p MailSendPayload, opts ...queue.Option) error {
	if !queue.IsInited() {
		return errors.New("队列未启用，无法异步投递邮件")
	}
	return mailSendTask.Enqueue(p, opts...)
}

const TaskMailCampaignDispatch = "mail:campaign_dispatch"

type CampaignDispatchPayload struct {
	CampaignID uint64 `json:"campaign_id"`
	AfterID    uint64 `json:"after_id"`
	// Phase 是 A/B 阶段：test（样本组）/ full（胜者补发）；普通活动为空。
	Phase string `json:"phase,omitempty"`
}

var campaignDispatchTask = queue.NewTask(TaskMailCampaignDispatch, queue.WithQueue("default"), queue.WithMaxRetry(3))

func enqueueCampaignDispatch(p CampaignDispatchPayload) error {
	if !queue.IsInited() {
		return errors.New("队列未启用，无法异步展开群发")
	}
	return campaignDispatchTask.Enqueue(p)
}

// RegisterSendTaskHandlers 登记发信与活动展开处理器，复用本服务实例。
func (s *Service) RegisterSendTaskHandlers() {
	queue.Register(TaskMailSend, s.handleMailSend)
	queue.Register(TaskMailCampaignDispatch, s.handleCampaignDispatch)
}

func (s *Service) handleCampaignDispatch(ctx context.Context, raw []byte) error {
	var p CampaignDispatchPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if p.CampaignID == 0 {
		return errors.New("展开任务载荷缺少 campaign_id")
	}
	return s.DispatchCampaign(ctx, p)
}

// handleMailSend 是队列侧的投递处理器，与同步路径共用同一份结果处理。
func (s *Service) handleMailSend(ctx context.Context, raw []byte) error {
	{
		var p MailSendPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		if p.LogID == 0 || strings.TrimSpace(p.To) == "" {
			return errors.New("投递任务载荷缺少 log_id 或收件人")
		}

		svc := s

		logRow, err := svc.m.GetLog(ctx, p.LogID)
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 日志已被保留期清理：没有可投递对象，按已处理结束。
			return nil
		}
		if logRow.Status != mailmodel.LogStatusPending {
			return nil
		}

		var campaignID uint64
		if logRow.CampaignID != nil {
			campaignID = *logRow.CampaignID
		}
		in := OutboundInput{
			Source:     SendSourceAutomation,
			Purpose:    SendPurposeTransactional,
			AccountID:  p.AccountID,
			To:         p.To,
			Subject:    p.Subject,
			HTML:       p.HTML,
			Text:       p.Text,
			Headers:    p.Headers,
			CampaignID: campaignID,
		}
		if logRow.ContactID != nil {
			in.ContactID = *logRow.ContactID
		}
		// 活动日志或显式标记为营销用途的队列发送均按营销口径做限速与风控：取不到令牌不算失败，延迟重投。
		if campaignID > 0 || p.Purpose == string(SendPurposeMarketing) {
			in.Purpose = SendPurposeMarketing
			blocked, err := svc.isSuppressed(ctx, in.To, in.Purpose)
			if err != nil {
				return err
			}
			if blocked {
				_, uerr := svc.m.UpdateLogResultIfStatusTx(ctx, nil, p.LogID, []string{mailmodel.LogStatusPending}, map[string]any{
					"status": mailmodel.LogStatusSuppressed,
				})
				return uerr
			}
			wait, rerr := svc.acquireMarketingSlot(ctx, in, p.LogID)
			if rerr != nil && !errors.Is(rerr, errRiskBlocked) {
				return rerr
			}
			if wait > 0 {
				return enqueueMailSendAt(p, time.Now().Add(wait))
			}
			if errors.Is(rerr, errRiskBlocked) {
				// acquireMarketingSlot 已在同事务内条件迁移 pending->failed 并累加 failed_count。
				return nil
			}
		}
		_, derr := svc.DeliverSync(ctx, in, p.LogID)
		if derr != nil {
			// 临时错误返回给队列重试；重试耗尽后由 asynq 归档，日志保留 failed。
			return derr
		}
		return nil
	}
}

const (
	mailEventRetainDays = 180

	mailRetentionBatch = 500

	mailRetentionInterval = 24 * time.Hour

	mailTotalsSweepLimit = 500
)

func (s *Service) EnsureCampaignTotals(ctx context.Context, cutoff time.Time) (fixed int, err error) {
	if s == nil || s.m == nil {
		return 0, nil
	}
	ids, lerr := s.m.ListCampaignsWithExpiredEvents(ctx, cutoff, mailTotalsSweepLimit)
	if lerr != nil {
		return 0, lerr
	}
	if len(ids) == 0 {
		return 0, nil
	}
	// 与 CampaignReport 同口径：一次 GROUP BY campaign_id, event_type 统计去重人数，消除 2N 查询。
	countsByCampaign, cerr := s.m.DistinctEventCountsByCampaigns(ctx, ids, []string{mailmodel.EventTypeOpen, mailmodel.EventTypeClick})
	if cerr != nil {
		return 0, cerr
	}
	for _, id := range ids {
		evCounts := countsByCampaign[id]
		n, uerr := s.m.SetCampaignEventTotalsIfUnset(ctx, id, evCounts[mailmodel.EventTypeOpen], evCounts[mailmodel.EventTypeClick])
		if uerr != nil {
			logger.Scene("mail").With("campaign_id", id).Error(uerr, "固化活动事件汇总失败")
			continue
		}
		if n > 0 {
			fixed++
		}
	}
	return fixed, nil
}

func (s *Service) PurgeRetention(ctx context.Context) (deleted int64, err error) {
	if s == nil || s.m == nil {
		return 0, nil
	}
	now := time.Now().UTC()
	retain := mailEventRetainDays * 24 * time.Hour
	cutoff := now.Add(-retain)
	fixed, ferr := s.EnsureCampaignTotals(ctx, cutoff)
	if ferr != nil {
		logger.Scene("mail").Error(ferr, "固化活动事件汇总失败")
	} else if fixed > 0 {
		logger.Scene("mail").With("fixed", fixed).Info("已固化活动事件汇总")
	}
	tasks := []retention.Task{
		{
			Name: "mail_campaign_events", Table: "mail_campaign_events", TimeColumn: "create_time",
			Retain: retain, BatchSize: mailRetentionBatch,
			Note: "一次打开/点击一行；报表用「固化汇总 + 保留期内明细」，因此明细可过期清理",
			Sweep: func(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
				return s.m.DeleteEventsBefore(ctx, cutoff, limit)
			},
		},
		{
			Name: "mail_logs", Table: "mail_logs", TimeColumn: "create_time",
			Retain: retain, BatchSize: mailRetentionBatch,
			Note: "逐封发送留档；可追溯价值随时间衰减，异常排查窗口远小于保留期",
			Sweep: func(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
				return s.m.DeleteLogsBefore(ctx, cutoff, limit)
			},
		},
		{
			Name: "mail_automation_node_logs", Table: "mail_automation_node_logs", TimeColumn: "create_time",
			Retain: retain, BatchSize: mailRetentionBatch,
			Note: "自动化流程逐节点一行（启用后增长最快）；按「最近发生了什么」的排障视图定位而非常年留档",
			Sweep: func(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
				return s.m.DeleteNodeLogsBefore(ctx, cutoff, limit)
			},
		},
	}
	outcomes := retention.RunAll(ctx, tasks, now)
	total, failed := retention.Summary(outcomes)
	if len(failed) > 0 {
		logger.Scene("mail").With("failed", failed).Warn("邮件保留期任务部分失败")
	}
	if total > 0 {
		logger.Scene("mail").With("deleted", total).Info("已清理过期邮件明细")
	}
	return total, nil
}

// StartMailRetentionScheduler 启动邮件明细保留期清理；返回的 stop 取消循环并等待在途一轮结束。
//
// ctx 是进程/装配级上下文：收尾时先 cancel、再 stop 等待，最后关数据库。
func StartMailRetentionScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() {
		return func() {}
	}
	return startMailRetentionScheduler(ctx, svc, mailRetentionInterval)
}

// StartMailRetentionSchedulerWithInterval 与上同，只是显式指定间隔（测试与运维用）。
func StartMailRetentionSchedulerWithInterval(ctx context.Context, svc *Service, interval time.Duration) func() {
	return startMailRetentionScheduler(ctx, svc, interval)
}

func startMailRetentionScheduler(ctx context.Context, svc *Service, interval time.Duration) func() {
	if svc == nil {
		return func() {}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if interval <= 0 {
		interval = mailRetentionInterval
	}
	loopCtx, cancelLoop := context.WithCancel(ctx)
	wait := lifecycle.PeriodicTask{
		Interval: interval,
		Timeout:  10 * time.Minute,
		Round: func(runCtx context.Context) {
			if _, err := svc.PurgeRetention(runCtx); err != nil {
				logger.Scene("mail").Error(err, "邮件明细保留期清理失败（下一轮重试）")
			}
		},
		OnPanic: func(r any) {
			logger.Scene("mail").Error(fmt.Errorf("panic: %v", r),
				"邮件明细保留期清理单轮 panic（已收敛，下一轮照常；不影响进程）")
		},
	}.Start(loopCtx)

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() {
			cancelLoop()
			wait()
		})
	}
}

func (s *Service) CampaignReport(ctx context.Context, campaignID uint64, page, pageSize int) (res *maildto.CampaignReport, err error) {
	if campaignID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	c, err := s.m.GetCampaign(ctx, campaignID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	if err != nil {
		return nil, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}

	res = &maildto.CampaignReport{
		Campaign: *campaignItemOf(c),
		Sent:     c.SentCount,
		Failed:   c.FailedCount,
		Target:   c.TotalCount,
	}

	// 单条 GROUP BY event_type 一次取回全部去重人数与总事件数（严格保持 is_bot = false）。
	stats, err := s.m.EventStatsByType(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	res.Opened = stats[mailmodel.EventTypeOpen].DistinctContacts
	res.Clicked = stats[mailmodel.EventTypeClick].DistinctContacts
	res.Unsubscribed = stats[mailmodel.EventTypeUnsubscribe].DistinctContacts
	res.Complained = stats[mailmodel.EventTypeComplaint].DistinctContacts
	res.Bounced = stats[mailmodel.EventTypeBounce].DistinctContacts
	// 180 天事件保留期清理后明细归零，回退读取已固化的 open_count / click_count。
	if int64(c.OpenCount) > res.Opened {
		res.Opened = int64(c.OpenCount)
	}
	if int64(c.ClickCount) > res.Clicked {
		res.Clicked = int64(c.ClickCount)
	}
	res.OpenEvents = stats[mailmodel.EventTypeOpen].Total
	if res.OpenEvents < res.Opened {
		res.OpenEvents = res.Opened
	}
	res.ClickEvents = stats[mailmodel.EventTypeClick].Total
	if res.ClickEvents < res.Clicked {
		res.ClickEvents = res.Clicked
	}

	delivered := res.Target - res.Failed
	if delivered > 0 {
		res.OpenRate = round1(float64(res.Opened) / float64(delivered) * 100)
		res.ClickRate = round1(float64(res.Clicked) / float64(delivered) * 100)
	}

	links, err := s.m.ClickRanking(ctx, campaignID, 20)
	if err != nil {
		return nil, err
	}
	res.Links = make([]maildto.LinkStat, 0, len(links))
	for _, l := range links {
		res.Links = append(res.Links, maildto.LinkStat{URL: l.URL, Total: l.Total, Contacts: l.Contacts})
	}

	res.Page, res.PageSize = page, pageSize
	rows, total, err := s.m.ListRecipients(ctx, campaignID, pagination.PageOffset(page, pageSize), pageSize)
	if err != nil {
		return nil, err
	}
	// 只重取收件人这一段：事件统计与点击排行与页码无关，不重复查询。
	if clamped := pagination.ClampPage(page, pageSize, total); clamped != page {
		res.Page = clamped
		rows, total, err = s.m.ListRecipients(ctx, campaignID, pagination.PageOffset(clamped, pageSize), pageSize)
		if err != nil {
			return nil, err
		}
	}
	res.Total = total
	res.Pagination = pagination.NewPage(total, res.Page, pageSize)
	res.Recipients = make([]maildto.RecipientItem, 0, len(rows))
	for _, r := range rows {
		item := maildto.RecipientItem{
			ContactID: r.ContactID,
			Email:     r.Email,
			Status:    r.Status,
			Opened:    r.Opened,
			Clicked:   r.Clicked,
		}
		if r.Name != nil {
			item.Name = *r.Name
		}
		if r.SentAt != nil {
			item.SentAt = r.SentAt.Format(time.RFC3339)
		}
		if r.ErrorKind != nil {
			item.ErrorKind = *r.ErrorKind
		}
		res.Recipients = append(res.Recipients, item)
	}
	return res, nil
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// segmentIDPtr 把 0 归为 nil（不选分群 = 全部已订阅）。
func segmentIDPtr(id uint64) *uint64 {
	if id == 0 {
		return nil
	}
	return &id
}

// nullableSegmentID 是更新活动时的字段值：nil 表示清空分群。
func nullableSegmentID(id uint64) any {
	if id == 0 {
		return nil
	}
	return id
}

// snapshotAudience 先清空旧受众快照再分批写入本次符合条件的联系人，避免重跑时旧分群残留误发。
func (s *Service) snapshotAudience(ctx context.Context, campaignID uint64, cond *SegmentCondition) error {
	if err := s.m.ClearSnapshotRecipients(ctx, campaignID); err != nil {
		return err
	}
	var afterID uint64
	for {
		batch, err := s.m.ListContactsByCondition(ctx, cond.SQL, cond.Args, afterID, campaignDispatchBatch)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		ids := make([]uint64, 0, len(batch))
		for _, c := range batch {
			ids = append(ids, c.ID)
		}
		if _, err := s.m.SnapshotRecipients(ctx, campaignID, ids); err != nil {
			return err
		}
		afterID = batch[len(batch)-1].ID
		if len(batch) < campaignDispatchBatch {
			return nil
		}
	}
}

func newCampaignDraft(req *maildto.SaveCampaignReq) *mailmodel.MailCampaignEntity {
	e := &mailmodel.MailCampaignEntity{
		Name:       strings.TrimSpace(req.Name),
		AccountID:  req.AccountID,
		TemplateID: req.TemplateID,
		Subject:    strings.TrimSpace(req.Subject),
		Status:     mailmodel.CampaignStatusDraft,
		CreateBy:   req.OperatorID,
	}
	e.SegmentID = segmentIDPtr(req.SegmentID)
	if req.Variables != nil {
		e.Variables = mailmodel.JSONMap(req.Variables)
	}
	return e
}
