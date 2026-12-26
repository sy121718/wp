package knowledgemodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/database"
	"go_wp/pkg/rls"
)

// Document 是知识库文档（SiteID 为空表示工程共享，非空表示仅该站点可见，S04）。
type Document struct {
	ID          string     `gorm:"column:id;primaryKey"`
	ProjectID   string     `gorm:"column:project_id"`
	SiteID      *string    `gorm:"column:site_id"`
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
	SiteID            *string
	DocKey            string
	Title             string
	DocType           string
	DocumentVersionID string
	VersionNo         int
	ObservedAt        time.Time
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
	if err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND deleted_at IS NULL", projectID).
			Order("update_time DESC, id DESC").Limit(limit).Find(&docs).Error
	}); err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return []DocumentRow{}, nil
	}
	docIDs := make([]string, 0, len(docs))
	for i := range docs {
		docIDs = append(docIDs, docs[i].ID)
	}
	var versions []Version
	if err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND document_id IN ? AND is_current", projectID, docIDs).
			Find(&versions).Error
	}); err != nil {
		return nil, err
	}
	versionByDoc := make(map[string]Version, len(versions))
	versionIDs := make([]string, 0, len(versions))
	for i := range versions {
		versionByDoc[versions[i].DocumentID] = versions[i]
		versionIDs = append(versionIDs, versions[i].ID)
	}
	chunkByVersion := make(map[string]int64, len(versionIDs))
	if len(versionIDs) > 0 {
		type chunkRow struct {
			DocumentVersionID string `gorm:"column:document_version_id"`
			N                 int64  `gorm:"column:n"`
		}
		var counts []chunkRow
		if err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
			return tx.Model(&Chunk{}).
				Select("document_version_id, COUNT(*) AS n").
				Where("project_id = ? AND document_version_id IN ?", projectID, versionIDs).
				Group("document_version_id").Scan(&counts).Error
		}); err != nil {
			return nil, err
		}
		for _, c := range counts {
			chunkByVersion[c.DocumentVersionID] = c.N
		}
	}
	rows := make([]DocumentRow, 0, len(docs))
	for i := range docs {
		version := versionByDoc[docs[i].ID]
		rows = append(rows, DocumentRow{
			ID: docs[i].ID, DocKey: docs[i].DocKey, Title: docs[i].Title, DocType: docs[i].DocType,
			SourceURI: docs[i].SourceURI, VersionNo: version.VersionNo,
			ChunkCount: int(chunkByVersion[version.ID]), UpdateTime: docs[i].UpdateTime,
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

// SaveVersion 在工程事务内串行化恢复/更新文档、追加版本并写分块。
func (m *Model) SaveVersion(ctx context.Context, projectID string, doc *Document, version *Version, chunks []Chunk) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		// 按 (project_id, doc_key) 事务级咨询锁串行化创建与版本追加，避免并发 23505 冲突。
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "kb:doc:"+projectID+":"+doc.DocKey).Error; err != nil {
			return err
		}
		var existing Document
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND doc_key = ?", projectID, doc.DocKey).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(doc).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			doc.ID = existing.ID
			// 锁内复核当前版本内容哈希：并发重复导入相同内容时直接幂等跳过，不追加重复版本。
			if existing.DeletedAt == nil {
				var cur Version
				cerr := tx.Where("project_id = ? AND document_id = ? AND is_current", projectID, doc.ID).First(&cur).Error
				if cerr == nil && cur.ContentSHA256 == version.ContentSHA256 {
					return nil
				}
				if cerr != nil && !errors.Is(cerr, gorm.ErrRecordNotFound) {
					return cerr
				}
			}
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

// ChunkQuery 提供检索原文及业务层筛出的短语。
type ChunkQuery struct {
	Text         string
	Limit        int
	IncludeTitle bool
	Phrases      []string
}

// SearchChunksScoped 始终限定当前版本和未删除文档。未选站点只取工程共享资料，否则还可读取本站资料。
func (m *Model) SearchChunksScoped(ctx context.Context, projectID, siteID string, search ChunkQuery) ([]SearchHit, error) {
	pattern := "%" + database.EscapeLikePattern(search.Text) + "%"
	const fields = `d.id AS document_id, d.site_id, d.doc_key, d.title, d.doc_type,
 v.id AS document_version_id, v.version_no, v.observed_at,
 c.id AS chunk_id, c.chunk_no, c.content,c.start_offset,c.end_offset`
	var rows []SearchHit
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Table("kb_chunks AS c").
			Joins("JOIN kb_document_versions v ON v.project_id = c.project_id AND v.id = c.document_version_id AND v.document_id=c.document_id AND v.is_current").
			Joins("JOIN kb_documents d ON d.project_id = c.project_id AND d.id = c.document_id AND d.deleted_at IS NULL").
			Where("c.project_id = ?", projectID)
		if siteID == "" {
			q = q.Where("d.site_id IS NULL")
		} else {
			q = q.Where("(d.site_id IS NULL OR d.site_id = ?)", siteID)
		}
		if !search.IncludeTitle {
			return q.Select(fields).Where(`(c.content ILIKE ? ESCAPE '\' OR c.tsv @@ websearch_to_tsquery('simple', ?))`, pattern, search.Text).
				Order("v.version_no DESC, c.chunk_no ASC").Limit(search.Limit).Scan(&rows).Error
		}
		// 同一文档仅保留命中最强的一块。整句和全文检索优先，短语按连续长度及标题、正文覆盖加权。
		ranked := q.Select(`DISTINCT ON (d.id) `+fields+`,
   CASE WHEN c.content ILIKE ? ESCAPE '\' OR d.title ILIKE ? ESCAPE '\' THEN 2
     WHEN c.tsv @@ websearch_to_tsquery('simple', ?) THEN 1 ELSE 0 END AS exact_hit,
   matched.score`, pattern, pattern, search.Text).
			Joins(`CROSS JOIN LATERAL (
     SELECT coalesce(sum((length(term)-1) * (
       CASE WHEN strpos(d.title,term)>0 THEN 2 ELSE 0 END +
       CASE WHEN strpos(c.content,term)>0 THEN 1 ELSE 0 END)),0) AS score
     FROM unnest(string_to_array(?,',')) AS phrases(term)
   ) AS matched`, strings.Join(search.Phrases, ",")).
			Where(`(c.content ILIKE ? ESCAPE '\' OR d.title ILIKE ? ESCAPE '\' OR c.tsv @@ websearch_to_tsquery('simple', ?) OR matched.score>0)`, pattern, pattern, search.Text).
			Order("d.id, exact_hit DESC, matched.score DESC, c.chunk_no, c.id")
		return tx.Table("(?) AS hits", ranked).Order("exact_hit DESC, score DESC, version_no DESC, chunk_no, document_id, chunk_id").Limit(search.Limit).Scan(&rows).Error
	})
	return rows, err
}

