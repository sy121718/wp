package cartmodel

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type RecoveryRun struct {
	Automatic      bool
	OperatorID     uint64
	SourceActiveAt time.Time
	StartAfter     time.Time
	SourceItems    []byte
	SourceTotal    int64
	SourceCurrency string

	ID, ProjectID, SiteID, SnapshotID, Revision, Fingerprint, Email, State, FailureKind string
	CreateTime, UpdateTime                                                              time.Time
}

func (RecoveryRun) TableName() string { return "cart_recovery_runs" }

type RecoveryStep struct {
	DispatchedAt                                                                              *time.Time
	ID, ProjectID, SiteID, RunID, StepKey, TemplateKey, State, FailureKind, ProviderMessageID string
	Round                                                                                     int
	Position, WaitMinutes                                                                     int
	AcceptedAt                                                                                *time.Time
	AttemptID                                                                                 *string
	StartedAt                                                                                 *time.Time
	DueAt, DispatchAfter, CreateTime, UpdateTime                                              time.Time
}

func (RecoveryStep) TableName() string { return "cart_recovery_steps" }

type RecoveryAttempt struct {
	ID, ProjectID, SiteID, StepID, State, FailureKind, ProviderMessageID, Resolution string
	Round                                                                            int
	OperatorID                                                                       uint64
	ReviewNote                                                                       string
	CreateTime, UpdateTime                                                           time.Time
}

