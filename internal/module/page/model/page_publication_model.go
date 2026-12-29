package pagemodel

import (
	"context"
	"strings"
	"time"

	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
)

const (
	tableNamePagePublications = "page_publications"
	slotLive                  = "live"
	slotStaged                = "staged"
)

// PublicationEntity 只映射线上记录，暂存行的路径和发布时间必须为 NULL。
type PublicationEntity struct {
	PageID       string    `gorm:"column:page_id;primaryKey"`
	Lang         string    `gorm:"column:lang;primaryKey"`
	Slot         string    `gorm:"column:slot;primaryKey"`
	ActivePath   string    `gorm:"column:active_path"`
	ArtifactID   *string   `gorm:"column:artifact_id"`
	ArtifactHash string    `gorm:"column:artifact_hash;not null"`
	PublishedAt  time.Time `gorm:"column:published_at"`
	UpdatedAt    time.Time `gorm:"column:update_time;not null"`

	ReceiptID    *int64 `gorm:"column:receipt_id"`
	InputVersion int64  `gorm:"column:input_version"`
}

func (PublicationEntity) TableName() string { return tableNamePagePublications }

type PublicationRecord struct {
	PageID       string
	Lang         string
	ActivePath   string
	ArtifactID   string
	ArtifactHash string
	PublishedAt  time.Time

	ReceiptID int64

	InputVersion int64
}

func (r PublicationRecord) receiptIDColumn() *int64 {
	if r.ReceiptID <= 0 {
		return nil
	}
	id := r.ReceiptID
	return &id
}

func (m *Model) ListStalePageIDs(ctx context.Context, projectID string) (ids []string, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	var rows []artifactIDRow
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PageEntity{}).
			Select("id::text AS id").
			Where("project_id = ? AND deleted_at IS NULL AND stale = true", projectID).
			Order("update_time ASC, id ASC").
			Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	return utils.MergeTrimmed("", artifactIDsOf(rows)), nil
}

func livePublications(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.WithContext(ctx).Model(&PublicationEntity{}).Where("slot = ?", slotLive)
}

func (m *Model) GetPublication(ctx context.Context, pageID, lang string) (e *PublicationEntity, err error) {
	e = &PublicationEntity{}
	if err = livePublications(ctx, m.db).Where("page_id = ? AND lang = ?", pageID, lang).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) ListPublicationsByPages(ctx context.Context, pageIDs []string, lang string) (list []PublicationEntity, err error) {
	if len(pageIDs) == 0 {
		return nil, nil
	}
	q := livePublications(ctx, m.db).Where("page_id IN ?", pageIDs)
	if lang != "" {
		q = q.Where("lang = ?", lang)
	}
	err = q.Find(&list).Error
	return list, err
}

// ListPublicationsByPagesLangs 批量查询一组页面在多个语种下的已发布行。
func (m *Model) ListPublicationsByPagesLangs(ctx context.Context, pageIDs, langs []string) ([]PublicationEntity, error) {
	return m.ListPublicationsByPagesLangsTx(ctx, m.db, pageIDs, langs)
}

func (m *Model) ListPublicationsByPagesLangsTx(ctx context.Context, tx *gorm.DB, pageIDs, langs []string) (list []PublicationEntity, err error) {
	if len(pageIDs) == 0 || len(langs) == 0 {
		return nil, nil
	}
	err = livePublications(ctx, tx).Where("page_id IN ? AND lang IN ?", pageIDs, langs).Find(&list).Error
	return list, err
}

func (m *Model) ListPublications(ctx context.Context, pageID string) (list []PublicationEntity, err error) {
	err = livePublications(ctx, m.db).Where("page_id = ?", pageID).Order("lang ASC").Find(&list).Error
	return list, err
}

func (m *Model) ListPublicationsInProject(ctx context.Context, projectID, pageID string) (list []PublicationEntity, err error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, ErrProjectRequired
	}
	if strings.TrimSpace(pageID) == "" {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return livePublications(ctx, tx).Where("page_id = ?", pageID).
			Order("lang ASC").Find(&list).Error
	})
	return list, err
}

// StagingEntity 只映射暂存记录，写入时不携带线上字段。
type StagingEntity struct {
	PageID       string    `gorm:"column:page_id;primaryKey"`
	Lang         string    `gorm:"column:lang;primaryKey"`
	Slot         string    `gorm:"column:slot;primaryKey"`
	ArtifactID   string    `gorm:"column:artifact_id;not null"`
	ArtifactHash string    `gorm:"column:artifact_hash;not null"`
	DraftVersion int64     `gorm:"column:draft_version;not null"`
	UpdatedAt    time.Time `gorm:"column:update_time;not null"`
}

func (StagingEntity) TableName() string { return tableNamePagePublications }

func (m *Model) GetStaging(ctx context.Context, pageID, lang string) (e *StagingEntity, err error) {
	e = &StagingEntity{}
	if err = m.db.WithContext(ctx).Model(&StagingEntity{}).Where("slot = ?", slotStaged).
		Where("page_id = ? AND lang = ?", pageID, lang).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) DeletePublicationsByLang(ctx context.Context, pageID, lang string) (err error) {
	return livePublications(ctx, m.db).Where("page_id = ? AND lang = ?", pageID, lang).Delete(&PublicationEntity{}).Error
}

// ListCurrentArtifactIDs 同时保留所有语种的线上与暂存产物。
func (m *Model) ListCurrentArtifactIDs(ctx context.Context) (ids []string, err error) {
	var pubs []artifactIDRow
	if err = m.db.WithContext(ctx).Table(tableNamePagePublications).
		Select("artifact_id::text AS id").
		Where("artifact_id IS NOT NULL").
		Find(&pubs).Error; err != nil {
		return nil, err
	}
	return utils.MergeTrimmed("", artifactIDsOf(pubs)), nil
}

func (m *Model) ListProtectedArtifactIDs(ctx context.Context, projectIDs []string) (ids []string, err error) {
	var allRows [][]artifactIDRow
	for _, pid := range projectIDs {
		var active, staged []artifactIDRow
		if rerr := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
			if aerr := tx.WithContext(ctx).Model(&PageEntity{}).
				Select("active_artifact_id::text AS id").
				Where("deleted_at IS NULL AND active_artifact_id IS NOT NULL").
				Find(&active).Error; aerr != nil {
				return aerr
			}
			return tx.WithContext(ctx).Model(&PageEntity{}).
				Select("staged_artifact_id::text AS id").
				Where("deleted_at IS NULL AND staged_artifact_id IS NOT NULL").
				Find(&staged).Error
		}); rerr != nil {
			return nil, rerr
		}
		allRows = append(allRows, active, staged)
	}
	current, err := m.ListCurrentArtifactIDs(ctx)
	if err != nil {
		return nil, err
	}
	return utils.MergeTrimmed("", append(artifactIDsOf(allRows...), current...)), nil
}

type artifactIDRow struct {
	ID *string `gorm:"column:id"`
}

func artifactIDsOf(lists ...[]artifactIDRow) []string {
	out := make([]string, 0)
	for _, list := range lists {
		for _, r := range list {
			if r.ID != nil && *r.ID != "" {
				out = append(out, *r.ID)
			}
		}
	}
	return out
}