// EmbeddingSpace 是工程向量空间。
type EmbeddingSpace struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ProjectID     string    `gorm:"column:project_id"`
	SpaceKey      string    `gorm:"column:space_key"`
	Name          string    `gorm:"column:name"`
	ProviderID    int64     `gorm:"column:provider_id"`
	ProviderKey   string    `gorm:"column:provider_key"`
	Model         string    `gorm:"column:model"`
	Dimensions    int       `gorm:"column:dimensions"`
	Distance      string    `gorm:"column:distance"`
	Normalization string    `gorm:"column:normalization"`
	Status        string    `gorm:"column:status"`
	LastError     string    `gorm:"column:last_error"`
	CreateTime    time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime    time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (EmbeddingSpace) TableName() string { return "kb_embedding_spaces" }

// CurrentChunk 是可向量化的 current 分块。
type CurrentChunk struct {
	ID                string `gorm:"column:id"`
	DocumentID        string `gorm:"column:document_id"`
	DocumentVersionID string `gorm:"column:document_version_id"`
	ChunkNo           int    `gorm:"column:chunk_no"`
	Content           string `gorm:"column:content"`
	Title             string `gorm:"column:title"`
}

// ChunkEmbedding 是待写入的向量行。
type ChunkEmbedding struct {
	Vector            string
	ChunkID           string
	DocumentVersionID string
}

// KnowledgeSpaceRow 是空间列表聚合行。
type KnowledgeSpaceRow struct {
	ID          string    `gorm:"column:id"`
	SpaceKey    string    `gorm:"column:space_key"`
	Name        string    `gorm:"column:name"`
	ProviderKey string    `gorm:"column:provider_key"`
	Model       string    `gorm:"column:model"`
	Dimensions  int       `gorm:"column:dimensions"`
	Status      string    `gorm:"column:status"`
	LastError   string    `gorm:"column:last_error"`
	Embeddings  int       `gorm:"column:embeddings"`
	CreateTime  time.Time `gorm:"column:create_time"`
}

