package editlog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
)

// AppendTx 在调用方已限定工程的实体模型上追加。统计和明细都以锁内的当前值为准，
// 不回写客户端的 meta/item，不触碰版本号或更新时间。批量操作一次写完。
func AppendTx(ctx context.Context, tx *gorm.DB, projectID string, entries map[string]Entry) error {
	if len(entries) == 0 {
		return nil
	}
	ids := make([]string, 0, len(entries))
	for id, e := range entries {
		if id == "" || len(e.Fields) == 0 || e.Kind == "" || e.CreatedAt.IsZero() {
			return errors.New("变更记录缺少字段或身份信息")
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	raw, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	// 同一条 UPDATE 在竞争写时会重新计算右侧表达式。创建只留下初始摘要。
	const metaExpr = `meta || (
 SELECT jsonb_build_object(
 'edit_count', COALESCE((meta->>'edit_count')::bigint, 0) + (e->>'kind' <> 'create')::int,
 'last_editor', e->'operator_name', 'last_operator_id', e->'operator_id',
 'last_source', e->'source', 'last_edited_at', e->'created_at',
 'operator_edits', COALESCE(meta->'operator_edits','{}'::jsonb) ||
 CASE WHEN e->>'kind' <> 'create' AND (e->>'operator_id')::bigint > 0
 THEN jsonb_build_object(e->>'operator_id', COALESCE((meta->'operator_edits'->>(e->>'operator_id'))::bigint, 0)+1)
 ELSE '{}'::jsonb END)
 FROM (SELECT ?::jsonb -> id::text AS e) entry
 )`
	const itemExpr = `jsonb_set(item,'{history}',COALESCE(item->'history','[]'::jsonb) || jsonb_build_array(?::jsonb -> id::text))`
	result := tx.WithContext(ctx).Where("project_id = ? AND id IN ?", projectID, ids).
		UpdateColumns(map[string]any{"meta": gorm.Expr(metaExpr, string(raw)), "item": gorm.Expr(itemExpr, string(raw))})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != int64(len(ids)) {
		return fmt.Errorf("追加变更摘要命中 %d/%d 行: %w", result.RowsAffected, len(ids), gorm.ErrRecordNotFound)
	}
	return nil
}

// Load 使用同一工程和实体条件取两次投影。历史只在尾部追加，第一页查询的长度
// 决定本次切片上界，后续追加不会把本次读取的记录挤到下一页。
func Load(ctx context.Context, tx *gorm.DB, projectID, id string, page int, withRevision bool) (*History, error) {
	var facts struct {
		Revision   int64
		UpdateTime time.Time
		Total      int64
		Records    int64
		Counts     json.RawMessage
	}
	projection := `update_time, COALESCE((meta->>'edit_count')::bigint,0) AS total, COALESCE(meta->'operator_edits','{}'::jsonb) AS counts, COALESCE(jsonb_array_length(item->'history'),0) AS records`
	if withRevision {
		projection += ", revision"
	}
	query := tx.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Session(&gorm.Session{})
	if err := query.Select(projection).Take(&facts).Error; err != nil {
		return nil, err
	}
	pg := pagination.NewPage(facts.Records, page, 5)
	result := &History{ProjectID: projectID, ID: id, Revision: facts.Revision, UpdatedAt: facts.UpdateTime, Total: facts.Total, Pagination: pg}
	if facts.Records == 0 {
		return result, nil
	}
	var counts map[string]int64
	if err := json.Unmarshal(facts.Counts, &counts); err != nil {
		return nil, err
	}
	var batch struct{ Entries json.RawMessage }
	const window = `jsonb_path_query_array(item, '$.history[$lo to $hi]', jsonb_build_object('lo',?::bigint,'hi',?::bigint)) AS entries`
	if err := query.Select(window, facts.Records-int64(pg.End), facts.Records-int64(pg.Start)).Take(&batch).Error; err != nil {
		return nil, err
	}
	if err := json.Unmarshal(batch.Entries, &result.Rows); err != nil {
		return nil, err
	}
	slices.Reverse(result.Rows)
	for i := range result.Rows {
		e := &result.Rows[i]
		if e.OperatorID > 0 {
			e.OperatorEdits = counts[strconv.FormatInt(e.OperatorID, 10)]
		}
	}
	return result, nil
}
