package cartservice

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	cartmodel "go_wp/internal/module/cart/model"
	mailcontract "go_wp/internal/module/mail/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
)

const recoverySequenceTask = "cart.recovery-step"
const recoveryAttemptTTL = 3 * time.Minute

func defaultRecoverySteps() []cartdto.RecoveryStepConfig {
	return []cartdto.RecoveryStepConfig{{Key: "reminder", Minutes: 0, TemplateKey: "cart_abandoned", Enabled: true}, {Key: "followup", Minutes: 1440, TemplateKey: "cart_abandoned", Enabled: false}, {Key: "final", Minutes: 2880, TemplateKey: "cart_abandoned", Enabled: false}}
}
func validateRecoverySteps(steps []cartdto.RecoveryStepConfig) error {
	if len(steps) != 3 {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	keys := map[string]bool{}
	expected := []string{"reminder", "followup", "final"}
	for index, step := range steps {
		if (step.Key != "reminder" && step.Key != "followup" && step.Key != "final") || keys[step.Key] || step.Minutes < 0 || step.Minutes > 43200 || len(strings.TrimSpace(step.TemplateKey)) == 0 || len(step.TemplateKey) > 64 {
			return cartenums.Err(cartenums.ErrInvalidParam)
		}
		keys[step.Key] = true
		if step.Key != expected[index] {
			return cartenums.Err(cartenums.ErrInvalidParam)
		}
		if step.Enabled {
			if index > 0 && step.Minutes < 1 {
				return cartenums.Err(cartenums.ErrInvalidParam)
			}
		}
	}
	if !steps[0].Enabled || steps[0].Key != "reminder" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	return nil
}
func stepsFromRecoveryForm(form *cartdto.CartSettingsFormReq) []cartdto.RecoveryStepConfig {
	a, e1 := strconv.Atoi(form.FirstDelay)
	b, e2 := strconv.Atoi(form.FollowupDelay)
	c, e3 := strconv.Atoi(form.FinalDelay)
	if e1 != nil || e2 != nil || e3 != nil {
		return nil
	}
	return []cartdto.RecoveryStepConfig{{Key: "reminder", Minutes: a, TemplateKey: strings.TrimSpace(form.FirstTemplate), Enabled: true}, {Key: "followup", Minutes: b, TemplateKey: strings.TrimSpace(form.FollowupTemplate), Enabled: form.FollowupEnabled == "1"}, {Key: "final", Minutes: c, TemplateKey: strings.TrimSpace(form.FinalTemplate), Enabled: form.FinalEnabled == "1"}}
}
func recoveryDigest(fields ...string) string {
	raw := []byte{}
	for _, field := range fields {
		raw = binary.AppendUvarint(raw, uint64(len(field)))
		raw = append(raw, field...)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func recoveryFingerprint(snap *cartmodel.SnapshotEntity) string {
	return recoveryDigest(snap.SiteID, strings.ToLower(strings.TrimSpace(snap.Email)), string(snap.Items), snap.Currency, strconv.FormatInt(snap.Total, 10), snap.LastActiveAt.UTC().Format(time.RFC3339Nano))
}
func recoveryRevision(st *cartdto.CartSettingsResp) string {
	fields := []string{strconv.FormatBool(st.TrackingEnabled), strconv.FormatBool(st.RecoveryEnabled), strconv.FormatBool(st.RecoveryEmailEnabled), strconv.Itoa(st.AbandonAfterMinutes), strconv.FormatBool(st.RecoverySequenceEnabled)}
	if st.RecoverySequenceSince != nil {
		fields = append(fields, st.RecoverySequenceSince.UTC().Format(time.RFC3339Nano))
	}
	for _, step := range st.RecoverySteps {
		fields = append(fields, step.Key, strconv.Itoa(step.Minutes), step.TemplateKey, strconv.FormatBool(step.Enabled))
	}
	return recoveryDigest(fields...)
}
func recoveryEligible(snap *cartmodel.SnapshotEntity, st *cartdto.CartSettingsResp, now time.Time) bool {
	return snap != nil && st != nil && st.TrackingEnabled && st.RecoveryEnabled && st.RecoveryEmailEnabled && snap.Status == "active" && snap.RecoveredAt == nil && snap.LastOrderID == nil && strings.TrimSpace(snap.Email) != "" && !snap.LastActiveAt.After(now.Add(-time.Duration(st.AbandonAfterMinutes)*time.Minute))
}
func (s *Service) startRecoverySequence(ctx context.Context, project string, snap *cartmodel.SnapshotEntity, st *cartdto.CartSettingsResp, now time.Time, automatic bool, operator uint64) error {
	if !recoveryEligible(snap, st, now) || !s.recoveryEnabled(project, snap.SiteID) {
		return cartenums.Err(cartenums.ErrRecoveryOff)
	}
	if err := validateRecoverySteps(st.RecoverySteps); err != nil {
		return err
	}
	if automatic && (!st.RecoverySequenceEnabled || st.RecoverySequenceSince == nil || snap.LastActiveAt.Before(*st.RecoverySequenceSince)) {
		return cartenums.Err(cartenums.ErrRecoveryOff)
	}
	return s.snapshots.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
		current, err := s.snapshots.LockRecoverySnapshotTx(tx, project, snap.SiteID, snap.ID)
		if err != nil {
			return err
		}
		if !recoveryEligible(current, st, now) {
			return cartenums.Err(cartenums.ErrRecoveryOff)
		}
		revision, fingerprint := recoveryRevision(st), recoveryFingerprint(current)
		existing, err := s.snapshots.LockRecoveryCycleTx(tx, project, current.ID, fingerprint)
		if err == nil {
			return s.reconcileRecoveryPlanTx(tx, existing, st, now)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		unresolved, err := s.snapshots.HasUnresolvedRecoveryTx(tx, project, current.ID, current.Email)
		if err != nil {
			return err
		}
		if unresolved {
			return facing.WithStatus(cartenums.Err(cartenums.ErrInvalidParam), 409)
		}
		if err := s.snapshots.CancelOtherRecoveryRunsTx(tx, project, current.ID, revision, fingerprint, now); err != nil {
			return err
		}
		start := current.LastActiveAt.Add(time.Duration(st.AbandonAfterMinutes) * time.Minute)
		if start.Before(now) {
			start = now
		}
		if current.RecoveryEmailSentAt != nil && current.RecoveryEmailSentAt.Add(24*time.Hour).After(start) {
			start = current.RecoveryEmailSentAt.Add(24 * time.Hour)
		}
		run := &cartmodel.RecoveryRun{Automatic: automatic, OperatorID: operator, SourceActiveAt: current.LastActiveAt, StartAfter: start, SourceItems: current.Items, SourceTotal: current.Total, SourceCurrency: current.Currency, ID: uuid.NewString(), ProjectID: project, SiteID: current.SiteID, SnapshotID: current.ID, Revision: revision, Fingerprint: fingerprint, Email: current.Email, State: "active", CreateTime: now, UpdateTime: now}
		rows := []cartmodel.RecoveryStep{}
		due := start
		for index, config := range st.RecoverySteps {
			state := "cancelled"
			if config.Enabled {
				state = "queued"
				due = due.Add(time.Duration(config.Minutes) * time.Minute)
			}
			rows = append(rows, cartmodel.RecoveryStep{ID: uuid.NewString(), ProjectID: project, SiteID: current.SiteID, RunID: run.ID, StepKey: config.Key, Position: index + 1, WaitMinutes: config.Minutes, TemplateKey: config.TemplateKey, DueAt: due, DispatchAfter: due, State: state, Round: 1, CreateTime: now, UpdateTime: now})
		}
		return s.snapshots.CreateRecoveryRunTx(tx, run, rows)
	})
}

// reconcileRecoveryPlanTx 只改尚未尝试的步骤；已发送、发送中和未知结果跨配置保留同一身份与事实。
func (s *Service) reconcileRecoveryPlanTx(tx *gorm.DB, run *cartmodel.RecoveryRun, st *cartdto.CartSettingsResp, now time.Time) error {
	revision := recoveryRevision(st)
	if run.Revision == revision {
		return nil
	}
	if run.State == "cancelled" || run.State == "suppressed" {
		return nil
	}
	steps, err := s.snapshots.RecoveryStepsTx(tx, run.ID)
	if err != nil {
		return err
	}
	configs := map[string]cartdto.RecoveryStepConfig{}
	for _, config := range st.RecoverySteps {
		configs[config.Key] = config
	}
	due := run.StartAfter
	for _, step := range steps {
		config, ok := configs[step.StepKey]
		if !ok {
			return errors.New("弃购步骤缺少配置")
		}
		if step.AcceptedAt != nil {
			due = *step.AcceptedAt
			continue
		}
		if step.State == "queued" || (step.State == "cancelled" && step.AttemptID == nil) {
			if config.Enabled {
				due = due.Add(time.Duration(config.Minutes) * time.Minute)
				if due.Before(now) {
					due = now
				}
			}
			if err := s.snapshots.ReplaceRecoveryPlanStepTx(tx, &step, config.TemplateKey, config.Minutes, config.Enabled, due, now); err != nil {
				return err
			}
		} else {
			due = step.DueAt
		}
	}
	if err := s.snapshots.UpdateRecoveryRevisionTx(tx, run.ID, revision, now); err != nil {
		return err
	}
	run.Revision = revision
	return s.advanceRecoveryRunTx(tx, run)
}

type recoveryStepPayload struct {
	ProjectID, SiteID, RunID, StepID string
	Round                            int
}

func (s *Service) RegisterRecoverySequenceHandler() {
	queue.Register(recoverySequenceTask, s.handleRecoveryStep)
}
func (s *Service) DispatchRecoverySequences(ctx context.Context, project string, limit int) (int, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	now := time.Now().UTC()
	sites := s.recoverySites(project)
	if len(sites) == 0 {
		return 0, nil
	}
	rows := []cartmodel.RecoveryStep{}
	if err := s.snapshots.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
		if err := s.snapshots.ExpireRecoveryStepsTx(tx, project, sites, now.Add(-recoveryAttemptTTL), now); err != nil {
			return err
		}
		var err error
		rows, err = s.snapshots.ClaimRecoveryDispatchesTx(tx, project, sites, now, limit)
		return err
	}); err != nil {
		return 0, err
	}
	sent := 0
	var failures []error
	for _, row := range rows {
		if !s.recoveryEnabled(project, row.SiteID) {
			continue
		}
		err := queue.Enqueue(recoverySequenceTask, recoveryStepPayload{row.ProjectID, row.SiteID, row.RunID, row.ID, row.Round}, queue.WithTaskID(fmt.Sprintf("cart-recovery:%s:%d", row.ID, row.Round)), queue.WithTimeout(2*time.Minute), queue.WithMaxRetry(8))
		if errors.Is(err, queue.ErrTaskAlreadyExists) {
			err = nil
		}
		writeErr := s.snapshots.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
			return s.snapshots.RecordRecoveryDispatchTx(tx, &row, err == nil, time.Now().UTC())
		})
		if joined := errors.Join(err, writeErr); joined != nil {
			failures = append(failures, joined)
		} else {
			sent++
		}
	}
	return sent, errors.Join(failures...)
}
func (s *Service) handleRecoveryStep(ctx context.Context, raw []byte) error {
	var p recoveryStepPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	for _, id := range []string{p.ProjectID, p.SiteID, p.RunID, p.StepID} {
		if _, err := uuid.Parse(id); err != nil {
			return err
		}
	}
	if !s.recoveryEnabled(p.ProjectID, p.SiteID) {
		return nil
	}
	if p.Round < 1 {
		return errors.New("弃购步骤轮次无效")
	}
	st, err := s.GetCartSettings(ctx, p.ProjectID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	var snap *cartmodel.SnapshotEntity
	var run *cartmodel.RecoveryRun
	var step *cartmodel.RecoveryStep
	attempt := ""
	run, err = s.snapshots.GetRecoveryRun(ctx, p.ProjectID, p.SiteID, p.RunID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	err = s.snapshots.InProjectScopeTx(ctx, p.ProjectID, func(tx *gorm.DB) error {
		snap, err = s.snapshots.LockRecoverySnapshotTx(tx, p.ProjectID, p.SiteID, run.SnapshotID)
		if err != nil {
			return err
		}
		run, err = s.snapshots.LockRecoveryRunTx(tx, p.ProjectID, p.SiteID, p.RunID)
		if err != nil {
			return err
		}
		step, err = s.snapshots.LockRecoveryStepTx(tx, p.ProjectID, p.SiteID, p.StepID)
		if err != nil {
			return err
		}
		if step.RunID != run.ID || step.Round != p.Round || run.State != "active" {
			return nil
		}
		if step.State == "sending" {
			return errors.New("弃购发送尝试仍执行中")
		}
		if step.State != "queued" || step.DueAt.After(now) {
			return nil
		}
		if !recoveryEligible(snap, st, now) || run.Fingerprint != recoveryFingerprint(snap) || (run.Automatic && (!st.RecoverySequenceEnabled || st.RecoverySequenceSince == nil || snap.LastActiveAt.Before(*st.RecoverySequenceSince))) {
			return s.snapshots.StopRecoveryRunTx(tx, run.ID, "cancelled", "source_changed", now)
		}
		if run.Revision != recoveryRevision(st) {
			if err := s.reconcileRecoveryPlanTx(tx, run, st, now); err != nil {
				return err
			}
			return nil
		}
		prior, err := s.snapshots.HasRecoveryPredecessorTx(tx, step)
		if err != nil {
			return err
		}
		if prior {
			return nil
		}
		attempt = uuid.NewString()
		return s.snapshots.BeginRecoveryAttemptTx(tx, step, &cartmodel.RecoveryAttempt{ID: attempt, ProjectID: p.ProjectID, SiteID: p.SiteID, StepID: step.ID, Round: step.Round, State: "sending", CreateTime: now, UpdateTime: now})
	})
	if err != nil || attempt == "" {
		return err
	}
	outcome, sendErr := s.sendRecoveryStepOnce(ctx, snap, step, attempt)
	if outcome.State == "" {
		outcome = mailcontract.NoticeOutcome{State: "unknown", FailureKind: "delivery_unknown"}
	}
	if sendErr != nil {
		logger.Scene("cart.recovery").With("step", step.ID).With("attempt", attempt).Error(sendErr, "弃购营销步骤未取得接收确认")
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.snapshots.InProjectScopeTx(finishCtx, p.ProjectID, func(tx *gorm.DB) error {
		current, err := s.snapshots.LockRecoverySnapshotTx(tx, p.ProjectID, p.SiteID, run.SnapshotID)
		if err != nil {
			return err
		}
		r, err := s.snapshots.LockRecoveryRunTx(tx, p.ProjectID, p.SiteID, run.ID)
		if err != nil {
			return err
		}
		if _, err = s.snapshots.LockRecoveryStepTx(tx, p.ProjectID, p.SiteID, step.ID); err != nil {
			return err
		}
		applied, err := s.snapshots.FinishRecoveryAttemptTx(tx, step, attempt, outcome.State, outcome.FailureKind, outcome.ProviderMessageID, time.Now().UTC())
		if err != nil || !applied {
			return err
		}
		if r.State == "cancelled" {
			if outcome.State == "accepted" && strings.EqualFold(current.Email, run.Email) {
				return s.snapshots.RecordRecoveryAcceptedTx(tx, p.ProjectID, snap.ID, time.Now().UTC())
			}
			return nil
		}
		if outcome.State == "accepted" {
			if run.Fingerprint != recoveryFingerprint(current) {
				return s.snapshots.StopRecoveryRunTx(tx, r.ID, "cancelled", "source_changed", time.Now().UTC())
			}
			if err := s.snapshots.RecordRecoveryAcceptedTx(tx, p.ProjectID, snap.ID, time.Now().UTC()); err != nil {
				return err
			}
			return s.advanceRecoveryRunTx(tx, r)
		}
		if outcome.State == "suppressed" {
			return s.snapshots.StopRecoveryRunTx(tx, r.ID, "suppressed", outcome.FailureKind, time.Now().UTC())
		}
		return s.snapshots.SetRecoveryRunStateTx(tx, r.ID, outcome.State, outcome.FailureKind, time.Now().UTC())
	})
}
func (s *Service) sendRecoveryStepOnce(ctx context.Context, snap *cartmodel.SnapshotEntity, step *cartmodel.RecoveryStep, attempt string) (mailcontract.NoticeOutcome, error) {
	if !s.recoveryEnabled(snap.ProjectID, snap.SiteID) {
		return mailcontract.NoticeOutcome{State: "suppressed", FailureKind: "site_unavailable"}, nil
	}
	if s.mail == nil {
		return mailcontract.NoticeOutcome{State: "failed", FailureKind: "sender_unavailable"}, nil
	}
	if s.siteDomain == nil {
		return mailcontract.NoticeOutcome{State: "failed", FailureKind: "site_unavailable"}, nil
	}
	domain, domainErr := s.siteDomain(ctx, snap.ProjectID, snap.SiteID)
	origin := siteOriginFromDomain(domain)
	if domainErr != nil || origin == "" {
		return mailcontract.NoticeOutcome{State: "failed", FailureKind: "site_unavailable"}, nil
	}
	var items []*cartdto.CartItem
	if err := json.Unmarshal(snap.Items, &items); err != nil {
		return mailcontract.NoticeOutcome{State: "failed", FailureKind: "payload_invalid"}, err
	}
	parts := []string{}
	for _, item := range items {
		if item != nil {
			parts = append(parts, fmt.Sprintf("%s x%d", item.ProductName, item.Quantity))
		}
	}
	return s.mail.SendRecoveryEmailOnce(ctx, &mailcontract.RecoveryMailInput{Identity: attempt, Request: mailcontract.SendTemplateReq{TemplateKey: step.TemplateKey, To: snap.Email, Purpose: "marketing", Vars: map[string]any{"name": "", "site_name": origin, "item_summary": strings.Join(parts, "、"), "cart_url": origin + "/cart", "coupon_code": snap.RecoveryCouponCode}}})
}
func (s *Service) advanceRecoveryRunTx(tx *gorm.DB, run *cartmodel.RecoveryRun) error {
	steps, err := s.snapshots.RecoveryStepsTx(tx, run.ID)
	if err != nil {
		return err
	}
	state := "completed"
	var previous *time.Time
	nextScheduled := false
	for _, step := range steps {
		switch step.State {
		case "cancelled":
			continue
		case "accepted":
			previous = step.AcceptedAt
		case "unknown", "sending", "failed", "suppressed":
			if state == "completed" || state == "active" {
				state = step.State
				if state == "sending" {
					state = "active"
				}
			}
		default:
			if state == "completed" {
				state = "active"
			}
			if previous != nil && !nextScheduled {
				due := previous.Add(time.Duration(step.WaitMinutes) * time.Minute)
				if due.After(step.DueAt) {
					if err := s.snapshots.PostponeRecoveryStepTx(tx, step.ID, due, time.Now().UTC()); err != nil {
						return err
					}
				}
				nextScheduled = true
			}
			previous = nil
		}
	}
	return s.snapshots.SetRecoveryRunStateTx(tx, run.ID, state, "", time.Now().UTC())
}
func (s *Service) resumeRecoverySequence(ctx context.Context, req *cartdto.CartRecoveryEmailReq, operator uint64) error {
	st, err := s.GetCartSettings(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	snap, err := s.snapshots.GetSnapshot(ctx, req.ProjectID, req.SnapshotID)
	if err == nil && (snap == nil || !s.recoveryEnabled(req.ProjectID, snap.SiteID)) {
		return cartenums.Err(cartenums.ErrRecoveryOff)
	}
	if err != nil {
		return err
	}
	return s.snapshots.InProjectScopeTx(ctx, req.ProjectID, func(tx *gorm.DB) error {
		current, err := s.snapshots.LockRecoverySnapshotTx(tx, req.ProjectID, snap.SiteID, snap.ID)
		if err != nil {
			return err
		}
		run, err := s.snapshots.LockRecoveryRunTx(tx, req.ProjectID, current.SiteID, req.RunID)
		if err != nil {
			return err
		}
		step, err := s.snapshots.LockRecoveryStepTx(tx, req.ProjectID, current.SiteID, req.StepID)
		if err != nil {
			return err
		}
		if run.SnapshotID != snap.ID || step.RunID != run.ID || step.Round != req.Round {
			return facing.WithStatus(cartenums.Err(cartenums.ErrInvalidParam), 409)
		}
		if step.State != "failed" && step.State != "unknown" {
			return facing.WithStatus(cartenums.Err(cartenums.ErrInvalidParam), 409)
		}
		if operator == 0 || strings.TrimSpace(req.ReviewNote) == "" {
			return facing.WithStatus(cartenums.Err(cartenums.ErrInvalidParam), 422)
		}
		if step.State == "unknown" && !req.Confirmed {
			return facing.WithStatus(cartenums.Err(cartenums.ErrInvalidParam), 409)
		}
		if req.Decision != "retry" && req.Decision != "accepted" {
			return cartenums.Err(cartenums.ErrInvalidParam)
		}
		if req.Decision == "retry" && (run.State == "cancelled" || !recoveryEligible(current, st, time.Now()) || run.Fingerprint != recoveryFingerprint(current)) {
			return facing.WithStatus(cartenums.Err(cartenums.ErrInvalidParam), 409)
		}
		if req.Decision == "accepted" && step.State != "unknown" {
			return cartenums.Err(cartenums.ErrInvalidParam)
		}
		if err := s.snapshots.ResolveRecoveryStepTx(tx, step, req.Decision, operator, strings.TrimSpace(req.ReviewNote), time.Now().UTC()); err != nil {
			return err
		}
		if req.Decision == "accepted" {
			if run.State == "cancelled" || !recoveryEligible(current, st, time.Now()) || run.Fingerprint != recoveryFingerprint(current) {
				return s.snapshots.StopRecoveryRunTx(tx, run.ID, "cancelled", "source_changed", time.Now().UTC())
			}
			if err := s.snapshots.RecordRecoveryAcceptedTx(tx, req.ProjectID, current.ID, time.Now().UTC()); err != nil {
				return err
			}
			return s.advanceRecoveryRunTx(tx, run)
		}
		return s.snapshots.SetRecoveryRunStateTx(tx, run.ID, "active", "", time.Now().UTC())
	})
}
func (s *Service) recoverySequenceFacts(ctx context.Context, project string, snapshot *cartmodel.SnapshotEntity, settings *cartdto.CartSettingsResp) ([]cartdto.RecoveryRunView, error) {
	runs, err := s.snapshots.ListRecoveryRuns(ctx, project, snapshot.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(runs))
	for _, run := range runs {
		ids = append(ids, run.ID)
	}
	steps, err := s.snapshots.RecoveryStepsByRuns(ctx, project, ids)
	if err != nil {
		return nil, err
	}
	stepIDs := make([]string, 0, len(steps))
	for _, step := range steps {
		stepIDs = append(stepIDs, step.ID)
	}
	attempts, err := s.snapshots.RecoveryAttemptsBySteps(ctx, project, stepIDs)
	if err != nil {
		return nil, err
	}
	byStep := map[string][]cartdto.RecoveryAttemptView{}
	for _, attempt := range attempts {
		byStep[attempt.StepID] = append(byStep[attempt.StepID], cartdto.RecoveryAttemptView{ID: attempt.ID, State: attempt.State, Round: attempt.Round, FailureKind: attempt.FailureKind, MessageID: attempt.ProviderMessageID, Resolution: attempt.Resolution, OperatorID: attempt.OperatorID, ReviewNote: attempt.ReviewNote, CreateTime: utils.NewJSONTime(attempt.CreateTime), UpdateTime: utils.NewJSONTime(attempt.UpdateTime)})
	}
	byRun := map[string][]cartdto.RecoveryStepView{}
	priorReady := map[string]bool{}
	for _, step := range steps {
		ready, exists := priorReady[step.RunID]
		if !exists {
			ready = true
		}
		waiting := step.State == "queued" && !ready
		priorReady[step.RunID] = ready && (step.State == "accepted" || step.State == "cancelled")
		byRun[step.RunID] = append(byRun[step.RunID], cartdto.RecoveryStepView{WaitingForPrevious: waiting, Scheduled: step.DueAt.After(time.Now()), Dispatched: step.DispatchedAt != nil, Attempts: byStep[step.ID], ID: step.ID, Key: step.StepKey, TemplateKey: step.TemplateKey, State: step.State, FailureKind: step.FailureKind, MessageID: step.ProviderMessageID, Round: step.Round, DueAt: utils.NewJSONTime(step.DueAt), CanRetry: step.State == "failed" || step.State == "unknown", NeedsReview: step.State == "unknown"})
	}
	out := []cartdto.RecoveryRunView{}
	for _, run := range runs {
		children := byRun[run.ID]
		for i := range children {
			children[i].CanConfirm = children[i].NeedsReview
			children[i].CanRetry = children[i].CanRetry && run.State != "cancelled" && recoveryEligible(snapshot, settings, time.Now()) && run.Fingerprint == recoveryFingerprint(snapshot)
		}
		out = append(out, cartdto.RecoveryRunView{ID: run.ID, SiteID: run.SiteID, Revision: run.Revision, State: run.State, FailureKind: run.FailureKind, Email: run.Email, Steps: children})
	}
	return out, nil
}