// ListSpaces 读取工程向量空间与向量数。
func (m *Model) ListSpaces(ctx context.Context, projectID string) ([]KnowledgeSpaceRow, error) {
	var spaces []EmbeddingSpace
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).Order("create_time ASC, id ASC").Find(&spaces).Error
	})
	if err != nil {
		return nil, err
	}
	rows := make([]KnowledgeSpaceRow, 0, len(spaces))
	vectorAvailable, err := m.VectorAvailable(ctx)
	if err != nil {
		return nil, err
	}
	for _, space := range spaces {
		var count int64
		if vectorAvailable {
			if count, err = m.CountEmbeddings(ctx, projectID, space.ID); err != nil {
				return nil, err
			}
		}
		rows = append(rows, KnowledgeSpaceRow{
			ID: space.ID, SpaceKey: space.SpaceKey, Name: space.Name,
			ProviderKey: space.ProviderKey, Model: space.Model, Dimensions: space.Dimensions,
			Status: space.Status, LastError: space.LastError, Embeddings: int(count),
			CreateTime: space.CreateTime,
		})
	}
	return rows, nil
}

// SaveSpace 创建或更新一个工程向量空间；换模型时在同一事务清空旧向量。
func (m *Model) SaveSpace(ctx context.Context, projectID string, space *EmbeddingSpace, resetEmbeddings bool) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		space.ProjectID = projectID
		if space.ID == "" {
			space.ID = uuid.NewString()
		}
		if space.Dimensions == 0 {
			space.Dimensions = 1536
		}
		if space.Distance == "" {
			space.Distance = "cosine"
		}
		if space.Normalization == "" {
			space.Normalization = "l2"
		}
		if space.Status == "" {
			space.Status = "active"
		}
		// 按 (project_id, space_key) 事务级咨询锁串行化创建/更新，避免首次并发创建时 FOR UPDATE 锁空行触发 23505。
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "kb:space:"+projectID+":"+space.SpaceKey).Error; err != nil {
			return err
		}
		var existing EmbeddingSpace
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND space_key = ?", projectID, space.SpaceKey).First(&existing).Error
		switch {
		case err == nil:
			if existing.Status == "building" && !resetEmbeddings {
				// 构建中编辑显示属性不推进 update_time，保持当前构建 claimTime 围栏。
				return tx.Model(&EmbeddingSpace{}).
					Where("project_id = ? AND id = ?", projectID, existing.ID).
					UpdateColumns(map[string]any{
						"name": space.Name, "provider_id": space.ProviderID, "provider_key": space.ProviderKey,
						"model": space.Model, "dimensions": space.Dimensions, "status": existing.Status,
						"last_error": existing.LastError,
					}).Error
			}
			if resetEmbeddings {
				if err := tx.Table("kb_chunk_embeddings").
					Where("project_id = ? AND space_id = ?", projectID, existing.ID).Delete(nil).Error; err != nil {
					return err
				}
			}
			return tx.Model(&EmbeddingSpace{}).
				Where("project_id = ? AND id = ?", projectID, existing.ID).
				Updates(map[string]any{
					"name": space.Name, "provider_id": space.ProviderID, "provider_key": space.ProviderKey,
					"model": space.Model, "dimensions": space.Dimensions, "status": space.Status,
					"last_error": "", "update_time": time.Now(),
				}).Error
		case errors.Is(err, gorm.ErrRecordNotFound):
			return tx.Create(space).Error
		default:
			return err
		}
	})
}

// SpaceByID 读取工程向量空间。
func (m *Model) SpaceByID(ctx context.Context, projectID, spaceID string) (*EmbeddingSpace, error) {
	var row EmbeddingSpace
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, spaceID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// SpaceByKey 按工程与空间键读取。
func (m *Model) SpaceByKey(ctx context.Context, projectID, spaceKey string) (*EmbeddingSpace, error) {
	var row EmbeddingSpace
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND space_key = ?", projectID, spaceKey).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ActiveSpace 读取最近创建的 active 向量空间。
func (m *Model) ActiveSpace(ctx context.Context, projectID string) (*EmbeddingSpace, error) {
	var row EmbeddingSpace
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND status = ?", projectID, "active").
			Order("create_time DESC, id DESC").First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// MarkSpaceStatus 更新空间状态与错误。
func (m *Model) MarkSpaceStatus(ctx context.Context, projectID, spaceID, status, errText string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&EmbeddingSpace{}).Where("project_id = ? AND id = ?", projectID, spaceID).
			Updates(map[string]any{"status": status, "last_error": errText, "update_time": time.Now()}).Error
	})
}

