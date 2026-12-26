package model

import (
	"context"
	"slices"
	"strings"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

const (
	orderBasicBatchChunk  = 500
	orderBasicDefaultCap  = 1000
	orderBasicMaxLimitCap = 5000
)

const orderBasicColumns = "id, project_id, order_no, status, currency, subtotal, total, base_total, user_id, customer_email, customer_name, create_time"

// CreateBatchTx 在调用方事务内分批写入多条订单。
func (m *OrderModel) CreateBatchTx(ctx context.Context, tx *gorm.DB, projectID string, rows []*OrderEntity) error {
	if len(rows) == 0 {
		return nil
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return serr
	}
	return tx.WithContext(ctx).Model(&OrderEntity{}).CreateInBatches(rows, 100).Error
}

// PatchTx 在调用方事务内增量更新单条订单字段（带工程作用域校验）。
func (m *OrderModel) PatchTx(ctx context.Context, tx *gorm.DB, projectID string, id uint64, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	if strings.TrimSpace(projectID) != "" {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
	}
	q := tx.WithContext(ctx).Model(&OrderEntity{}).Where("id = ?", id)
	if strings.TrimSpace(projectID) != "" {
		q = q.Where("project_id = ?", projectID)
	}
	return q.Updates(updates).Error
}

// ReplaceTx 在调用方事务内覆盖更新订单实体行。
func (m *OrderModel) ReplaceTx(ctx context.Context, tx *gorm.DB, e *OrderEntity) error {
	if e == nil {
		return nil
	}
	if strings.TrimSpace(e.ProjectID) == "" {
		return ErrProjectRequired
	}
	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	return tx.WithContext(ctx).Model(&OrderEntity{}).
		Where("id = ? AND project_id = ?", e.ID, e.ProjectID).
		Save(e).Error
}

// UpdateBatchTx 在调用方事务内按升序 ID 批次统一更新指定字段（先排序防死锁）。
func (m *OrderModel) UpdateBatchTx(ctx context.Context, tx *gorm.DB, projectID string, ids []uint64, updates map[string]any) (int64, error) {
	clean := normalizeUintIDs(ids)
	if len(clean) == 0 || len(updates) == 0 {
		return 0, nil
	}
	if strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return 0, serr
	}
	slices.Sort(clean)
	res := tx.WithContext(ctx).Model(&OrderEntity{}).
		Where("project_id = ? AND id IN ?", projectID, clean).
		Updates(updates)
	return res.RowsAffected, res.Error
}

// DeleteTx 在调用方事务内删除单条订单。
func (m *OrderModel) DeleteTx(ctx context.Context, tx *gorm.DB, projectID string, id uint64) error {
	_, err := m.DeleteBatchTx(ctx, tx, projectID, []uint64{id})
	return err
}

// DeleteBatchTx 在调用方事务内按升序 ID 批次删除多条订单（先排序防死锁）。
func (m *OrderModel) DeleteBatchTx(ctx context.Context, tx *gorm.DB, projectID string, ids []uint64) (int64, error) {
	clean := normalizeUintIDs(ids)
	if len(clean) == 0 {
		return 0, nil
	}
	if strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return 0, serr
	}
	slices.Sort(clean)
	res := tx.WithContext(ctx).Model(&OrderEntity{}).
		Where("project_id = ? AND id IN ?", projectID, clean).
		Delete(&OrderEntity{})
	return res.RowsAffected, res.Error
}

// GetBasic 查询单条订单轻量基础列。
func (m *OrderModel) GetBasic(ctx context.Context, projectID string, id uint64) (*OrderEntity, error) {
	if id == 0 {
		return nil, nil
	}
	rows, err := m.ListBasicByIDs(ctx, projectID, []uint64{id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// ListBasicByIDs 批量读取订单轻量基础列：空切片早退 + 去重 + 500 条分片。
func (m *OrderModel) ListBasicByIDs(ctx context.Context, projectID string, ids []uint64) ([]*OrderEntity, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	clean := normalizeUintIDs(ids)
	if len(clean) == 0 {
		return nil, nil
	}
	out := make([]*OrderEntity, 0, len(clean))
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for start := 0; start < len(clean); start += orderBasicBatchChunk {
			end := start + orderBasicBatchChunk
			if end > len(clean) {
				end = len(clean)
			}
			var chunk []*OrderEntity
			if qerr := tx.WithContext(ctx).Model(&OrderEntity{}).
				Select(orderBasicColumns).
				Where("project_id = ? AND id IN ?", projectID, clean[start:end]).
				Find(&chunk).Error; qerr != nil {
				return qerr
			}
			out = append(out, chunk...)
		}
		return nil
	})
	return out, err
}

// ListAllBasic 按范围与安全上限读取轻量订单基础行（供导出与汇总复用）。
func (m *OrderModel) ListAllBasic(ctx context.Context, projectID string, status string, statuses []string, from, to *time.Time, limit int) ([]*OrderEntity, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if limit <= 0 {
		limit = orderBasicDefaultCap
	}
	if limit > orderBasicMaxLimitCap {
		limit = orderBasicMaxLimitCap
	}
	var out []*OrderEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&OrderEntity{}).
			Select(orderBasicColumns).
			Where("project_id = ?", projectID)
		if len(statuses) > 0 {
			q = q.Where("status IN ?", statuses)
		} else if st := strings.TrimSpace(status); st != "" {
			q = q.Where("status = ?", st)
		}
		if from != nil {
			q = q.Where("create_time >= ?", *from)
		}
		if to != nil {
			q = q.Where("create_time <= ?", *to)
		}
		return q.Order("id DESC").Limit(limit).Find(&out).Error
	})
	return out, err
}

func normalizeUintIDs(ids []uint64) []uint64 {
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
