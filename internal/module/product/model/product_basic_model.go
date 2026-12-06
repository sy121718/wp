package productmodel

import (
	"context"
	"slices"
	"strings"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

const basicBatchChunkSize = 500

const productBasicColumns = "id, project_id, name, slug, sku_code, status, default_image, default_price, default_compare_price, product_type"

const variantBasicColumns = "id, product_id, sku_code, price, compare_price, image, enabled, sort"

// CreateTx 在调用方事务内写入单条商品。
func (m *Model) CreateTx(ctx context.Context, tx *gorm.DB, e *ProductEntity) error {
	return tx.WithContext(ctx).Model(&ProductEntity{}).Create(e).Error
}

// CreateBatchTx 在调用方事务内分批写入多条商品。
func (m *Model) CreateBatchTx(ctx context.Context, tx *gorm.DB, rows []*ProductEntity) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Model(&ProductEntity{}).CreateInBatches(rows, 100).Error
}

// PatchTx 在调用方事务内按白名单 map 增量更新单条商品，避免 Go 零值误覆盖。
func (m *Model) PatchTx(ctx context.Context, tx *gorm.DB, projectID, id string, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Model(&ProductEntity{}).
		Where("id = ? AND project_id = ?", id, projectID).
		Updates(updates).Error
}

// ReplaceTx 在调用方事务内全量覆盖单条商品主行。
func (m *Model) ReplaceTx(ctx context.Context, tx *gorm.DB, e *ProductEntity) error {
	return m.UpdateTx(ctx, tx, e)
}

// UpdateBatchTx 在调用方事务内对有序 ID 批次执行统一字段更新（先排序防锁序反转）。
func (m *Model) UpdateBatchTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string, updates map[string]any) (int64, error) {
	clean := normalizeBatchStrings(ids)
	if len(clean) == 0 || len(updates) == 0 {
		return 0, nil
	}
	slices.Sort(clean)
	res := tx.WithContext(ctx).Model(&ProductEntity{}).
		Where("project_id = ? AND id IN ?", projectID, clean).
		Updates(updates)
	return res.RowsAffected, res.Error
}

// DeleteBatchTx 在调用方事务内按有序 ID 批次删除商品（先排序防死锁）。
func (m *Model) DeleteBatchTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (int64, error) {
	clean := normalizeBatchStrings(ids)
	if len(clean) == 0 {
		return 0, nil
	}
	slices.Sort(clean)
	res := tx.WithContext(ctx).Model(&ProductEntity{}).
		Where("project_id = ? AND id IN ?", projectID, clean).
		Delete(&ProductEntity{})
	return res.RowsAffected, res.Error
}