func (RecoveryAttempt) TableName() string { return "cart_recovery_attempts" }
func (m *Model) LockRecoverySnapshotTx(tx *gorm.DB, project, site, id string) (*SnapshotEntity, error) {
	var row SnapshotEntity
	err := tx.Where("project_id=? AND site_id=? AND id=?", project, site, id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *Model) CreateRecoveryRunTx(tx *gorm.DB, run *RecoveryRun, steps []RecoveryStep) error {
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(run)
	if res.Error != nil || res.RowsAffected == 0 {
		return res.Error
	}
	return tx.Create(&steps).Error
}
func (m *Model) LockRecoveryRunTx(tx *gorm.DB, project, site, id string) (*RecoveryRun, error) {
	var row RecoveryRun
	err := tx.Where("project_id=? AND site_id=? AND id=?", project, site, id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *Model) LockRecoveryStepTx(tx *gorm.DB, project, site, id string) (*RecoveryStep, error) {
	var row RecoveryStep
	err := tx.Where("project_id=? AND site_id=? AND id=?", project, site, id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *Model) RecoveryStepsTx(tx *gorm.DB, runID string) ([]RecoveryStep, error) {
	rows := []RecoveryStep{}
	err := tx.Where("run_id=?", runID).Order("position").Find(&rows).Error
	return rows, err
}
func (m *Model) ListRecoveryRuns(ctx context.Context, project, snapshot string) ([]RecoveryRun, error) {
	rows := []RecoveryRun{}
	err := m.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
		return tx.Where("project_id=? AND snapshot_id=?", project, snapshot).Order("create_time DESC,id").Limit(20).Find(&rows).Error
	})
	return rows, err
}
func (m *Model) StopRecoveryRunTx(tx *gorm.DB, runID, state, kind string, at time.Time) error {
	if err := tx.Model(&RecoveryRun{}).Where("id=?", runID).Updates(map[string]any{"state": state, "failure_kind": kind, "update_time": at}).Error; err != nil {
		return err
	}
	return tx.Model(&RecoveryStep{}).Where("run_id=? AND state=?", runID, "queued").Updates(map[string]any{"state": "cancelled", "failure_kind": kind, "update_time": at}).Error
}
func (m *Model) CancelOtherRecoveryRunsTx(tx *gorm.DB, project, snapshot, revision, fingerprint string, at time.Time) error {
	var rows []RecoveryRun
	if err := tx.Where("project_id=? AND snapshot_id=? AND state IN ? AND fingerprint<>?", project, snapshot, []string{"active", "failed", "unknown"}, fingerprint).Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := m.StopRecoveryRunTx(tx, row.ID, "cancelled", "revision_changed", at); err != nil {
			return err
		}
	}
	return nil
}
func (m *Model) ClaimRecoveryDispatchesTx(tx *gorm.DB, project string, sites []string, now time.Time, limit int) ([]RecoveryStep, error) {
	rows := []RecoveryStep{}
	err := tx.Table("cart_recovery_steps AS s").Select("s.*").Joins("JOIN cart_recovery_runs r ON r.id=s.run_id").Where("s.site_id IN ?", sites).Where("s.project_id=? AND r.state='active' AND s.state='queued' AND s.due_at<=? AND s.dispatch_after<=?", project, now, now).Where("NOT EXISTS (SELECT 1 FROM cart_recovery_steps prior WHERE prior.run_id=s.run_id AND prior.position<s.position AND prior.state NOT IN ('accepted','cancelled'))").Order("s.due_at,s.id").Limit(limit).Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "s"}, Options: "SKIP LOCKED"}).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := tx.Model(&RecoveryStep{}).Where("id=?", row.ID).Update("dispatch_after", now.Add(time.Minute)).Error; err != nil {
			return nil, err
		}
	}
	return rows, nil
}
func (m *Model) RecordRecoveryDispatchTx(tx *gorm.DB, step *RecoveryStep, success bool, at time.Time) error {
	kind := "queue_unavailable"
	if success {
		kind = ""
	}
	fields := map[string]any{"failure_kind": kind, "update_time": at}
	if success {
		fields["dispatched_at"] = at
	}
	return tx.Model(&RecoveryStep{}).Where("id=? AND round=? AND state='queued'", step.ID, step.Round).Updates(fields).Error
}
func (m *Model) BeginRecoveryAttemptTx(tx *gorm.DB, step *RecoveryStep, attempt *RecoveryAttempt) error {
	if err := tx.Create(attempt).Error; err != nil {
		return err
	}
	return tx.Model(&RecoveryStep{}).Where("id=?", step.ID).Updates(map[string]any{"state": "sending", "attempt_id": attempt.ID, "started_at": attempt.CreateTime, "failure_kind": "", "update_time": attempt.CreateTime}).Error
}
func (m *Model) FinishRecoveryAttemptTx(tx *gorm.DB, step *RecoveryStep, attempt, state, kind, message string, at time.Time) (bool, error) {
	res := tx.Model(&RecoveryAttempt{}).Where("id=? AND step_id=? AND state IN ? AND resolution=''", attempt, step.ID, []string{"sending", "unknown"}).Updates(map[string]any{"state": state, "failure_kind": kind, "provider_message_id": message, "update_time": at})
	if res.Error != nil || res.RowsAffected == 0 {
		return false, res.Error
	}
	states := []string{"sending"}
	if state == "accepted" {
		states = append(states, "unknown")
	}
	fields := map[string]any{"state": state, "failure_kind": kind, "provider_message_id": message, "update_time": at}
	if state == "accepted" {
		fields["accepted_at"] = at
	}
	res = tx.Model(&RecoveryStep{}).Where("id=? AND round=? AND attempt_id=? AND state IN ?", step.ID, step.Round, attempt, states).Updates(fields)
	return res.RowsAffected == 1, res.Error
}
func (m *Model) SetRecoveryRunStateTx(tx *gorm.DB, id, state, kind string, at time.Time) error {
	return tx.Model(&RecoveryRun{}).Where("id=? AND state<>'cancelled'", id).Updates(map[string]any{"state": state, "failure_kind": kind, "update_time": at}).Error
}
func (m *Model) ExpireRecoveryStepsTx(tx *gorm.DB, project string, sites []string, before, at time.Time) error {
	var rows []RecoveryStep
	if err := tx.Where("site_id IN ?", sites).Where("project_id=? AND state='sending' AND started_at<=?", project, before).Order("started_at,id").Limit(100).Find(&rows).Error; err != nil {
		return err
	}
	for _, candidate := range rows {
		run, err := m.LockRecoveryRunTx(tx, project, candidate.SiteID, candidate.RunID)
		if err != nil {
			return err
		}
		row, err := m.LockRecoveryStepTx(tx, project, candidate.SiteID, candidate.ID)
		if err != nil {
			return err
		}
		if row.State != "sending" || row.StartedAt == nil || row.StartedAt.After(before) || row.AttemptID == nil {
			continue
		}
		if _, err := m.FinishRecoveryAttemptTx(tx, row, *row.AttemptID, "unknown", "worker_interrupted", "", at); err != nil {
			return err
		}
		if run.State != "cancelled" {
			if err := m.SetRecoveryRunStateTx(tx, row.RunID, "unknown", "worker_interrupted", at); err != nil {
				return err
			}
		}
	}
	return nil
}
func (m *Model) ResolveRecoveryStepTx(tx *gorm.DB, step *RecoveryStep, decision string, operator uint64, note string, at time.Time) error {
	if step.AttemptID != nil {
		fields := map[string]any{"resolution": decision, "operator_id": operator, "review_note": note, "update_time": at}
		if decision == "accepted" {
			fields["state"] = "accepted"
		}
		if err := tx.Model(&RecoveryAttempt{}).Where("id=?", *step.AttemptID).Updates(fields).Error; err != nil {
			return err
		}
	}
	fields := map[string]any{"state": "queued", "round": step.Round + 1, "attempt_id": nil, "started_at": nil, "dispatch_after": at, "dispatched_at": nil, "failure_kind": "", "update_time": at}
	if decision == "accepted" {
		fields = map[string]any{"state": "accepted", "failure_kind": "confirmed", "update_time": at, "accepted_at": at}
	}
	return tx.Model(&RecoveryStep{}).Where("id=?", step.ID).Updates(fields).Error
}
func (m *Model) RecordRecoveryAcceptedTx(tx *gorm.DB, project, snapshot string, at time.Time) error {
	return tx.Model(&SnapshotEntity{}).Where("id=? AND project_id=?", snapshot, project).Updates(map[string]any{"recovery_email_sent_at": at, "recovery_attempts": gorm.Expr("recovery_attempts+1"), "update_time": at}).Error
}

