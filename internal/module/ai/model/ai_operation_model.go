package aimodel

import (
	"fmt"
	"time"

	json "go_wp/pkg/jsonx"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Operation struct {
	ID                                          string `gorm:"primaryKey"`
	OwnerID                                     int64
	ProjectID, SiteID, Metric, Source, State    string
	IsCurrent                                   bool
	Version                                     int64
	Baseline                                    string
	Latest                                      *string
	Comparison, Reason, HandledBy, Note, Lesson string
	ExpertTasks                                 string `gorm:"<-:update"`
	ObservedAt                                  *time.Time
	Recovered, NoticeRead                       bool
	NoticeID, NoticeData, NoticeTaskID          *string
	HandledAt, CheckedAt                        *time.Time
	CreateTime, UpdateTime                      time.Time
}

func (Operation) TableName() string { return "ai_operation" }

func operations(tx *gorm.DB, k ToolScope) *gorm.DB {
	return tx.Model(&Operation{}).Where("owner_id=? AND project_id=? AND site_id=? AND is_current", k.OwnerID, k.ProjectID, k.SiteID)
}
func OperationsTx(tx *gorm.DB, k ToolScope) ([]Operation, error) {
	var rows []Operation
	err := operations(tx, k).Order("metric").Find(&rows).Error
	return rows, err
}
func OperationTx(tx *gorm.DB, k ToolScope, id string) (*Operation, error) {
	var row Operation
	err := operations(tx, k).Where("id=?", id).Take(&row).Error
	return &row, err
}
func LockOperationTx(tx *gorm.DB, k ToolScope, id string) (*Operation, error) {
	var row Operation
	err := operations(tx, k).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=?", id).Take(&row).Error
	return &row, err
}

func (m *Model) CreateOperationTx(tx *gorm.DB, row *Operation) error {
	return tx.Model(&Operation{}).Create(row).Error
}
func (m *Model) SuggestOperationsTx(tx *gorm.DB, rows []Operation) error {
	return tx.Model(&Operation{}).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}
func (m *Model) UpdateOperationTx(tx *gorm.DB, k ToolScope, row *Operation) (int64, error) {
	q := operations(tx, k).Where("id=? AND version=?", row.ID, row.Version).
		Updates(map[string]any{"state": row.State, "is_current": row.IsCurrent, "baseline": row.Baseline, "latest": row.Latest, "comparison": row.Comparison, "reason": row.Reason, "handled_by": row.HandledBy, "note": row.Note, "lesson": row.Lesson, "handled_at": row.HandledAt, "checked_at": row.CheckedAt, "version": row.Version + 1, "update_time": time.Now().UTC()})
	return q.RowsAffected, q.Error
}

type OperationAttempt struct {
	OperationID                  string
	ID                           string `gorm:"column:action_uid"`
	TaskID, Method, Path, Status string
	ExpiresAt                    *time.Time
}

func OperationAttemptsTx(tx *gorm.DB, k ToolScope, ids []string) ([]OperationAttempt, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []OperationAttempt
	err := tx.Model(&AIPendingActionEntity{}).Select("operation_id,action_uid,task_id,method,path,status,expires_at").
		Where("user_id=? AND project_id=? AND site_id=? AND operation_id IN ?", k.OwnerID, k.ProjectID, k.SiteID, ids).Order("id DESC").Find(&rows).Error
	return rows, err
}

// 只补充方案凭证。与登记处理竞争时，后到的方案不再计入，且不会改写行动版本与状态。
func RecordOperationExpertTx(tx *gorm.DB, k ToolScope, id string, version int64, metric, source, expert, taskID string) error {
	return operations(tx, k).Where("id=? AND version=? AND metric=? AND source=? AND state='open'", id, version, metric, source).
		UpdateColumn("expert_tasks", gorm.Expr("expert_tasks || jsonb_build_object(?::text, ?::text)", expert, taskID)).Error
}

type OperationOutcome struct {
	Source, Metric, Expert, Comparison string
	Count                              int64
}

// 包含重新立项前的已复查轮次。没有方案记录的行动单独归类。
func OperationOutcomesTx(tx *gorm.DB, k ToolScope) ([]OperationOutcome, error) {
	var rows []OperationOutcome
	err := tx.Model(&Operation{}).
		Select("source,metric,COALESCE(role.key, '') AS expert,comparison,COUNT(*) AS count").
		Joins("LEFT JOIN LATERAL jsonb_object_keys(expert_tasks) AS role(key) ON true").
		Where("owner_id=? AND project_id=? AND site_id=? AND state='reviewed' AND checked_at IS NOT NULL AND handled_at IS NOT NULL AND latest IS NOT NULL", k.OwnerID, k.ProjectID, k.SiteID).
		Group("source,metric,role.key,comparison").Scan(&rows).Error
	return rows, err
}

// 串行化同一用户和范围内的主动检测，覆盖尚未存在行动行时的并发首次触发。
func LockOperationScopeTx(tx *gorm.DB, k ToolScope) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtext('ai_operation'), hashtext(?))", fmt.Sprintf("%d:%s:%s", k.OwnerID, k.ProjectID, k.SiteID)).Error
}

