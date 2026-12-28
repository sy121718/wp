package presentationservice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"gorm.io/gorm"
)

const formNoticeTask = "presentation.form_notice"
const formNoticeSendingTTL = 3 * time.Minute
const formNoticeMaxAttempts = 3

type formNoticePayload struct {
	ProjectID string `json:"projectId"`
	SiteID    string `json:"siteId"`
	ID        string `json:"id"`
	Round     int    `json:"round"`
}

// RegisterFormNoticeHandler 由组合根在worker启动前登记，发送复用现有持久队列。
func (s *Service) RegisterFormNoticeHandler() { queue.Register(formNoticeTask, s.handleFormNotice) }

func (s *Service) handleFormNotice(ctx context.Context, raw []byte) error {
	var payload formNoticePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	for _, id := range []string{payload.ID, payload.ProjectID, payload.SiteID} {
		if _, err := uuid.Parse(id); err != nil {
			return err
		}
	}
	if payload.Round < 1 {
		return errors.New("通知轮次无效")
	}
	// 延迟队列中可能仍有关闭前的任务。保留通知意图，重新启用后由派发器恢复。
	if !s.formFeatures(payload.ProjectID, payload.SiteID).Has(projectcontract.FeatureFormNotify) {
		return nil
	}
	var notification *presentationmodel.FormNotification
	var submission *presentationmodel.FormSubmissionEntity
	var attemptID string
	now := time.Now().UTC()
	busy := false
	err := s.m.FormSubmissionsTx(ctx, payload.ProjectID, func(tx *gorm.DB) error {
		row, err := s.m.LockFormNotificationTx(tx, payload.ProjectID, payload.SiteID, payload.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.Round != payload.Round {
			return nil
		}
		if row.State == "sending" {
			if row.StartedAt != nil && now.Sub(*row.StartedAt) >= formNoticeSendingTTL && row.AttemptID != nil {
				_, err := s.m.FinishFormNotificationAttemptTx(tx, row, *row.AttemptID, "unknown", "worker_interrupted", row.Recipient, "", now)
				return err
			}
			busy = true
			return nil
		}
		if row.State != "queued" {
			return nil
		}
		submission, err = s.m.GetFormSubmissionTx(tx, payload.ProjectID, payload.SiteID, row.SubmissionID)
		if err != nil {
			return err
		}
		if submission.IsSpam {
			return s.m.BlockQueuedFormNotificationsTx(tx, row.ProjectID, []int64{row.SubmissionID}, "spam_review", now)
		}
		attemptID = uuid.NewString()
		attempt := &presentationmodel.FormNotificationAttempt{ID: attemptID, NotificationID: row.ID, ProjectID: row.ProjectID, SiteID: row.SiteID, Round: row.Round, State: "sending", StartedAt: now}
		if err := s.m.BeginFormNotificationAttemptTx(tx, row, attempt); err != nil {
			return err
		}
		row.RoundAttempts++
		notification = row
		return nil
	})
	if err != nil {
		return err
	}
	if busy {
		return errors.New("通知发送尝试尚在执行")
	}
	if notification == nil {
		return nil
	}
	input, outcome, sendErr := s.prepareFormNotice(ctx, notification, submission)
	if sendErr == nil && outcome.State == "" {
		if !s.formFeatures(payload.ProjectID, payload.SiteID).Has(projectcontract.FeatureFormNotify) {
			outcome = presentationcontract.NoticeOutcome{State: "blocked", FailureKind: "feature_disabled"}
		} else if s.formNoticeSender == nil {
			outcome = presentationcontract.NoticeOutcome{State: "failed", FailureKind: "sender_unavailable"}
		} else {
			outcome, sendErr = s.formNoticeSender.SendFormNoticeOnce(ctx, input)
		}
	}
	if outcome.State == "" {
		outcome = presentationcontract.NoticeOutcome{State: "unknown", FailureKind: "delivery_unknown"}
	}
	if sendErr != nil {
		logger.Scene("presentation.form-notice").With("notification", payload.ID).With("attempt", attemptID).Error(sendErr, "表单通知尝试未完成接收确认")
	}
	retry := outcome.State == "failed" && outcome.Retryable && notification.RoundAttempts < formNoticeMaxAttempts
	// 外部调用返回后，独立的收尾上下文写入真实结果；失败保留sending，重放转unknown而不是再发。
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err = s.m.FormSubmissionsTx(finishCtx, payload.ProjectID, func(tx *gorm.DB) error {
		current, err := s.m.LockFormNotificationTx(tx, payload.ProjectID, payload.SiteID, payload.ID)
		if err != nil {
			return err
		}
		applied, err := s.m.FinishFormNotificationAttemptTx(tx, notification, attemptID, outcome.State, outcome.FailureKind, input.To, outcome.ProviderMessageID, time.Now().UTC())
		if err != nil {
			return err
		}
		if applied && retry && current.Round == payload.Round && current.State == "sending" && current.AttemptID != nil && *current.AttemptID == attemptID {
			if err := s.m.RequeueFormNotificationTx(tx, current, false, time.Now().UTC()); err != nil {
				return err
			}
			return nil
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}
func (s *Service) prepareFormNotice(ctx context.Context, row *presentationmodel.FormNotification, submission *presentationmodel.FormSubmissionEntity) (*presentationcontract.FormNoticeInput, presentationcontract.NoticeOutcome, error) {
	input := &presentationcontract.FormNoticeInput{Identity: row.ID, Locale: submission.Locale, PagePath: submission.PagePath, Instance: submission.FormNodeID, SubmissionID: submission.ID}
	failed := presentationcontract.NoticeOutcome{State: "failed", FailureKind: "settings_unavailable", Retryable: true}
	if s.project == nil || s.sites == nil {
		return input, failed, errors.New("通知工程或站点端口未接线")
	}
	project, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: row.ProjectID})
	if err != nil {
		return input, failed, err
	}
	site, err := s.sites.GetSite(ctx, row.ProjectID, row.SiteID)
	if err != nil {
		return input, failed, err
	}
	if project == nil || site == nil || site.ProjectID != row.ProjectID {
		return input, failed, errors.New("通知站点归属不可核验")
	}
	input.SiteName = site.Name
	var siteSettings, projectSettings projectcontract.SiteSettings
	if len(site.Settings) > 0 {
		if err := json.Unmarshal(site.Settings, &siteSettings); err != nil {
			return input, failed, err
		}
	}
	if len(project.Settings) > 0 {
		if err := json.Unmarshal(project.Settings, &projectSettings); err != nil {
			return input, failed, err
		}
	}
	input.To = strings.TrimSpace(siteSettings.ContactEmail)
	if input.To == "" {
		input.To = strings.TrimSpace(projectSettings.ContactEmail)
	}
	if input.To == "" {
		return input, presentationcontract.NoticeOutcome{State: "blocked", FailureKind: "recipient_missing"}, nil
	}
	if err := json.Unmarshal(submission.Payload, &input.Fields); err != nil {
		return input, presentationcontract.NoticeOutcome{State: "failed", FailureKind: "payload_invalid"}, err
	}
	return input, presentationcontract.NoticeOutcome{}, nil
}

// RetryFormNotification 只重排通知，绝不重复收件；unknown必须先由运营明确核对。
func (s *Service) RetryFormNotification(ctx context.Context, req *presentationdto.FormNotificationRetryReq) error {
	if req == nil || s.project == nil || s.sites == nil {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	if !s.formFeatures(req.ProjectID, req.SiteID).Has(projectcontract.FeatureFormNotify) {
		return presentationenums.Err(presentationenums.ErrNotFound)
	}
	if _, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: req.ProjectID}); err != nil {
		return err
	}
	site, err := s.sites.GetSite(ctx, req.ProjectID, req.SiteID)
	if err != nil {
		return err
	}
	if site == nil || site.ProjectID != req.ProjectID {
		return presentationenums.Err(presentationenums.ErrNotFound)
	}
	return s.m.FormSubmissionsTx(ctx, req.ProjectID, func(tx *gorm.DB) error {
		row, err := s.m.LockFormNotificationTx(tx, req.ProjectID, req.SiteID, req.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return presentationenums.Err(presentationenums.ErrNotFound)
		}
		if err != nil {
			return err
		}
		submission, err := s.m.GetFormSubmissionTx(tx, row.ProjectID, row.SiteID, row.SubmissionID)
		if err != nil {
			return err
		}
		if submission.IsSpam {
			return presentationenums.Err(presentationenums.ErrFormSpamChanged)
		}
		if row.Round != req.Round {
			return facing.WithStatus(presentationenums.Err(presentationenums.ErrFormNoticeChanged), 409)
		}
		now := time.Now().UTC()
		if row.State == "sending" && row.StartedAt != nil && now.Sub(*row.StartedAt) >= formNoticeSendingTTL && row.AttemptID != nil {
			if _, err := s.m.FinishFormNotificationAttemptTx(tx, row, *row.AttemptID, "unknown", "worker_interrupted", row.Recipient, "", now); err != nil {
				return err
			}
			row.State = "unknown"
		}
		if row.State != "failed" && row.State != "blocked" && row.State != "unknown" && !(row.State == "queued" && row.FailureKind == "queue_unavailable") {
			return facing.WithStatus(presentationenums.Err(presentationenums.ErrFormNoticeChanged), 409)
		}
		if strings.TrimSpace(req.OperatorID) == "" || strings.TrimSpace(req.ReviewNote) == "" {
			return facing.WithStatus(presentationenums.Err(presentationenums.ErrInvalidParam), 422)
		}
		if row.State == "unknown" && !req.Confirmed {
			return facing.WithStatus(presentationenums.Err(presentationenums.ErrFormNoticeReview), 409)
		}
		if req.Decision == "accepted" {
			if row.State != "unknown" {
				return facing.WithStatus(presentationenums.Err(presentationenums.ErrFormNoticeChanged), 409)
			}
			if err := s.m.ResolveFormNotificationTx(tx, row, "confirmed_accepted", req.OperatorID, strings.TrimSpace(req.ReviewNote), now); err != nil {
				return err
			}
			return s.m.ConfirmFormNotificationTx(tx, row, now)
		}
		if req.Decision != "retry" {
			return presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		if err := s.m.ResolveFormNotificationTx(tx, row, "confirmed_resend", req.OperatorID, strings.TrimSpace(req.ReviewNote), now); err != nil {
			return err
		}
		if err := s.m.RequeueFormNotificationTx(tx, row, true, now); err != nil {
			return err
		}
		return nil
	})
}

func (s *Service) fillFormNotificationFacts(ctx context.Context, inbox *presentationcontract.SiteFormInbox) error {
	ids := make([]int64, 0, len(inbox.Rows))
	for _, row := range inbox.Rows {
		if row.NotifyEnabled {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.m.FormNotifications(ctx, inbox.ProjectID, ids)
	if err != nil {
		return err
	}
	byID := make(map[int64]*presentationcontract.FormNotificationStatus, len(rows))
	for _, row := range rows {
		stale := row.State == "sending" && row.StartedAt != nil && time.Since(*row.StartedAt) >= formNoticeSendingTTL
		byID[row.SubmissionID] = &presentationcontract.FormNotificationStatus{ID: row.ID, SiteID: row.SiteID, State: row.State, Round: row.Round, Attempts: row.Attempts, Recipient: row.Recipient, FailureKind: row.FailureKind, ProviderMessageID: row.ProviderMessageID, UpdatedAt: row.UpdatedAt, CanRetry: row.State == "failed" || row.State == "blocked" || row.State == "unknown" || stale || (row.State == "queued" && row.FailureKind == "queue_unavailable"), NeedsReview: row.State == "unknown" || stale}
	}
	for i := range inbox.Rows {
		receipt := &inbox.Rows[i]
		receipt.Notification = byID[receipt.ID]
		if note := receipt.Notification; note != nil {
			if receipt.IsSpam {
				note.CanRetry = false
			}
			if note.State == "sending" {
				receipt.StatusTargets = slices.DeleteFunc(receipt.StatusTargets, func(target string) bool { return target == "spam" })
			}
		}
	}
	return nil
}

// DispatchFormNotifications 把唯一通知意图投到当前实际队列；派发失败不丢弃收件或意图。
func (s *Service) DispatchFormNotifications(ctx context.Context, limit int) (int, error) {
	if s.project == nil {
		return 0, errors.New("表单通知工程端口未接线")
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	reader, ok := s.project.(projectcontract.FeatureReader)
	if !ok {
		return 0, nil
	}
	projects := reader.FeatureProjects(projectcontract.FeatureFormNotify)
	sent := 0
	var failures []error
	for _, project := range projects {
		if limit <= 0 {
			break
		}
		sites := reader.FeatureSites(project, projectcontract.FeatureFormNotify)
		if len(sites) == 0 {
			continue
		}
		var rows []presentationmodel.FormNotification
		err := s.m.FormSubmissionsTx(ctx, project, func(tx *gorm.DB) error {
			var err error
			now := time.Now().UTC()
			expired, err := s.m.LockExpiredFormNotificationsTx(tx, project, sites, now.Add(-formNoticeSendingTTL), limit)
			if err != nil {
				return err
			}
			for _, row := range expired {
				if row.AttemptID != nil {
					if _, err := s.m.FinishFormNotificationAttemptTx(tx, &row, *row.AttemptID, "unknown", "worker_interrupted", row.Recipient, "", now); err != nil {
						return err
					}
				}
			}
			rows, err = s.m.ClaimFormNotificationDispatchesTx(tx, project, sites, now, limit)
			return err
		})
		if err != nil {
			return sent, err
		}
		limit -= len(rows)
		for _, row := range rows {
			if !s.formFeatures(row.ProjectID, row.SiteID).Has(projectcontract.FeatureFormNotify) {
				continue
			}
			payload := formNoticePayload{row.ProjectID, row.SiteID, row.ID, row.Round}
			qerr := queue.Enqueue(formNoticeTask, payload, queue.WithTaskID(fmt.Sprintf("form-notice:%s:%d", row.ID, row.Round)), queue.WithMaxRetry(8), queue.WithTimeout(2*time.Minute))
			if errors.Is(qerr, queue.ErrTaskAlreadyExists) {
				qerr = nil
			}
			rerr := s.m.FormSubmissionsTx(ctx, row.ProjectID, func(tx *gorm.DB) error {
				return s.m.RecordFormNotificationDispatchTx(tx, &row, qerr == nil, time.Now().UTC())
			})
			if err := errors.Join(qerr, rerr); err != nil {
				failures = append(failures, err)
			} else {
				sent++
			}
		}
	}
	return sent, errors.Join(failures...)
}

// StartFormNotificationDispatcher 沿模块现有生命周期启动outbox派发，不启动第二套发送worker。
func (s *Service) StartFormNotificationDispatcher(ctx context.Context) func() {
	return lifecycle.PeriodicTask{Interval: 15 * time.Second, Timeout: 30 * time.Second, OnPanic: func(value any) {
		logger.Scene("presentation.form-notice").With("panic", value).Error(nil, "表单通知派发器异常，下一轮恢复")
	}, Round: func(ctx context.Context) {
		if _, err := s.DispatchFormNotifications(ctx, 100); err != nil {
			logger.Scene("presentation.form-notice").Error(err, "表单通知意图派发失败，保留待恢复状态")
		}
	}}.Start(ctx)
}
