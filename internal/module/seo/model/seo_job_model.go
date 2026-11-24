package seomodel

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	seoenums "go_wp/internal/module/seo/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// Job 是一条只读 AI 任务。
type Job struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ProjectID     string    `gorm:"column:project_id"`
	State         string    `gorm:"column:state"`
	Version       int64     `gorm:"column:version"`
	Goal          string    `gorm:"column:goal"`
	SkillKey      string    `gorm:"column:skill_key"`
	CreatedBy     uint64    `gorm:"column:created_by"`
	Currency      string    `gorm:"column:currency"`
	CostAmount    float64   `gorm:"column:cost_amount"`
	WaitingReason string    `gorm:"column:waiting_reason"`
	CreateTime    time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime    time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (Job) TableName() string { return "seo_jobs" }

// JobNode 是任务里的一个角色节点。
type JobNode struct {
	ID         string     `gorm:"column:id;primaryKey"`
	ProjectID  string     `gorm:"column:project_id"`
	JobID      string     `gorm:"column:job_id"`
	NodeKey    string     `gorm:"column:node_key"`
	Role       string     `gorm:"column:role"`
	Title      string     `gorm:"column:title"`
	State      string     `gorm:"column:state"`
	Version    int64      `gorm:"column:version"`
	Attempts   int        `gorm:"column:attempts"`
	Worker     string     `gorm:"column:worker"`
	LeaseUntil *time.Time `gorm:"column:lease_until"`
	DependsOn  string     `gorm:"column:depends_on"`
	Input      RawJSON    `gorm:"column:input;type:jsonb"`
	Result     RawJSON    `gorm:"column:result;type:jsonb"`
	Evidence   RawJSON    `gorm:"column:evidence;type:jsonb"`
	Error      string     `gorm:"column:error"`
	StartedAt  *time.Time `gorm:"column:started_at"`
	FinishedAt *time.Time `gorm:"column:finished_at"`
	CreateTime time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (JobNode) TableName() string { return "seo_job_nodes" }

// JobEvent 是任务事件游标的一行。
type JobEvent struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	ProjectID  string    `gorm:"column:project_id"`
	JobID      string    `gorm:"column:job_id"`
	NodeID     *string   `gorm:"column:node_id"`
	Seq        int64     `gorm:"column:seq"`
	Kind       string    `gorm:"column:kind"`
	Payload    RawJSON   `gorm:"column:payload;type:jsonb"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (JobEvent) TableName() string { return "seo_job_events" }

// JobNodeCounts 是任务节点的聚合进度。
type JobNodeCounts struct {
	JobID     string `gorm:"column:job_id"`
	Total     int64  `gorm:"column:total"`
	Succeeded int64  `gorm:"column:succeeded"`
	Failed    int64  `gorm:"column:failed"`
	Running   int64  `gorm:"column:running"`
}

// CreateJob 在事务内创建任务、角色节点与首条事件。
func (m *Model) CreateJob(ctx context.Context, projectID string, job *Job, nodes []JobNode) error {
	if job == nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		job.ProjectID = projectID
		if job.ID == "" {
			job.ID = uuid.NewString()
		}
		if job.State == "" {
			job.State = "ready"
		}
		if job.Currency == "" {
			job.Currency = "USD"
		}
		if err := tx.Create(job).Error; err != nil {
			return err
		}
		for i := range nodes {
			nodes[i].ProjectID = projectID
			nodes[i].JobID = job.ID
			if nodes[i].ID == "" {
				nodes[i].ID = uuid.NewString()
			}
			if nodes[i].State == "" {
				nodes[i].State = "pending"
			}
			if len(nodes[i].Input) == 0 {
				nodes[i].Input = RawJSON(`{}`)
			}
			if len(nodes[i].Result) == 0 {
				nodes[i].Result = RawJSON(`{}`)
			}
			if len(nodes[i].Evidence) == 0 {
				nodes[i].Evidence = RawJSON(`{}`)
			}
			if err := tx.Create(&nodes[i]).Error; err != nil {
				return err
			}
		}
		payload, _ := json.Marshal(map[string]any{"state": "ready", "nodes": len(nodes)})
		return appendJobEvent(tx, projectID, job.ID, nil, "job_created", payload)
	})
}

// JobByID 读取本工程的一条任务。
func (m *Model) JobByID(ctx context.Context, projectID, jobID string) (*Job, error) {
	var row Job
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, jobID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CountActiveJobs 统计本工程未结束任务，用于创建配额。
func (m *Model) CountActiveJobs(ctx context.Context, projectID string) (int64, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Job{}).
			Where("project_id = ? AND state IN ?", projectID, []string{"ready", "running", "paused"}).
			Count(&count).Error
	})
	return count, err
}

// ListJobs 读取本工程最近的任务。
func (m *Model) ListJobs(ctx context.Context, projectID string, limit int) ([]Job, error) {
	var rows []Job
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("create_time DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// ListJobNodes 读取一条任务的全部角色节点。
func (m *Model) ListJobNodes(ctx context.Context, projectID, jobID string) ([]JobNode, error) {
	var rows []JobNode
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND job_id = ?", projectID, jobID).
			Order("create_time ASC, node_key ASC").Find(&rows).Error
	})
	return rows, err
}

// NodeByKey 读取一条任务里的指定节点。
func (m *Model) NodeByKey(ctx context.Context, projectID, jobID, nodeKey string) (*JobNode, error) {
	var row JobNode
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND job_id = ? AND node_key = ?", projectID, jobID, nodeKey).
			First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// JobProgress 读取一组任务的节点进度。
func (m *Model) JobProgress(ctx context.Context, projectID string, jobIDs []string) (map[string]JobNodeCounts, error) {
	out := map[string]JobNodeCounts{}
	if len(jobIDs) == 0 {
		return out, nil
	}
	var rows []JobNodeCounts
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&JobNode{}).
			Select(`job_id, COUNT(*) AS total,
				COUNT(*) FILTER (WHERE state = 'succeeded') AS succeeded,
				COUNT(*) FILTER (WHERE state = 'failed') AS failed,
				COUNT(*) FILTER (WHERE state = 'running') AS running`).
			Where("project_id = ? AND job_id IN ?", projectID, jobIDs).
			Group("job_id").Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.JobID] = row
	}
	return out, nil
}

// ListJobEvents 读取事件游标。
func (m *Model) ListJobEvents(ctx context.Context, projectID, jobID string, limit int) ([]JobEvent, error) {
	var rows []JobEvent
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND job_id = ?", projectID, jobID).
			Order("seq ASC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// TransitionJob 以版本 CAS 推进任务状态并追加事件。
func (m *Model) TransitionJob(ctx context.Context, projectID, jobID string, expected int64,
	from []string, to, reason string) (int64, error) {
	var version int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		result := tx.Model(&Job{}).
			Where("project_id = ? AND id = ? AND version = ? AND state IN ?", projectID, jobID, expected, from).
			Updates(map[string]any{
				"state": to, "version": gorm.Expr("version + 1"),
				"waiting_reason": reason, "update_time": time.Now(),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			if err := jobExists(tx, projectID, jobID); err != nil {
				return err
			}
			return seoenums.Err(seoenums.ErrJobState)
		}
		if err := appendJobEvent(tx, projectID, jobID, nil, "job_"+to,
			mustPayload(map[string]any{"from": from, "to": to, "reason": reason})); err != nil {
			return err
		}
		version = expected + 1
		return nil
	})
	return version, err
}

// ClaimNode 领取一个就绪节点；暂停/取消的任务不会被领取。
func (m *Model) ClaimNode(ctx context.Context, projectID, jobID, worker string) (*JobNode, error) {
	var claimed *JobNode
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var job Job
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND id = ?", projectID, jobID).First(&job).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return seoenums.Err(seoenums.ErrJobMissing)
			}
			return err
		}
		if job.State != "ready" && job.State != "running" {
			return seoenums.Err(seoenums.ErrJobNoClaim)
		}
		var nodes []JobNode
		if err := tx.Where("project_id = ? AND job_id = ? AND (state = ? OR (state = ? AND (lease_until IS NULL OR lease_until < now())))",
			projectID, jobID, "pending", "running").
			Order("create_time ASC, node_key ASC").Find(&nodes).Error; err != nil {
			return err
		}
		for i := range nodes {
			node := &nodes[i]
			if node.DependsOn != "" {
				var dep JobNode
				if err := tx.Where("project_id = ? AND job_id = ? AND node_key = ?", projectID, jobID, node.DependsOn).
					First(&dep).Error; err != nil || dep.State != "succeeded" {
					continue
				}
			}
			now := time.Now()
			lease := now.Add(5 * time.Minute)
			result := tx.Model(&JobNode{}).
				Where("project_id = ? AND id = ? AND version = ? AND (state = ? OR (state = ? AND (lease_until IS NULL OR lease_until < now())))",
					projectID, node.ID, node.Version, "pending", "running").
				Updates(map[string]any{
					"state": "running", "version": gorm.Expr("version + 1"),
					"attempts": gorm.Expr("attempts + 1"), "worker": worker,
					"lease_until": lease, "started_at": now, "update_time": now,
				})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				continue
			}
			if job.State == "ready" {
				if err := tx.Model(&Job{}).
					Where("project_id = ? AND id = ? AND version = ? AND state = ?", projectID, jobID, job.Version, "ready").
					Updates(map[string]any{
						"state": "running", "version": gorm.Expr("version + 1"), "update_time": now,
					}).Error; err != nil {
					return err
				}
			}
			node.State = "running"
			node.Version++
			node.Attempts++
			node.Worker = worker
			node.LeaseUntil = &lease
			node.StartedAt = &now
			if err := appendJobEvent(tx, projectID, jobID, &node.ID, "node_claimed",
				mustPayload(map[string]any{"node": node.NodeKey, "role": node.Role, "worker": worker})); err != nil {
				return err
			}
			claimed = node
			return nil
		}
		return seoenums.Err(seoenums.ErrJobNoClaim)
	})
	return claimed, err
}

// FinishNode 以版本 CAS 写入节点终态，并推进任务终态。
func (m *Model) FinishNode(ctx context.Context, projectID, jobID, nodeID string, expected int64,
	state string, result, evidence []byte, errText string) error {
	if state != "succeeded" && state != "failed" && state != "cancelled" {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var job Job
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND id = ?", projectID, jobID).First(&job).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return seoenums.Err(seoenums.ErrJobMissing)
			}
			return err
		}
		now := time.Now()
		updates := map[string]any{
			"state": state, "version": gorm.Expr("version + 1"), "lease_until": nil,
			"error": errText, "finished_at": now, "update_time": now,
		}
		if len(result) > 0 {
			updates["result"] = RawJSON(result)
		}
		if len(evidence) > 0 {
			updates["evidence"] = RawJSON(evidence)
		}
		res := tx.Model(&JobNode{}).
			Where("project_id = ? AND id = ? AND version = ? AND state = ?", projectID, nodeID, expected, "running").
			Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return seoenums.Err(seoenums.ErrJobState)
		}
		kind := "node_" + state
		if err := appendJobEvent(tx, projectID, jobID, &nodeID, kind,
			mustPayload(map[string]any{"state": state, "error": errText})); err != nil {
			return err
		}
		if state == "failed" {
			if err := tx.Model(&JobNode{}).
				Where("project_id = ? AND job_id = ? AND id <> ? AND state IN ?",
					projectID, jobID, nodeID, []string{"pending", "running"}).
				Updates(map[string]any{
					"state": "skipped", "version": gorm.Expr("version + 1"),
					"lease_until": nil, "finished_at": now, "update_time": now,
				}).Error; err != nil {
				return err
			}
			if job.State != "failed" && job.State != "cancelled" {
				if err := tx.Model(&Job{}).Where("project_id = ? AND id = ?", projectID, jobID).
					Updates(map[string]any{
						"state": "failed", "version": gorm.Expr("version + 1"),
						"waiting_reason": errText, "update_time": now,
					}).Error; err != nil {
					return err
				}
				if err := appendJobEvent(tx, projectID, jobID, nil, "job_failed",
					mustPayload(map[string]any{"reason": errText})); err != nil {
					return err
				}
			}
			return nil
		}
		var pending int64
		if err := tx.Model(&JobNode{}).
			Where("project_id = ? AND job_id = ? AND state IN ?", projectID, jobID, []string{"pending", "running"}).
			Count(&pending).Error; err != nil {
			return err
		}
		if pending == 0 && job.State != "cancelled" && job.State != "failed" {
			if err := tx.Model(&Job{}).Where("project_id = ? AND id = ?", projectID, jobID).
				Updates(map[string]any{
					"state": "succeeded", "version": gorm.Expr("version + 1"),
					"waiting_reason": "", "update_time": now,
				}).Error; err != nil {
				return err
			}
			if err := appendJobEvent(tx, projectID, jobID, nil, "job_succeeded", RawJSON(`{}`)); err != nil {
				return err
			}
		}
		return nil
	})
}

// CancelNodes 把未完成节点标记为已取消。
func (m *Model) CancelNodes(ctx context.Context, projectID, jobID string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&JobNode{}).
			Where("project_id = ? AND job_id = ? AND state IN ?", projectID, jobID, []string{"pending", "running"}).
			Updates(map[string]any{
				"state": "cancelled", "version": gorm.Expr("version + 1"),
				"lease_until": nil, "finished_at": time.Now(), "update_time": time.Now(),
			}).Error
	})
}

func jobExists(tx *gorm.DB, projectID, jobID string) error {
	var count int64
	if err := tx.Model(&Job{}).Where("project_id = ? AND id = ?", projectID, jobID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return seoenums.Err(seoenums.ErrJobMissing)
	}
	return nil
}

func appendJobEvent(tx *gorm.DB, projectID, jobID string, nodeID *string, kind string, payload []byte) error {
	var maxSeq int64
	if err := tx.Model(&JobEvent{}).
		Where("project_id = ? AND job_id = ?", projectID, jobID).
		Select("COALESCE(MAX(seq), 0)").Scan(&maxSeq).Error; err != nil {
		return err
	}
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	return tx.Create(&JobEvent{
		ProjectID: projectID, JobID: jobID, NodeID: nodeID,
		Seq: maxSeq + 1, Kind: kind, Payload: RawJSON(payload),
	}).Error
}

func mustPayload(value any) RawJSON {
	raw, err := json.Marshal(value)
	if err != nil {
		return RawJSON(`{}`)
	}
	return RawJSON(raw)
}