// GetBasic 查询单个商品的轻量基础字段。
func (m *Model) GetBasic(ctx context.Context, projectID, id string) (*ProductEntity, error) {
	rows, err := m.ListBasicByIDs(ctx, projectID, []string{id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return rows[0], nil
}

// ListBasicByIDs 批量读取轻量商品基础行：空切片早退 + 去重 + 500 条分片。
func (m *Model) ListBasicByIDs(ctx context.Context, projectID string, ids []string) ([]*ProductEntity, error) {
	clean := normalizeBatchStrings(ids)
	if len(clean) == 0 {
		return nil, nil
	}
	out := make([]*ProductEntity, 0, len(clean))
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for start := 0; start < len(clean); start += basicBatchChunkSize {
			end := start + basicBatchChunkSize
			if end > len(clean) {
				end = len(clean)
			}
			var chunk []*ProductEntity
			if qerr := tx.WithContext(ctx).Model(&ProductEntity{}).
				Select(productBasicColumns).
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

// ListBasicBySKUs 按商品/变体 SKU 一次查齐命中商品的轻量基础行：空切片早退 + 去重 + 500 条分片。
func (m *Model) ListBasicBySKUs(ctx context.Context, projectID string, skus []string) ([]*ProductEntity, map[string]string, error) {
	clean := normalizeBatchStrings(skus)
	if len(clean) == 0 {
		return nil, map[string]string{}, nil
	}
	productIDSet := make(map[string]struct{}, len(clean))
	skuToProductID := make(map[string]string, len(clean))
	direct := make([]*ProductEntity, 0, len(clean))
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for start := 0; start < len(clean); start += basicBatchChunkSize {
			end := start + basicBatchChunkSize
			if end > len(clean) {
				end = len(clean)
			}
			chunk := clean[start:end]
			var rows []*ProductEntity
			if qerr := tx.WithContext(ctx).Model(&ProductEntity{}).
				Select(productBasicColumns).
				Where("project_id = ? AND sku_code IN ?", projectID, chunk).
				Find(&rows).Error; qerr != nil {
				return qerr
			}
			for _, p := range rows {
				if _, ok := productIDSet[p.ID]; !ok {
					productIDSet[p.ID] = struct{}{}
					direct = append(direct, p)
				}
				if p.SKUCode != "" {
					skuToProductID[p.SKUCode] = p.ID
				}
			}

			type vHit struct {
				ProductID string `gorm:"column:product_id"`
				SKUCode   string `gorm:"column:sku_code"`
			}
			var vHits []vHit
			if verr := tx.WithContext(ctx).
				Table("product_variants AS v").
				Select("v.product_id, v.sku_code").
				Joins("JOIN products AS p ON p.id = v.product_id").
				Where("p.project_id = ? AND v.sku_code IN ?", projectID, chunk).
				Scan(&vHits).Error; verr != nil {
				return verr
			}
			for _, h := range vHits {
				if h.SKUCode != "" {
					skuToProductID[h.SKUCode] = h.ProductID
				}
				productIDSet[h.ProductID] = struct{}{}
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	missingIDs := make([]string, 0, len(productIDSet))
	directSet := make(map[string]struct{}, len(direct))
	for _, p := range direct {
		directSet[p.ID] = struct{}{}
	}
	for pid := range productIDSet {
		if _, ok := directSet[pid]; !ok {
			missingIDs = append(missingIDs, pid)
		}
	}
	if len(missingIDs) > 0 {
		extra, lerr := m.ListBasicByIDs(ctx, projectID, missingIDs)
		if lerr != nil {
			return nil, nil, lerr
		}
		direct = append(direct, extra...)
	}
	return direct, skuToProductID, nil
}

// ListAllBasic 读取当前工程全部商品的轻量基础投影，供前端下拉、体检与静态清单使用。
func (m *Model) ListAllBasic(ctx context.Context, projectID string) ([]*ProductEntity, error) {
	var list []*ProductEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ProductEntity{}).
			Select(productBasicColumns).
			Where("project_id = ?", projectID).
			Order("sort ASC, create_time DESC, id ASC").
			Find(&list).Error
	})
	return list, err
}

// ListVariantBasicByProducts 批量读取一组商品的轻量变体基础列（500 条分片）。
func (m *Model) ListVariantBasicByProducts(ctx context.Context, productIDs []string) ([]*VariantEntity, error) {
	clean := normalizeBatchStrings(productIDs)
	if len(clean) == 0 {
		return nil, nil
	}
	out := make([]*VariantEntity, 0, len(clean))
	for start := 0; start < len(clean); start += basicBatchChunkSize {
		end := start + basicBatchChunkSize
		if end > len(clean) {
			end = len(clean)
		}
		var chunk []*VariantEntity
		if err := m.VariantDB(ctx).Select(variantBasicColumns).
			Where("product_id IN ?", clean[start:end]).
			Order("sort ASC, id ASC").
			Find(&chunk).Error; err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func normalizeBatchStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// touchUpdatedAtPatch 生成带时间戳的增量更新映射，供统一调用。
func touchUpdatedAtPatch(now time.Time) map[string]any {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return map[string]any{"update_time": now}
}
