package seomodel

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	seoenums "go_wp/internal/module/seo/enums"
	"go_wp/pkg/rls"
)

// Approval 是写动作的审批事实。
type Approval struct {
	ID         string     `gorm:"column:id;primaryKey"`
	ProjectID  string     `gorm:"column:project_id"`
	JobID      *string    `gorm:"column:job_id"`
	Operation  string     `gorm:"column:operation"`
	Target     string     `gorm:"column:target"`
	Params     RawJSON    `gorm:"column:params;type:jsonb"`
	ParamsHash string     `gorm:"column:params_hash"`
	Status     string     `gorm:"column:status"`
	Version    int64      `gorm:"column:version"`
	ExpiresAt  time.Time  `gorm:"column:expires_at"`
	ApprovedAt *time.Time `gorm:"column:approved_at"`
	ApprovedBy uint64     `gorm:"column:approved_by"`
	Note       string     `gorm:"column:note"`
	CreateTime time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (Approval) TableName() string { return "seo_approvals" }

// ToolCall 是一次工具调用的证据。
type ToolCall struct {
	ID         string    `gorm:"column:id;primaryKey"`
	ProjectID  string    `gorm:"column:project_id"`
	JobID      string    `gorm:"column:job_id"`
	NodeID     string    `gorm:"column:node_id"`
	Operation  string    `gorm:"column:operation"`
	Target     string    `gorm:"column:target"`
	Params     RawJSON   `gorm:"column:params;type:jsonb"`
	ParamsHash string    `gorm:"column:params_hash"`
	Status     string    `gorm:"column:status"`
	Attempt    int       `gorm:"column:attempt"`
	RemoteID   string    `gorm:"column:remote_id"`
	Readback   RawJSON   `gorm:"column:readback;type:jsonb"`
	Error      string    `gorm:"column:error"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (ToolCall) TableName() string { return "seo_tool_calls" }

// ReviewVerdict 是一次复核结论。
type ReviewVerdict struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ProjectID     string    `gorm:"column:project_id"`
	JobID         string    `gorm:"column:job_id"`
	WriterActor   uint64    `gorm:"column:writer_actor"`
	ReviewerActor uint64    `gorm:"column:reviewer_actor"`
	Decision      string    `gorm:"column:decision"`
	Note          string    `gorm:"column:note"`
	Findings      RawJSON   `gorm:"column:findings;type:jsonb"`
	CreateTime    time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (ReviewVerdict) TableName() string { return "seo_review_verdicts" }

// CreateApproval 写入待审批事实。
func (m *Model) CreateApproval(ctx context.Context, projectID string, approval *Approval) error {
	if approval == nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		approval.ProjectID = projectID
		if approval.ID == "" {
			approval.ID = uuid.NewString()
		}
		if approval.Status == "" {
			approval.Status = "pending"
		}
		if len(approval.Params) == 0 {
			approval.Params = RawJSON(`{}`)
		}
		return tx.Create(approval).Error
	})
}

// ApprovalByID 读取本工程审批。
func (m *Model) ApprovalByID(ctx context.Context, projectID, approvalID string) (*Approval, error) {
	var row Approval
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, approvalID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListApprovals 读取本工程审批；status 为空表示全部。
func (m *Model) ListApprovals(ctx context.Context, projectID, status string, limit int) ([]Approval, error) {
	var rows []Approval
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		query := tx.Where("project_id = ?", projectID)
		if status != "" {
			query = query.Where("status = ?", status)
		}
		return query.Order("create_time DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// DecideApproval 审批通过或拒绝；只有 pending 可推进。
func (m *Model) DecideApproval(ctx context.Context, projectID, approvalID, decision, note string, actorID uint64, now time.Time) error {
	if decision != "approved" && decision != "rejected" {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var approval Approval
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND id = ?", projectID, approvalID).First(&approval).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return seoenums.Err(seoenums.ErrApprovalMismatch)
			}
			return err
		}
		if approval.Status != "pending" {
			return seoenums.Err(seoenums.ErrApprovalMismatch)
		}
		if !now.Before(approval.ExpiresAt) {
			return seoenums.Err(seoenums.ErrApprovalExpired)
		}
		result := tx.Model(&Approval{}).
			Where("project_id = ? AND id = ? AND version = ? AND status = ?",
				projectID, approvalID, approval.Version, "pending").
			Updates(map[string]any{
				"status": decision, "version": gorm.Expr("version + 1"),
				"approved_at": now, "approved_by": actorID, "note": note, "update_time": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return seoenums.Err(seoenums.ErrApprovalMismatch)
		}
		if approval.JobID != nil {
			var job Job
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("project_id = ? AND id = ?", projectID, *approval.JobID).First(&job).Error; err != nil {
				return err
			}
			if err := appendJobEvent(tx, projectID, *approval.JobID, nil, "approval_"+decision,
				mustPayload(map[string]any{"approvalId": approvalID, "operation": approval.Operation})); err != nil {
				return err
			}
		}
		return nil
	})
}

// CreateToolCall 写入一次工具调用开始事实。
func (m *Model) CreateToolCall(ctx context.Context, projectID string, call *ToolCall) error {
	if call == nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		call.ProjectID = projectID
		if call.ID == "" {
			call.ID = uuid.NewString()
		}
		if call.Status == "" {
			call.Status = "started"
		}
		if call.Attempt == 0 {
			call.Attempt = 1
		}
		if len(call.Params) == 0 {
			call.Params = RawJSON(`{}`)
		}
		return tx.Create(call).Error
	})
}

// FinishToolCall 写入调用终态与读回。
func (m *Model) FinishToolCall(ctx context.Context, projectID, callID, status string, readback []byte, errText string) error {
	if status != "succeeded" && status != "failed" && status != "unknown" {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		updates := map[string]any{
			"status": status, "error": errText, "update_time": time.Now(),
		}
		if len(readback) > 0 {
			updates["readback"] = RawJSON(readback)
		}
		result := tx.Model(&ToolCall{}).
			Where("project_id = ? AND id = ? AND status = ?", projectID, callID, "started").
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return seoenums.Err(seoenums.ErrJobState)
		}
		return nil
	})
}

// ToolCallByID 读取本工程工具调用。
func (m *Model) ToolCallByID(ctx context.Context, projectID, callID string) (*ToolCall, error) {
	var row ToolCall
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, callID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListToolCalls 读取一条任务的工具调用。
func (m *Model) ListToolCalls(ctx context.Context, projectID, jobID string, limit int) ([]ToolCall, error) {
	var rows []ToolCall
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND job_id = ?", projectID, jobID).
			Order("create_time ASC, id ASC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// RetryToolCall 拒绝结果未知的盲目重试。
func (m *Model) RetryToolCall(ctx context.Context, projectID, callID string) error {
	call, err := m.ToolCallByID(ctx, projectID, callID)
	if err != nil {
		return err
	}
	if call == nil {
		return seoenums.Err(seoenums.ErrJobMissing)
	}
	switch call.Status {
	case "unknown":
		return seoenums.Err(seoenums.ErrUnknownOutcome)
	case "succeeded":
		return nil
	default:
		return seoenums.Err(seoenums.ErrJobState)
	}
}

// CreateVerdict 写入复核结论。
func (m *Model) CreateVerdict(ctx context.Context, projectID string, verdict *ReviewVerdict) error {
	if verdict == nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		verdict.ProjectID = projectID
		if verdict.ID == "" {
			verdict.ID = uuid.NewString()
		}
		if len(verdict.Findings) == 0 {
			verdict.Findings = RawJSON(`[]`)
		}
		return tx.Create(verdict).Error
	})
}

// ListVerdicts 读取一条任务的复核结论。
func (m *Model) ListVerdicts(ctx context.Context, projectID, jobID string, limit int) ([]ReviewVerdict, error) {
	var rows []ReviewVerdict
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND job_id = ?", projectID, jobID).
			Order("create_time DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// ListRecentVerdicts 读取工程最近的复核结论。
func (m *Model) ListRecentVerdicts(ctx context.Context, projectID string, limit int) ([]ReviewVerdict, error) {
	var rows []ReviewVerdict
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("create_time DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}
