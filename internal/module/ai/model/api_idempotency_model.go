package aimodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameAPIIdempotency = "api_idempotency"

// APIIdempotencyRow 是一条 Open API v1 写请求的幂等台账记录。
type APIIdempotencyRow struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	Actor        int64     `gorm:"column:actor"`
	Method       string    `gorm:"column:method"`
	RoutePattern string    `gorm:"column:route_pattern"`
	IdemKey      string    `gorm:"column:idem_key"`
	RequestHash  string    `gorm:"column:request_hash"`
	StatusCode   int       `gorm:"column:status_code"`
	ResponseBody []byte    `gorm:"column:response_body"`
	CreateTime   time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (APIIdempotencyRow) TableName() string { return tableNameAPIIdempotency }

// APIIdempotencyModel 是 api_idempotency 表的访问单元。
type APIIdempotencyModel struct{ db *gorm.DB }

func NewAPIIdempotencyModel(db *gorm.DB) *APIIdempotencyModel {
	return &APIIdempotencyModel{db: db}
}

// Claim 由唯一索引裁决。只替换已过期的终态，同键换代时也更换 id，旧请求无法回写新记录。
func (m *APIIdempotencyModel) Claim(ctx context.Context, row *APIIdempotencyRow, cutoff time.Time) (bool, error) {
	res := m.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "actor"}, {Name: "method"}, {Name: "route_pattern"}, {Name: "idem_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"id", "request_hash", "status_code", "response_body", "create_time"}),
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "api_idempotency.status_code <> 0 AND api_idempotency.create_time <= ?", Vars: []any{cutoff}}}},
	}).Create(row)
	if res.Error != nil || res.RowsAffected > 0 {
		return res.RowsAffected == 1, res.Error
	}
	err := m.db.WithContext(ctx).Where("actor=? AND method=? AND route_pattern=? AND idem_key=?", row.Actor, row.Method, row.RoutePattern, row.IdemKey).Take(row).Error
	return false, err
}

func (m *APIIdempotencyModel) Complete(ctx context.Context, id int64, status int, body []byte, completed time.Time) error {
	var payload any
	if len(body) > 0 {
		payload = string(body)
	}
	res := m.db.WithContext(ctx).Model(&APIIdempotencyRow{}).Where("id=? AND status_code=0", id).Updates(map[string]any{
		"status_code": status, "response_body": payload, "create_time": completed,
	})
	if res.Error == nil && res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

func (m *APIIdempotencyModel) PurgeExpired(ctx context.Context, cutoff time.Time) error {
	return m.db.WithContext(ctx).Where("status_code <> 0 AND create_time <= ?", cutoff).Delete(&APIIdempotencyRow{}).Error
}