// ErrBuildSuperseded 表示当前构建持有的抢占时间戳已被更新的构建取代，严禁写回覆盖。
var ErrBuildSuperseded = errors.New("knowledge: build claim superseded")

// BuildJobRow 是 sys_jobs 中知识构建任务的只读投影。
type BuildJobRow struct {
	ID          int64     `gorm:"column:id"`
	State       string    `gorm:"column:state"`
	Attempt     int       `gorm:"column:attempt"`
	MaxAttempts int       `gorm:"column:max_attempts"`
	LastError   string    `gorm:"column:last_error"`
	UpdateTime  time.Time `gorm:"column:update_time"`
}

// LatestBuildJob 读取某工程指定空间最近一条持久构建作业。
func (m *Model) LatestBuildJob(ctx context.Context, kind, projectID, spaceID string) (*BuildJobRow, error) {
	var row BuildJobRow
	err := m.db.WithContext(ctx).Table("public.sys_jobs").
		Select("id, state, attempt, max_attempts, last_error, update_time").
		Where("kind = ? AND payload->>'projectId' = ? AND payload->>'spaceId' = ?", kind, projectID, spaceID).
		Order("id DESC").Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// EnqueueSpaceBuildInScope 在工程作用域事务内校验空间存在并执行调用方传入的事务入队回调。
func (m *Model) EnqueueSpaceBuildInScope(ctx context.Context, projectID, spaceID string, enqueue func(tx *gorm.DB) error) (bool, error) {
	var exists bool
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var sp EmbeddingSpace
		qerr := tx.Where("project_id = ? AND id = ?", projectID, spaceID).First(&sp).Error
		if errors.Is(qerr, gorm.ErrRecordNotFound) {
			return nil
		}
		if qerr != nil {
			return qerr
		}
		exists = true
		if enqueue == nil {
			return nil
		}
		return enqueue(tx)
	})
	return exists, err
}

// TryClaimSpaceBuilding 原子抢占向量空间为 building 状态，避免同空间并发重复构建；
// 返回写入的微秒级 claimTime 作为围栏令牌，防止过期 worker 覆写后续构建结果。
func (m *Model) TryClaimSpaceBuilding(ctx context.Context, projectID, spaceID string, staleBefore time.Time) (bool, time.Time, error) {
	return m.claimSpaceBuilding(ctx, projectID, spaceID, "project_id = ? AND id = ? AND (status <> ? OR update_time < ?)",
		projectID, spaceID, "building", staleBefore)
}

// TakeoverSpaceBuilding 由获得新队列租约的重试 worker 接管上次崩溃遗留的 building 空间。
func (m *Model) TakeoverSpaceBuilding(ctx context.Context, projectID, spaceID string, claimedBefore time.Time) (bool, time.Time, error) {
	return m.claimSpaceBuilding(ctx, projectID, spaceID, "project_id = ? AND id = ? AND status = ? AND update_time < ?",
		projectID, spaceID, "building", claimedBefore)
}

func (m *Model) claimSpaceBuilding(ctx context.Context, projectID, spaceID, where string, args ...any) (bool, time.Time, error) {
	claimTime := time.Now().UTC().Truncate(time.Microsecond)
	var affected int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&EmbeddingSpace{}).Where(where, args...).
			Updates(map[string]any{"status": "building", "last_error": "", "update_time": claimTime})
		affected = res.RowsAffected
		return res.Error
	})
	return affected > 0, claimTime, err
}

// MarkSpaceStatusIfClaimed 仅当空间仍处于本次 claimTime 对应的 building 状态时才收尾，
// 防止失租约的旧 worker 覆盖更新的构建状态。
func (m *Model) MarkSpaceStatusIfClaimed(ctx context.Context, projectID, spaceID string, claimTime time.Time, status, errText string) (bool, error) {
	var affected int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&EmbeddingSpace{}).
			Where("project_id = ? AND id = ? AND status = ? AND update_time = ?", projectID, spaceID, "building", claimTime).
			Updates(map[string]any{"status": status, "last_error": errText, "update_time": time.Now().UTC().Truncate(time.Microsecond)})
		affected = res.RowsAffected
		return res.Error
	})
	return affected > 0, err
}