func LockOperationsTx(tx *gorm.DB, k ToolScope) ([]Operation, error) {
	var rows []Operation
	err := operations(tx, k).Clauses(clause.Locking{Strength: "UPDATE"}).Order("metric").Find(&rows).Error
	return rows, err
}

// 每个行动只算一次，不按参与角色展开。仅统计本次检测之前的已复查轮次。
func OperationHistoryTx(tx *gorm.DB, k ToolScope) ([]OperationOutcome, error) {
	var rows []OperationOutcome
	err := tx.Model(&Operation{}).Select("source,metric,comparison,COUNT(*) AS count").
		Where("owner_id=? AND project_id=? AND site_id=? AND state='reviewed' AND checked_at IS NOT NULL AND handled_at IS NOT NULL AND latest IS NOT NULL", k.OwnerID, k.ProjectID, k.SiteID).
		Group("source,metric,comparison").Scan(&rows).Error
	return rows, err
}

type OperationObservation struct {
	ID         string          `json:"id"`
	Version    int64           `json:"version"`
	Recovered  bool            `json:"recovered"`
	NoticeID   string          `json:"notice_id,omitempty"`
	NoticeData json.RawMessage `json:"notice_data,omitempty"`
}

// 普通观测不覆盖已读标记、现有快照或报告。新提醒更换独立标识，不改变行动版本。
func ObserveOperationsTx(tx *gorm.DB, k ToolScope, started time.Time, rows []OperationObservation) (int64, error) {
	raw, err := json.Marshal(rows)
	if err != nil {
		return 0, err
	}
	q := tx.Exec(`UPDATE ai_operation AS a
 SET observed_at = ?, recovered = r.recovered,
     notice_id = COALESCE(r.notice_id, a.notice_id),
     notice_data = COALESCE(r.notice_data, a.notice_data),
     notice_read = CASE WHEN r.notice_id IS NULL THEN a.notice_read ELSE false END,
     notice_task_id = CASE WHEN r.notice_id IS NULL THEN a.notice_task_id ELSE NULL END
 FROM jsonb_to_recordset(?::jsonb) AS r(id uuid, version bigint,recovered boolean,notice_id uuid,notice_data jsonb)
 WHERE a.id=r.id AND a.version=r.version AND a.owner_id=? AND a.project_id=? AND a.site_id=? AND a.is_current`, started, string(raw), k.OwnerID, k.ProjectID, k.SiteID)
	return q.RowsAffected, q.Error
}

func ReadOperationNoticeTx(tx *gorm.DB, k ToolScope, id string, version int64, metric, source, noticeID string) (int64, error) {
	q := operations(tx, k).Where("id=? AND version=? AND metric=? AND source=? AND notice_id=?", id, version, metric, source, noticeID).UpdateColumn("notice_read", true)
	return q.RowsAffected, q.Error
}

func AttachOperationReportTx(tx *gorm.DB, k ToolScope, id string, version int64, noticeID, taskID string) error {
	return operations(tx, k).Where("id=? AND version=? AND notice_id=? AND notice_task_id IS NULL AND NOT recovered", id, version, noticeID).UpdateColumn("notice_task_id", taskID).Error
}
