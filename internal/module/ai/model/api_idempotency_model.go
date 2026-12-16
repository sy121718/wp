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

const apiIdempotencyWindow = 24 * time.Hour

// Lookup 查同 (actor, method, route_pattern, idem_key) 的 24h 内记录。
func (m *APIIdempotencyModel) Lookup(ctx context.Context, actor int64, method, route, key string) (*APIIdempotencyRow, bool, error) {
	var row APIIdempotencyRow
	err := m.db.WithContext(ctx).Model(&APIIdempotencyRow{}).
		Where("actor = ? AND method = ? AND route_pattern = ? AND idem_key = ? AND create_time > ?",
			actor, method, route, key, time.Now().Add(-apiIdempotencyWindow)).
		Order("id DESC").Limit(1).Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &row, true, nil
}

// Save 落首次响应；同键冲突静默忽略（已有记录由调用方回放判定）。
func (m *APIIdempotencyModel) Save(ctx context.Context, row *APIIdempotencyRow) error {
	if row == nil {
		return nil
	}
	return m.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

// PurgeExpired 清理超过 24h 窗口的幂等记录。
func (m *APIIdempotencyModel) PurgeExpired(ctx context.Context) (int64, error) {
	res := m.db.WithContext(ctx).Where("create_time <= ?", time.Now().Add(-apiIdempotencyWindow)).
		Delete(&APIIdempotencyRow{})
	return res.RowsAffected, res.Error
}
