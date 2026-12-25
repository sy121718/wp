package mediamodel

import (
	"context"
	json "go_wp/pkg/jsonx"
	"strings"

	"gorm.io/gorm"
)

type AttachmentRef struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

type extraRefs struct {
	Refs []AttachmentRef `json:"refs"`
}

func refMatchJSON(kind string, refID string) (string, error) {
	payload, err := json.Marshal(map[string]any{
		"refs": []AttachmentRef{{Kind: kind, ID: refID}},
	})
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func (m *AttachmentModel) ListRefs(ctx context.Context, id uint64) ([]AttachmentRef, error) {
	var raw *string
	if err := m.attrDB(ctx).Select("extra_info::text").Where("id = ?", id).Scan(&raw).Error; err != nil {
		return nil, err
	}
	return parseExtraRefs(raw), nil
}

func (m *AttachmentModel) ListRefsTx(ctx context.Context, tx *gorm.DB, id uint64) ([]AttachmentRef, error) {
	var raw *string
	if err := tx.WithContext(ctx).Model(&AttachmentEntity{}).Select("extra_info::text").Where("id = ?", id).Scan(&raw).Error; err != nil {
		return nil, err
	}
	return parseExtraRefs(raw), nil
}

func parseExtraRefs(raw *string) []AttachmentRef {
	if raw == nil || *raw == "" {
		return nil
	}
	var parsed extraRefs
	if err := json.Unmarshal([]byte(*raw), &parsed); err != nil {
		return nil
	}
	return parsed.Refs
}

func (m *AttachmentModel) AddRef(ctx context.Context, id uint64, ref AttachmentRef) (bool, error) {
	match, err := refMatchJSON(ref.Kind, ref.ID)
	if err != nil {
		return false, err
	}
	payload, err := json.Marshal(ref)
	if err != nil {
		return false, err
	}

	const setRefs = `jsonb_set(
        CASE WHEN jsonb_typeof(extra_info) = 'object' THEN extra_info ELSE '{}'::jsonb END, '{refs}',
        coalesce(
            CASE WHEN jsonb_typeof(CASE WHEN jsonb_typeof(extra_info) = 'object' THEN extra_info ELSE '{}'::jsonb END -> 'refs') = 'array'
                 THEN (CASE WHEN jsonb_typeof(extra_info) = 'object' THEN extra_info ELSE '{}'::jsonb END) -> 'refs' END,
            '[]'::jsonb
        ) || ?::jsonb, true)`
	res := m.attrDB(ctx).
		Where("id = ? AND (extra_info IS NULL OR NOT (extra_info @> ?::jsonb))", id, match).
		Update("extra_info", gorm.Expr(setRefs, string(payload)))
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (m *AttachmentModel) RemoveRef(ctx context.Context, id uint64, kind string, refID string) (bool, error) {
	match, err := refMatchJSON(kind, refID)
	if err != nil {
		return false, err
	}
	const dropRef = `jsonb_set(extra_info, '{refs}', coalesce(
        (SELECT jsonb_agg(e) FROM jsonb_array_elements(extra_info -> 'refs') AS e
          WHERE NOT (e ->> 'kind' = ? AND e ->> 'id' = ?)), '[]'::jsonb), true)`
	res := m.attrDB(ctx).
		Where("id = ? AND extra_info @> ?::jsonb", id, match).
		Update("extra_info", gorm.Expr(dropRef, kind, refID))
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (m *AttachmentModel) ListIDsByRef(ctx context.Context, kind string, refID string) ([]uint64, error) {
	match, err := refMatchJSON(kind, refID)
	if err != nil {
		return nil, err
	}
	var ids []uint64
	if err := m.attrDB(ctx).
		Where("extra_info @> ?::jsonb", match).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// RemoveRefBatch 在一条 SQL 内批量移除指定 kind 下多个 refID 的附件引用（消除批量删页 N+1）。
func (m *AttachmentModel) RemoveRefBatch(ctx context.Context, kind string, refIDs []string) error {
	clean := make([]string, 0, len(refIDs))
	seen := make(map[string]struct{}, len(refIDs))
	for _, id := range refIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if strings.TrimSpace(kind) == "" || len(clean) == 0 {
		return nil
	}
	marks := make([]string, 0, len(clean))
	args := make([]any, 0, len(clean))
	for _, rid := range clean {
		match, err := refMatchJSON(kind, rid)
		if err != nil {
			return err
		}
		marks = append(marks, "?::jsonb")
		args = append(args, match)
	}
	dropRef := `jsonb_set(extra_info, '{refs}', coalesce(
        (SELECT jsonb_agg(e) FROM jsonb_array_elements(extra_info -> 'refs') AS e
          WHERE NOT (e ->> 'kind' = ? AND e ->> 'id' IN ?)), '[]'::jsonb), true)`
	whereArgs := append([]any{kind, clean}, args...)
	return m.attrDB(ctx).
		Where("extra_info @> ANY(ARRAY["+strings.Join(marks, ", ")+"])", whereArgs[2:]...).
		Update("extra_info", gorm.Expr(dropRef, kind, clean)).Error
}

// AddRefBatch 在一条 SQL 内给多个附件追加同一条引用（跳过已有该引用的行）。
func (m *AttachmentModel) AddRefBatch(ctx context.Context, ids []uint64, ref AttachmentRef) (int64, error) {
	clean := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return 0, nil
	}
	match, err := refMatchJSON(ref.Kind, ref.ID)
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(ref)
	if err != nil {
		return 0, err
	}
	const setRefs = `jsonb_set(
        CASE WHEN jsonb_typeof(extra_info) = 'object' THEN extra_info ELSE '{}'::jsonb END, '{refs}',
        coalesce(
            CASE WHEN jsonb_typeof(CASE WHEN jsonb_typeof(extra_info) = 'object' THEN extra_info ELSE '{}'::jsonb END -> 'refs') = 'array'
                 THEN (CASE WHEN jsonb_typeof(extra_info) = 'object' THEN extra_info ELSE '{}'::jsonb END) -> 'refs' END,
            '[]'::jsonb
        ) || ?::jsonb, true)`
	res := m.attrDB(ctx).
		Where("id IN ? AND status = ? AND (extra_info IS NULL OR NOT (extra_info @> ?::jsonb))", clean, AttachmentStatusEnabled, match).
		Update("extra_info", gorm.Expr(setRefs, string(payload)))
	return res.RowsAffected, res.Error
}

// RemoveRefFromAttachments 在一条 SQL 内从多个附件移除同一条引用。
func (m *AttachmentModel) RemoveRefFromAttachments(ctx context.Context, ids []uint64, kind, refID string) (int64, error) {
	clean := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return 0, nil
	}
	match, err := refMatchJSON(kind, refID)
	if err != nil {
		return 0, err
	}
	const dropRef = `jsonb_set(extra_info, '{refs}', coalesce(
        (SELECT jsonb_agg(e) FROM jsonb_array_elements(extra_info -> 'refs') AS e
          WHERE NOT (e ->> 'kind' = ? AND e ->> 'id' = ?)), '[]'::jsonb), true)`
	res := m.attrDB(ctx).
		Where("id IN ? AND extra_info @> ?::jsonb", clean, match).
		Update("extra_info", gorm.Expr(dropRef, kind, refID))
	return res.RowsAffected, res.Error
}
