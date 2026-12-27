package aimodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ToolScope struct {
	OwnerID           int64
	ProjectID, SiteID string
}
type ReusableTool struct {
	ToolKey, State        string
	Version, UseCount     int64
	Evidence              int
	FirstSeen, LastSeen   time.Time
	DecidedAt, LastUsedAt *time.Time
}

func (ReusableTool) TableName() string { return "ai_tool_reuse" }

func (m *Model) ReusableTools(ctx context.Context, k ToolScope) ([]ReusableTool, error) {
	var rows []ReusableTool
	err := m.db.WithContext(ctx).Model(&ReusableTool{}).
		Select("tool_key,state,version,cardinality(seen) AS evidence,first_seen,last_seen,decided_at,last_used_at,use_count").
		Where("owner_id=? AND project_id=? AND site_id=? AND state <> 'collecting'", k.OwnerID, k.ProjectID, k.SiteID).
		Order("tool_key").Find(&rows).Error
	return rows, err
}

// 同一执行轮次中的重复读取、模型重试和并发回调仅保留一份证据。
func (m *Model) ObserveToolTx(tx *gorm.DB, k ToolScope, key, digest string) (bool, error) {
	r := tx.Model(&ReusableTool{}).Clauses(clause.OnConflict{
		OnConstraint: "ai_tool_reuse_pkey",
		Where:        clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "ai_tool_reuse.state='collecting' AND NOT (ai_tool_reuse.seen && EXCLUDED.seen)"}}},
		DoUpdates:    clause.Assignments(map[string]any{"seen": gorm.Expr("ai_tool_reuse.seen || EXCLUDED.seen"), "last_seen": gorm.Expr("CURRENT_TIMESTAMP")}),
	}).Create(map[string]any{"owner_id": k.OwnerID, "project_id": k.ProjectID, "site_id": k.SiteID, "tool_key": key, "seen": gorm.Expr("ARRAY[?]::text[]", digest)})
	return r.RowsAffected == 1, r.Error
}

func (m *Model) SuggestToolTx(tx *gorm.DB, k ToolScope, key string, required int) error {
	return tx.Model(&ReusableTool{}).Where("owner_id=? AND project_id=? AND site_id=? AND tool_key=? AND state='collecting' AND cardinality(seen)=?", k.OwnerID, k.ProjectID, k.SiteID, key, required).Update("state", "suggested").Error
}

func (m *Model) DecideToolTx(tx *gorm.DB, k ToolScope, key, prior, next string, version int64) (int64, error) {
	r := tx.Model(&ReusableTool{}).Where("owner_id=? AND project_id=? AND site_id=? AND tool_key=? AND state=? AND version=?", k.OwnerID, k.ProjectID, k.SiteID, key, prior, version).
		Updates(map[string]any{"state": next, "version": gorm.Expr("version+1"), "decided_at": gorm.Expr("CURRENT_TIMESTAMP")})
	return r.RowsAffected, r.Error
}

func (m *Model) RecordToolUseTx(tx *gorm.DB, k ToolScope, key string, version int64) (int64, error) {
	r := tx.Model(&ReusableTool{}).Where("owner_id=? AND project_id=? AND site_id=? AND tool_key=? AND state='enabled' AND version=?", k.OwnerID, k.ProjectID, k.SiteID, key, version).
		Updates(map[string]any{"use_count": gorm.Expr("use_count+1"), "last_used_at": gorm.Expr("CURRENT_TIMESTAMP")})
	return r.RowsAffected, r.Error
}

// 每次用户重新认可都建立新的提议版本，不复用先前授权、使用计数或决定。
func (m *Model) ProposeReviewToolTx(tx *gorm.DB, k ToolScope, key, digest string) error {
	return tx.Model(&ReusableTool{}).Clauses(clause.OnConflict{
		OnConstraint: "ai_tool_reuse_pkey",
		DoUpdates: clause.Assignments(map[string]any{
			"state": "suggested", "seen": gorm.Expr("EXCLUDED.seen"), "version": gorm.Expr("ai_tool_reuse.version+1"),
			"first_seen": gorm.Expr("CURRENT_TIMESTAMP"), "last_seen": gorm.Expr("CURRENT_TIMESTAMP"),
			"decided_at": nil, "last_used_at": nil, "use_count": 0,
		}),
	}).Create(map[string]any{
		"owner_id": k.OwnerID, "project_id": k.ProjectID, "site_id": k.SiteID,
		"tool_key": key, "state": "suggested", "seen": gorm.Expr("ARRAY[?]::text[]", digest),
	}).Error
}

func (m *Model) RetireReviewToolTx(tx *gorm.DB, k ToolScope, key string) error {
	return tx.Model(&ReusableTool{}).Where("owner_id=? AND project_id=? AND site_id=? AND tool_key=? AND state <> 'ignored'", k.OwnerID, k.ProjectID, k.SiteID, key).
		Updates(map[string]any{"state": "ignored", "version": gorm.Expr("version+1"), "decided_at": gorm.Expr("CURRENT_TIMESTAMP")}).Error
}