func replaceEmbeddingsTx(tx *gorm.DB, projectID, spaceID string, rows []ChunkEmbedding) error {
	if err := tx.Table("kb_chunk_embeddings").
		Where("project_id = ? AND space_id = ?", projectID, spaceID).Delete(nil).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := tx.Exec(`INSERT INTO kb_chunk_embeddings
			(id, project_id, space_id, chunk_id, document_version_id, dimensions, embedding)
			VALUES (?, ?, ?, ?, ?, 1536, ?::vector)`,
			uuid.NewString(), projectID, spaceID, row.ChunkID, row.DocumentVersionID, row.Vector).Error; err != nil {
			return err
		}
	}
	return nil
}

// ReplaceEmbeddingsIfClaimed 在单事务内先锁行复核 claimTime 围栏，再原子替换向量并置 active；
// 围栏失效则返回 ErrBuildSuperseded 并整体回滚，保留既有向量不暴露半成品。
func (m *Model) ReplaceEmbeddingsIfClaimed(ctx context.Context, projectID, spaceID string, claimTime time.Time, rows []ChunkEmbedding) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var sp EmbeddingSpace
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND id = ?", projectID, spaceID).First(&sp).Error; err != nil {
			return err
		}
		if sp.Status != "building" || !sp.UpdateTime.UTC().Truncate(time.Microsecond).Equal(claimTime.UTC().Truncate(time.Microsecond)) {
			return ErrBuildSuperseded
		}
		if err := replaceEmbeddingsTx(tx, projectID, spaceID, rows); err != nil {
			return err
		}
		return tx.Model(&EmbeddingSpace{}).Where("project_id = ? AND id = ?", projectID, spaceID).
			Updates(map[string]any{"status": "active", "last_error": "", "update_time": time.Now().UTC().Truncate(time.Microsecond)}).Error
	})
}

// ListCurrentChunks 读取可用于向量化的 current 分块。
func (m *Model) ListCurrentChunks(ctx context.Context, projectID string, limit int) ([]CurrentChunk, error) {
	var rows []CurrentChunk
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table("kb_chunks AS c").
			Select("c.id, c.document_id, c.document_version_id, c.chunk_no, c.content, d.title").
			Joins("JOIN kb_document_versions v ON v.project_id = c.project_id AND v.id = c.document_version_id AND v.is_current").
			Joins("JOIN kb_documents d ON d.project_id = c.project_id AND d.id = c.document_id AND d.deleted_at IS NULL").
			Where("c.project_id = ?", projectID).
			Order("c.document_id ASC, c.chunk_no ASC").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}

// CountEmbeddings 统计空间向量数。
func (m *Model) CountEmbeddings(ctx context.Context, projectID, spaceID string) (int64, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table("kb_chunk_embeddings").Where("project_id = ? AND space_id = ?", projectID, spaceID).
			Count(&count).Error
	})
	return count, err
}

// ReplaceEmbeddings 覆盖空间向量；pgvector 的 text→vector 转换必须用显式 cast。
func (m *Model) ReplaceEmbeddings(ctx context.Context, projectID, spaceID string, rows []ChunkEmbedding) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return replaceEmbeddingsTx(tx, projectID, spaceID, rows)
	})
}

// VectorSearch 在 active 空间按 cosine 距离检索 current 分块。
func (m *Model) VectorSearch(ctx context.Context, projectID, spaceID, vector string, limit int) ([]SearchHit, error) {
	var rows []SearchHit
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT d.id AS document_id, d.doc_key, d.title,
				v.id AS document_version_id, v.version_no,
				c.id AS chunk_id, c.chunk_no, c.content,
				c.start_offset, c.end_offset
			FROM kb_chunk_embeddings e
			JOIN kb_chunks c ON c.project_id = e.project_id AND c.id = e.chunk_id
			JOIN kb_document_versions v ON v.project_id = c.project_id AND v.id = c.document_version_id AND v.is_current
			JOIN kb_documents d ON d.project_id = c.project_id AND d.id = c.document_id AND d.deleted_at IS NULL
			WHERE e.project_id = ? AND e.space_id = ?
			ORDER BY e.embedding <=> ?::vector
			LIMIT ?`, projectID, spaceID, vector, limit).Scan(&rows).Error
	})
	return rows, err
}

// VectorAvailable 探测 pgvector 是否已启用。
func (m *Model) VectorAvailable(ctx context.Context) (bool, error) {
	var count int64
	if err := m.db.WithContext(ctx).Table("pg_extension").Where("extname = ?", "vector").Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
