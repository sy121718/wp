package knowledgemodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// Document 是知识库文档。
type Document struct {
	ID          string     `gorm:"column:id;primaryKey"`
	ProjectID   string     `gorm:"column:project_id"`
	DocKey      string     `gorm:"column:doc_key"`
	DocType     string     `gorm:"column:doc_type"`
	Title       string     `gorm:"column:title"`
	SourceURI   string     `gorm:"column:source_uri"`
	License     string     `gorm:"column:license"`
	Visibility  string     `gorm:"column:visibility"`
	OwnerModule string     `gorm:"column:owner_module"`
	DeletedAt   *time.Time `gorm:"column:deleted_at"`
	CreateTime  time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime  time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (Document) TableName() string { return "kb_documents" }

// Version 是文档版本。
type Version struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ProjectID     string    `gorm:"column:project_id"`
	DocumentID    string    `gorm:"column:document_id"`
	VersionNo     int       `gorm:"column:version_no"`
	Content       string    `gorm:"column:content"`
	ContentSHA256 string    `gorm:"column:content_sha256"`
	SourceURI     string    `gorm:"column:source_uri"`
	ObservedAt    time.Time `gorm:"column:observed_at"`
	IsCurrent     bool      `gorm:"column:is_current"`
	CreateTime    time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (Version) TableName() string { return "kb_document_versions" }

// Chunk 是文档分块。
type Chunk struct {
	ID                string    `gorm:"column:id;primaryKey"`
	ProjectID         string    `gorm:"column:project_id"`
	DocumentID        string    `gorm:"column:document_id"`
	DocumentVersionID string    `gorm:"column:document_version_id"`
	ChunkNo           int       `gorm:"column:chunk_no"`
	Content           string    `gorm:"column:content"`
	StartOffset       int       `gorm:"column:start_offset"`
	EndOffset         int       `gorm:"column:end_offset"`
	CreateTime        time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (Chunk) TableName() string { return "kb_chunks" }

// DocumentRow 是文档列表聚合行。
type DocumentRow struct {
	ID         string    `gorm:"column:id"`
	DocKey     string    `gorm:"column:doc_key"`
	Title      string    `gorm:"column:title"`
	DocType    string    `gorm:"column:doc_type"`
	SourceURI  string    `gorm:"column:source_uri"`
	VersionNo  int       `gorm:"column:version_no"`
	ChunkCount int       `gorm:"column:chunk_count"`
	UpdateTime time.Time `gorm:"column:update_time"`
}

// SearchHit 是检索命中的分块与版本事实。
type SearchHit struct {
	DocumentID        string
	DocKey            string
	Title             string
	DocumentVersionID string
	VersionNo         int
	ChunkID           string
	ChunkNo           int
	Content           string
	StartOffset       int
	EndOffset         int
}

// Model 是本模块表访问单元。
type Model struct{ db *gorm.DB }

// New 构造 model。
func New(db *gorm.DB) *Model { return &Model{db: db} }

// ListDocuments 返回当前工程的文档与 current 版本分块数。
func (m *Model) ListDocuments(ctx context.Context, projectID string, limit int) ([]DocumentRow, error) {
	var docs []Document
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND deleted_at IS NULL", projectID).
			Order("update_time DESC, id DESC").Limit(limit).Find(&docs).Error
	})
	if err != nil {
		return nil, err
	}
	rows := make([]DocumentRow, 0, len(docs))
	for i := range docs {
		var version Version
		verr := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
			return tx.Where("project_id = ? AND document_id = ? AND is_current", projectID, docs[i].ID).First(&version).Error
		})
		if verr != nil && !errors.Is(verr, gorm.ErrRecordNotFound) {
			return nil, verr
		}
		var chunkCount int64
		if version.ID != "" {
			if cerr := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
				return tx.Model(&Chunk{}).Where("project_id = ? AND document_version_id = ?", projectID, version.ID).
					Count(&chunkCount).Error
			}); cerr != nil {
				return nil, cerr
			}
		}
		rows = append(rows, DocumentRow{
			ID: docs[i].ID, DocKey: docs[i].DocKey, Title: docs[i].Title, DocType: docs[i].DocType,
			SourceURI: docs[i].SourceURI, VersionNo: version.VersionNo, ChunkCount: int(chunkCount),
			UpdateTime: docs[i].UpdateTime,
		})
	}
	return rows, nil
}

