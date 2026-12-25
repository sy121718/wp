package l10nmodel

import (
	"context"

	"gorm.io/gorm"

	"go_wp/pkg/database"
	"go_wp/pkg/l10n"
)

// sourceHit 是一次按原文哈希命中的已审译文。
type sourceHit struct {
	ApprovedSourceHash string `gorm:"column:approved_source_hash"`
	ApprovedText       string `gorm:"column:approved_text"`
}

// TranslateByHashTx 按「主语言原文哈希 + 字段名」取已生效译文。
//
// 槽位按字段名寻址：字段 path 相等或以 "/<field>" 结尾都算命中
// （seo/title 与 title 都回答「标题」这个字段）。同一哈希多行时取最近审核的那条。
// 只读 approved 侧；草稿不参与构建。
func (m *Model) TranslateByHashTx(ctx context.Context, tx *gorm.DB, projectID, lang, field string, hashes []string) (map[string]string, error) {
	out := map[string]string{}
	if len(hashes) == 0 {
		return out, nil
	}
	var hits []sourceHit
	err := tx.WithContext(ctx).Table(l10n.TableNameSysLocalization).
		Select("approved_source_hash, approved_text").
		Where("project_id = ? AND lang = ? AND approved_text IS NOT NULL", projectID, lang).
		Where("approved_source_hash IN ?", hashes).
		Where("(slot_path = ? OR slot_path LIKE ? ESCAPE '\\')", field, "%/"+database.EscapeLikePattern(field)).
		Order("approved_at DESC NULLS LAST").
		Find(&hits).Error
	if err != nil {
		return nil, err
	}
	for _, h := range hits {
		if _, ok := out[h.ApprovedSourceHash]; ok {
			continue
		}
		out[h.ApprovedSourceHash] = h.ApprovedText
	}
	return out, nil
}