func (m *Model) ListSequenceCandidates(ctx context.Context, project string, sites []string, revision string, since, cutoff time.Time, limit int) ([]*SnapshotEntity, error) {
	rows := []*SnapshotEntity{}
	err := m.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
		return tx.Where("site_id IN ?", sites).Where("project_id=? AND status='active' AND last_active_at<=? AND last_active_at>=? AND email<>'' AND recovered_at IS NULL", project, cutoff, since).Where("NOT EXISTS (SELECT 1 FROM cart_recovery_runs r WHERE r.snapshot_id=cart_snapshots.id AND r.revision=? AND r.source_active_at=cart_snapshots.last_active_at AND r.source_items=cart_snapshots.items AND r.source_total=cart_snapshots.total AND r.source_currency=cart_snapshots.currency AND lower(r.email)=lower(cart_snapshots.email))", revision).Order("last_active_at,id").Limit(limit).Find(&rows).Error
	})
	return rows, err
}
func (m *Model) HasRecoveryPredecessorTx(tx *gorm.DB, step *RecoveryStep) (bool, error) {
	var count int64
	err := tx.Model(&RecoveryStep{}).Where("run_id=? AND position<? AND state NOT IN ('accepted','cancelled')", step.RunID, step.Position).Count(&count).Error
	return count > 0, err
}

func (m *Model) RecoveryStepsByRuns(ctx context.Context, project string, runIDs []string) ([]RecoveryStep, error) {
	rows := []RecoveryStep{}
	if len(runIDs) == 0 {
		return rows, nil
	}
	err := m.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
		return tx.Where("project_id=? AND run_id IN ?", project, runIDs).Order("position").Find(&rows).Error
	})
	return rows, err
}
func (m *Model) GetRecoveryRun(ctx context.Context, project, site, id string) (*RecoveryRun, error) {
	var row RecoveryRun
	err := m.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
		return tx.Where("project_id=? AND site_id=? AND id=?", project, site, id).Take(&row).Error
	})
	return &row, err
}

func (m *Model) LockRecoveryCycleTx(tx *gorm.DB, project, snapshot, fingerprint string) (*RecoveryRun, error) {
	var row RecoveryRun
	err := tx.Where("project_id=? AND snapshot_id=? AND fingerprint=?", project, snapshot, fingerprint).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *Model) HasUnresolvedRecoveryTx(tx *gorm.DB, project, snapshot, email string) (bool, error) {
	var count int64
	err := tx.Table("cart_recovery_attempts a").Joins("JOIN cart_recovery_steps s ON s.id=a.step_id JOIN cart_recovery_runs r ON r.id=s.run_id").Where("a.project_id=? AND r.snapshot_id=? AND lower(r.email)=lower(?) AND a.state IN ('sending','unknown') AND a.resolution=''", project, snapshot, email).Count(&count).Error
	return count > 0, err
}
func (m *Model) ReplaceRecoveryPlanStepTx(tx *gorm.DB, step *RecoveryStep, template string, wait int, enabled bool, due, at time.Time) error {
	state := "queued"
	if !enabled {
		state = "cancelled"
	}
	return tx.Model(&RecoveryStep{}).Where("id=? AND state IN ('queued','cancelled') AND attempt_id IS NULL", step.ID).Updates(map[string]any{"state": state, "template_key": template, "wait_minutes": wait, "due_at": due, "dispatch_after": due, "dispatched_at": nil, "round": gorm.Expr("round+1"), "update_time": at}).Error
}
func (m *Model) UpdateRecoveryRevisionTx(tx *gorm.DB, id, revision string, at time.Time) error {
	return tx.Model(&RecoveryRun{}).Where("id=?", id).Updates(map[string]any{"revision": revision, "update_time": at}).Error
}
func (m *Model) PostponeRecoveryStepTx(tx *gorm.DB, id string, due, at time.Time) error {
	return tx.Model(&RecoveryStep{}).Where("id=? AND state='queued'", id).Updates(map[string]any{"due_at": due, "dispatch_after": due, "update_time": at}).Error
}

func (m *Model) CancelRecoveryRunsForSettingsTx(tx *gorm.DB, project string, automaticOnly bool, at time.Time) error {
	var rows []RecoveryRun
	q := tx.Where("project_id=? AND state IN ('active','failed','unknown')", project)
	if automaticOnly {
		q = q.Where("automatic=true")
	}
	if err := q.Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error; err != nil {
		return err
	}
	for _, run := range rows {
		if err := m.StopRecoveryRunTx(tx, run.ID, "cancelled", "settings_disabled", at); err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) RecoveryAttemptsBySteps(ctx context.Context, project string, ids []string) ([]RecoveryAttempt, error) {
	rows := []RecoveryAttempt{}
	if len(ids) == 0 {
		return rows, nil
	}
	err := m.InProjectScopeTx(ctx, project, func(tx *gorm.DB) error {
		return tx.Where("project_id=? AND step_id IN ?", project, ids).Order("create_time DESC,id").Limit(500).Find(&rows).Error
	})
	return rows, err
}