// DocumentByKey 读取文档（包含软删除行，供重新导入时恢复）。
func (m *Model) DocumentByKey(ctx context.Context, projectID, docKey string) (*Document, error) {
	var doc Document
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND doc_key = ?", projectID, docKey).First(&doc).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// CurrentVersion 读取文档当前版本。
func (m *Model) CurrentVersion(ctx context.Context, projectID, documentID string) (*Version, error) {
	var version Version
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND document_id = ? AND is_current", projectID, documentID).First(&version).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &version, nil
}

// SaveVersion 在工程事务内恢复/更新文档、追加版本并写分块。
func (m *Model) SaveVersion(ctx context.Context, projectID string, doc *Document, version *Version, chunks []Chunk) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var existing Document
		err := tx.Where("project_id = ? AND doc_key = ?", projectID, doc.DocKey).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(doc).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			doc.ID = existing.ID
			update := map[string]any{
				"title": doc.Title, "doc_type": doc.DocType, "source_uri": doc.SourceURI,
				"deleted_at": nil, "update_time": time.Now(),
			}
			if err := tx.Model(&Document{}).Where("project_id = ? AND id = ?", projectID, doc.ID).
				Updates(update).Error; err != nil {
				return err
			}
		}

		var maxVersion int
		if err := tx.Model(&Version{}).
			Where("project_id = ? AND document_id = ?", projectID, doc.ID).
			Select("COALESCE(MAX(version_no), 0)").Scan(&maxVersion).Error; err != nil {
			return err
		}
		if err := tx.Model(&Version{}).
			Where("project_id = ? AND document_id = ? AND is_current", projectID, doc.ID).
			Update("is_current", false).Error; err != nil {
			return err
		}
		version.ProjectID = projectID
		version.DocumentID = doc.ID
		version.VersionNo = maxVersion + 1
		version.IsCurrent = true
		if err := tx.Create(version).Error; err != nil {
			return err
		}
		for i := range chunks {
			chunks[i].ProjectID = projectID
			chunks[i].DocumentID = doc.ID
			chunks[i].DocumentVersionID = version.ID
		}
		if len(chunks) > 0 {
			return tx.CreateInBatches(chunks, 200).Error
		}
		return nil
	})
}

// SoftDelete 软删除文档；检索 join 条件立即排除。
func (m *Model) SoftDelete(ctx context.Context, projectID, documentID string) (bool, error) {
	var affected int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		result := tx.Model(&Document{}).
			Where("project_id = ? AND id = ? AND deleted_at IS NULL", projectID, documentID).
			Updates(map[string]any{"deleted_at": time.Now(), "update_time": time.Now()})
		affected = result.RowsAffected
		return result.Error
	})
	return affected > 0, err
}

// SearchChunks 用 tsv + pg_trgm 检索 current 版本分块。
func (m *Model) SearchChunks(ctx context.Context, projectID, query string, limit int) ([]SearchHit, error) {
	pattern := "%" + escapeLike(query) + "%"
	var rows []SearchHit
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table("kb_chunks AS c").
			Select(`d.id AS document_id, d.doc_key, d.title,
				v.id AS document_version_id, v.version_no,
				c.id AS chunk_id, c.chunk_no, c.content,
				c.start_offset, c.end_offset`).
			Joins("JOIN kb_document_versions v ON v.project_id = c.project_id AND v.id = c.document_version_id AND v.is_current").
			Joins("JOIN kb_documents d ON d.project_id = c.project_id AND d.id = c.document_id AND d.deleted_at IS NULL").
			Where("c.project_id = ?", projectID).
			Where("(c.content ILIKE ? ESCAPE '\\' OR c.tsv @@ websearch_to_tsquery('simple', ?))", pattern, query).
			Order("v.version_no DESC, c.chunk_no ASC").
			Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "%", `\%`)
	value = strings.ReplaceAll(value, "_", `\_`)
	return value
}
