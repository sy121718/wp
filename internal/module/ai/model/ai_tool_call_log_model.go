package aimodel

import (
	"context"
	"time"

	"go_wp/pkg/utils"
	"gorm.io/gorm"
)

const tableNameAIToolCallLog = "ai_tool_call_log"

type AIToolCallLogEntity struct {
	ID int64 `gorm:"column:id;primaryKey"`

	SessionID int64 `gorm:"column:session_id"`
	UserID    int64 `gorm:"column:user_id"`

	ToolName string `gorm:"column:tool_name"`

	ArgumentsSummary string `gorm:"column:arguments_summary"`
	ResultSummary    string `gorm:"column:result_summary"`

	ResultLen int64 `gorm:"column:result_len"`

	Truncated bool `gorm:"column:truncated"`

	Status string `gorm:"column:status"`

	ErrorKey string `gorm:"column:error_key"`

	LatencyMs  int64     `gorm:"column:latency_ms"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (AIToolCallLogEntity) TableName() string { return tableNameAIToolCallLog }

type ToolCallLogModel struct {
	db *gorm.DB
}

func NewToolCallLogModel(db *gorm.DB) *ToolCallLogModel { return &ToolCallLogModel{db: db} }

func (m *ToolCallLogModel) logs(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&AIToolCallLogEntity{})
}

func (m *ToolCallLogModel) Insert(ctx context.Context, e *AIToolCallLogEntity) error {
	if e == nil {
		return nil
	}
	return m.logs(ctx).Create(e).Error
}

// ToolCallLogFilter 是工具调用审计的筛选事实。
//
// UserID 是**可信身份**（认证上下文注入），不是可选条件：审计出口只能看自己的
// 流水，查询始终带上它；其余条件只在有值时才参与。
type ToolCallLogFilter struct {
	UserID    int64
	Tool      string
	Status    string
	Statuses  []string
	SessionID int64
	From      time.Time
	To        time.Time
}

// apply 是唯一一份筛选条件构造：列表与 count 各建一次语句复用同一份条件。
// UserID == 0 仅由超管全站审计入口传入；大于 0 时严格按本人过滤。
func (f ToolCallLogFilter) apply(q *gorm.DB) *gorm.DB {
	if f.UserID > 0 {
		q = q.Where("user_id = ?", f.UserID)
	}
	if f.Tool != "" {
		q = q.Where("tool_name = ?", f.Tool)
	}
	if statuses := utils.MergeTrimmed(f.Status, f.Statuses); len(statuses) == 1 {
		q = q.Where("status = ?", statuses[0])
	} else if len(statuses) > 1 {
		q = q.Where("status IN ?", statuses)
	}
	if f.SessionID > 0 {
		q = q.Where("session_id = ?", f.SessionID)
	}
	if !f.From.IsZero() {
		q = q.Where("create_time >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("create_time < ?", f.To)
	}
	return q
}

// ListPage 返回该用户的一页流水与同口径总数。
//
// count 与列表各建一条语句，条件都由 apply 生成：两个数字回答的是同一批行。
// 排序稳定 id DESC，与 (user_id, id DESC) 索引方向一致。
func (m *ToolCallLogModel) ListPage(ctx context.Context, f ToolCallLogFilter, offset, limit int) (rows []AIToolCallLogEntity, total int64, err error) {
	// 负数身份非法：返回空页而不是全表；0 仅用于超管全站审计（BUG-168）。
	if f.UserID < 0 {
		return nil, 0, nil
	}
	if err = f.apply(m.logs(ctx)).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = toolCallLogDefaultLimit
	}
	if offset < 0 {
		offset = 0
	}
	err = f.apply(m.logs(ctx)).Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}

const toolCallLogDefaultLimit = 20

func (m *ToolCallLogModel) ListBySession(ctx context.Context, sessionID int64, limit int) (rows []AIToolCallLogEntity, err error) {
	if limit <= 0 {
		limit = 50
	}
	err = m.logs(ctx).Where("session_id = ?", sessionID).Order("id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}
