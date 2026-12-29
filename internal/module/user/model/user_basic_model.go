package model

import (
	"context"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	userBasicBatchChunk  = 500
	userBasicDefaultCap  = 1000
	userBasicMaxLimitCap = 5000
)

const userBasicColumns = "id, username, email, nickname, display_name, status, registered_at"

// CreateBatchTx 在调用方事务内分批写入多个客户账号。
func (m *UserModel) CreateBatchTx(ctx context.Context, tx *gorm.DB, rows []*UserEntity) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Model(&UserEntity{}).CreateInBatches(rows, 100).Error
}

// 账号资料、凭据与状态只开放各自主流程实际修改的列，私有 meta 由偏好写入口维护。
func validateUserUpdates(updates map[string]any) error {
	for column := range updates {
		switch column {
		case "nickname", "password", "status", "email_verified_at", "activation_key", "activation_expires_at",
			"login_failure_count", "locked_until_time", "last_failure_time", "update_time":
		default:
			return gorm.ErrInvalidField
		}
	}
	return nil
}

// PatchTx 在调用方事务内增量更新单个客户账号字段。
func (m *UserModel) PatchTx(ctx context.Context, tx *gorm.DB, id uint64, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	if err := validateUserUpdates(updates); err != nil {
		return err
	}
	return userRows(ctx, tx).Where("id = ?", id).Updates(updates).Error
}

// ReplaceTx 在调用方事务内覆盖更新客户账号实体。
func (m *UserModel) ReplaceTx(ctx context.Context, tx *gorm.DB, e *UserEntity) error {
	if e == nil {
		return nil
	}
	return tx.WithContext(ctx).Model(&UserEntity{}).Where("id = ?", e.ID).Save(e).Error
}

// UpdateBatchTx 在调用方事务内对升序 ID 批次统一写入字段更新（先排序防死锁）。
func (m *UserModel) UpdateBatchTx(ctx context.Context, tx *gorm.DB, ids []uint64, updates map[string]any) (int64, error) {
	clean := normalizeUserUintIDs(ids)
	if len(clean) == 0 || len(updates) == 0 {
		return 0, nil
	}
	if err := validateUserUpdates(updates); err != nil {
		return 0, err
	}
	slices.Sort(clean)
	res := userRows(ctx, tx).Where("id IN ?", clean).Updates(updates)
	return res.RowsAffected, res.Error
}

// DeleteTx 在调用方事务内软删除单个客户账号。
func (m *UserModel) DeleteTx(ctx context.Context, tx *gorm.DB, id uint64, at time.Time) error {
	_, err := m.DeleteBatchTx(ctx, tx, []uint64{id}, at)
	return err
}

// DeleteBatchTx 在调用方事务内按升序 ID 批次软删除多个客户账号（先排序防死锁）。
func (m *UserModel) DeleteBatchTx(ctx context.Context, tx *gorm.DB, ids []uint64, at time.Time) (int64, error) {
	clean := normalizeUserUintIDs(ids)
	if len(clean) == 0 {
		return 0, nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	slices.Sort(clean)
	res := tx.WithContext(ctx).Model(&UserEntity{}).
		Where("id IN ?", clean).
		Update("deleted_at", at)
	return res.RowsAffected, res.Error
}

// GetBasic 查询单个客户账号的轻量基础字段。
func (m *UserModel) GetBasic(ctx context.Context, id uint64) (*UserEntity, error) {
	if id == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	rows, err := m.ListBasicByIDs(ctx, []uint64{id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return rows[0], nil
}

// ListBasicByIDs 批量读取客户轻量基础行：空切片早退 + 去重 + 500 条分片。
func (m *UserModel) ListBasicByIDs(ctx context.Context, ids []uint64) ([]*UserEntity, error) {
	clean := normalizeUserUintIDs(ids)
	if len(clean) == 0 {
		return nil, nil
	}
	out := make([]*UserEntity, 0, len(clean))
	for start := 0; start < len(clean); start += userBasicBatchChunk {
		end := start + userBasicBatchChunk
		if end > len(clean) {
			end = len(clean)
		}
		var chunk []*UserEntity
		if err := m.DB(ctx).Select(userBasicColumns).
			Where("id IN ?", clean[start:end]).
			Find(&chunk).Error; err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

// ListAllBasic 按状态与安全上限读取客户轻量基础投影。
func (m *UserModel) ListAllBasic(ctx context.Context, status *int, limit int) ([]*UserEntity, error) {
	if limit <= 0 {
		limit = userBasicDefaultCap
	}
	if limit > userBasicMaxLimitCap {
		limit = userBasicMaxLimitCap
	}
	q := m.DB(ctx).Select(userBasicColumns)
	if status != nil {
		q = q.Where("status = ?", *status)
	}
	var out []*UserEntity
	err := q.Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}

func normalizeUserUintIDs(ids []uint64) []uint64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[uint64]struct{}, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// ListRolesByIDs 批量读用户角色标签（users.metadata.roles）。
func (m *UserModel) ListRolesByIDs(ctx context.Context, ids []uint64) (map[uint64][]string, error) {
	out := map[uint64][]string{}
	clean := normalizeUserUintIDs(ids)
	if len(clean) == 0 {
		return out, nil
	}
	var rows []*UserEntity
	for start := 0; start < len(clean); start += userBasicBatchChunk {
		end := start + userBasicBatchChunk
		if end > len(clean) {
			end = len(clean)
		}
		var chunk []*UserEntity
		if err := m.DB(ctx).Select("id, metadata").
			Where("id IN ?", clean[start:end]).
			Find(&chunk).Error; err != nil {
			return out, err
		}
		rows = append(rows, chunk...)
	}
	for _, r := range rows {
		if r == nil || r.Metadata == nil {
			continue
		}
		raw, ok := r.Metadata["roles"]
		if !ok {
			continue
		}
		var roles []string
		switch v := raw.(type) {
		case []any:
			for _, it := range v {
				if s, ok := it.(string); ok && s != "" {
					roles = append(roles, s)
				}
			}
		case string:
			for _, p := range strings.Split(v, ",") {
				if s := strings.TrimSpace(p); s != "" {
					roles = append(roles, s)
				}
			}
		}
		if len(roles) > 0 {
			out[r.ID] = roles
		}
	}
	return out, nil
}
