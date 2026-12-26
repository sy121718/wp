package mediamodel

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"regexp"
	"time"

	"go_wp/pkg/database"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const tableNameSysAttachment = "sys_attachment"

const (
	AttachmentStatusDisabled = 0
	AttachmentStatusEnabled  = 1
)

type AttachmentEntity struct {
	ID          uint64  `gorm:"column:id;primaryKey"`
	CategoryID  *uint64 `gorm:"column:category_id"`
	FileName    string  `gorm:"column:file_name"`
	FilePath    string  `gorm:"column:file_path"`
	FileSize    int64   `gorm:"column:file_size"`
	FileType    string  `gorm:"column:file_type"`
	MimeType    *string `gorm:"column:mime_type"`
	StorageType string  `gorm:"column:storage_type;default:local"`
	StoragePath *string `gorm:"column:storage_path"`
	URL         *string `gorm:"column:url"`
	MD5         *string `gorm:"column:md5"`
	ExtraInfo   *string `gorm:"column:extra_info"`

	Generation int        `gorm:"column:generation;not null;default:1"`
	Status     int        `gorm:"column:status;default:1"`
	CreateBy   *uint64    `gorm:"column:create_by"`
	UpdateBy   *uint64    `gorm:"column:update_by"`
	CreateTime time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime *time.Time `gorm:"column:update_time"`
}

func (AttachmentEntity) TableName() string { return tableNameSysAttachment }

type AttachmentModel struct {
	db *gorm.DB
}

func NewAttachmentModel(db *gorm.DB) *AttachmentModel {
	return &AttachmentModel{db: db}
}

func (m *AttachmentModel) attrDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&AttachmentEntity{})
}

func (m *AttachmentModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.db.WithContext(ctx).Transaction(fn)
}

func (m *AttachmentModel) Create(ctx context.Context, e *AttachmentEntity) error {
	return m.attrDB(ctx).Create(e).Error
}

func (m *AttachmentModel) GetByID(ctx context.Context, id uint64) (*AttachmentEntity, error) {
	var e AttachmentEntity
	err := m.attrDB(ctx).Where("id = ? AND status = ?", id, AttachmentStatusEnabled).First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// ListByIDs 批量读取启用的附件主行（空切片早退 + 去重 + 单次 IN 查询）。
func (m *AttachmentModel) ListByIDs(ctx context.Context, ids []uint64) ([]AttachmentEntity, error) {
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
		return nil, nil
	}
	var rows []AttachmentEntity
	if err := m.attrDB(ctx).Where("id IN ? AND status = ?", clean, AttachmentStatusEnabled).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (m *AttachmentModel) GetByFilePath(ctx context.Context, filePath string) (*AttachmentEntity, error) {
	var e AttachmentEntity
	err := m.attrDB(ctx).
		Where("status = ?", AttachmentStatusEnabled).
		Where("file_path = ? OR file_path = ?", filePath, "/"+filePath).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *AttachmentModel) GetByMD5AndType(ctx context.Context, md5 string, fileType string) (*AttachmentEntity, error) {
	var e AttachmentEntity
	err := m.attrDB(ctx).
		Where("md5 = ? AND file_type = ? AND status = ?", md5, fileType, AttachmentStatusEnabled).
		Order("id ASC").
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *AttachmentModel) ReplaceContentMeta(ctx context.Context, id uint64, md5hex string, size int64, mimeType string, updatedAt time.Time) (int, error) {

	var updated AttachmentEntity
	err := m.db.WithContext(ctx).
		Model(&updated).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "generation"}}}).
		Where("id = ?", id).
		Updates(map[string]any{
			"generation":  gorm.Expr("generation + 1"),
			"md5":         md5hex,
			"file_size":   size,
			"mime_type":   mimeType,
			"update_time": updatedAt,
		}).Error
	if err != nil {
		return 0, err
	}
	return updated.Generation, nil
}

func (m *AttachmentModel) HardDelete(ctx context.Context, id uint64) error {
	return m.attrDB(ctx).Where("id = ?", id).Delete(&AttachmentEntity{}).Error
}

func (m *AttachmentModel) List(ctx context.Context, fileType string, categoryID *uint64, uncategorized bool, search string, offset, limit int) ([]AttachmentEntity, int64, error) {
	q := m.attrDB(ctx).Where("status = ?", AttachmentStatusEnabled)
	if fileType != "" {
		q = q.Where("file_type = ?", fileType)
	}
	if categoryID != nil && *categoryID > 0 {
		q = q.Where("category_id = ?", *categoryID)
	}
	if uncategorized {
		q = q.Where("category_id IS NULL")
	}
	if search != "" {

		q = q.Where("file_name ILIKE ? ESCAPE '\\'", "%"+database.EscapeLikePattern(search)+"%")
	}

	if uncategorized {
		q = q.Where("category_id IS NULL")
	}

	return m.listPage(q, offset, limit, nil, 0)
}

func (m *AttachmentModel) ListAfter(ctx context.Context, fileType string, categoryID *uint64, uncategorized bool, search string, after time.Time, afterID uint64, limit int) ([]AttachmentEntity, int64, error) {
	q := m.attrDB(ctx).Where("status = ?", AttachmentStatusEnabled)
	if fileType != "" {
		q = q.Where("file_type = ?", fileType)
	}
	if categoryID != nil && *categoryID > 0 {
		q = q.Where("category_id = ?", *categoryID)
	}
	if uncategorized {
		q = q.Where("category_id IS NULL")
	}
	if search != "" {
		q = q.Where("file_name ILIKE ? ESCAPE '\\'", "%"+database.EscapeLikePattern(search)+"%")
	}
	return m.listPage(q, 0, limit, &after, afterID)
}

func (m *AttachmentModel) listPage(q *gorm.DB, offset, limit int, after *time.Time, afterID uint64) ([]AttachmentEntity, int64, error) {
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if after != nil {
		q = q.Where("(create_time, id) < (?, ?)", *after, afterID)
	}
	var list []AttachmentEntity
	if err := q.Order("create_time DESC, id DESC").Offset(offset).Limit(limit).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

type AttachmentDeleteRow struct {
	ID         uint64
	FileName   string
	Referenced bool
}

// LockEnabledByIDsTx 从锁定行直接读取引用状态。只有无引用字段或空数组才允许删除。
func (m *AttachmentModel) LockEnabledByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) ([]AttachmentDeleteRow, error) {
	var rows []AttachmentDeleteRow
	err := tx.WithContext(ctx).Model(&AttachmentEntity{}).
		Select(`id, file_name, (extra_info IS NOT NULL AND
			(jsonb_typeof(extra_info) <> 'object' OR
			 COALESCE(extra_info -> 'refs', '[]'::jsonb) <> '[]'::jsonb)) AS referenced`).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ? AND status = ?", ids, AttachmentStatusEnabled).
		Order("id ASC").Find(&rows).Error
	return rows, err
}

func (m *AttachmentModel) DeleteBatchTx(ctx context.Context, tx *gorm.DB, ids []uint64) (int64, error) {
	res := tx.WithContext(ctx).Model(&AttachmentEntity{}).
		Where("id IN ? AND status = ?", ids, AttachmentStatusEnabled).
		Update("status", AttachmentStatusDisabled)
	return res.RowsAffected, res.Error
}

// AttachmentUpload 是上传落盘后写回附件的固定列。
type AttachmentUpload struct {
	FilePath    string
	StoragePath string
	URL         string
	FileSize    int64
	StorageType string
	Status      int
	UpdatedAt   time.Time
}

// CompleteUploadTx 在调用方事务内写回上传结果并启用附件。
func (m *AttachmentModel) CompleteUploadTx(ctx context.Context, tx *gorm.DB, id uint64, up AttachmentUpload) error {
	return tx.WithContext(ctx).Model(&AttachmentEntity{}).Where("id = ?", id).Updates(map[string]any{
		"file_path":    up.FilePath,
		"storage_path": up.StoragePath,
		"url":          up.URL,
		"file_size":    up.FileSize,
		"storage_type": up.StorageType,
		"status":       up.Status,
		"update_time":  up.UpdatedAt,
	}).Error
}

// AttachmentMetadata 是附件元数据编辑的固定列；nil 表示不改，ClearCategory 把分类置空。
type AttachmentMetadata struct {
	FileName      *string
	CategoryID    *uint64
	ClearCategory bool
	UpdatedAt     time.Time
}

// UpdateMetadata 更新附件的名称 / 分类等可编辑固定列。
func (m *AttachmentModel) UpdateMetadata(ctx context.Context, id uint64, meta AttachmentMetadata) error {
	updates := map[string]any{"update_time": meta.UpdatedAt}
	if meta.FileName != nil {
		updates["file_name"] = *meta.FileName
	}
	if meta.CategoryID != nil {
		updates["category_id"] = *meta.CategoryID
	}
	if meta.ClearCategory {
		updates["category_id"] = nil
	}
	return m.attrDB(ctx).Where("id = ?", id).Updates(updates).Error
}

func (m *AttachmentModel) ListForAudit(ctx context.Context, limit int) ([]AttachmentEntity, error) {
	return m.ListForAuditAfter(ctx, 0, limit)
}

// ListForAuditAfter 按主键游标分批读取附件供巡检与变体补偿使用，避免固定 LIMIT 截断导致新附件永久失检。
func (m *AttachmentModel) ListForAuditAfter(ctx context.Context, afterID uint64, limit int) ([]AttachmentEntity, error) {
	var list []AttachmentEntity
	q := m.attrDB(ctx)
	if afterID > 0 {
		q = q.Where("id > ?", afterID)
	}
	err := q.Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

func (m *AttachmentModel) CountForAudit(ctx context.Context) (int64, error) {
	var n int64
	err := m.attrDB(ctx).Count(&n).Error
	return n, err
}

var extraKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

func (m *AttachmentModel) MergeAttachmentExtra(ctx context.Context, id uint64, set map[string]any, del []string) error {
	setJSON := "{}"
	if len(set) > 0 {
		raw, err := json.Marshal(set)
		if err != nil {
			return err
		}
		setJSON = string(raw)
	}

	base := "COALESCE(NULLIF(extra_info, 'null'::jsonb), '{}'::jsonb)"

	expr := "CASE WHEN jsonb_typeof(extra_info) IN ('array','string','number','boolean') THEN extra_info ELSE ((" + base + " || ?::jsonb)"
	for _, k := range del {

		if !extraKeyRe.MatchString(k) {
			return fmt.Errorf("非法的 ExtraInfo 键名: %q", k)
		}
		expr += " - '" + k + "'::text"
	}
	expr += ") END"
	return m.attrDB(ctx).Where("id = ?", id).
		Update("extra_info", gorm.Expr(expr, setJSON)).Error
}

func (m *AttachmentModel) DetachAttachments(ctx context.Context, categoryID uint64) error {
	return m.attrDB(ctx).Where("category_id = ?", categoryID).Update("category_id", nil).Error
}

// DetachAttachmentsTx 在调用方事务内解除附件与指定分类的关联。
func (m *AttachmentModel) DetachAttachmentsTx(ctx context.Context, tx *gorm.DB, categoryID uint64) error {
	return tx.WithContext(ctx).Model(&AttachmentEntity{}).Where("category_id = ?", categoryID).Update("category_id", nil).Error
}

// ListByFilePaths 按文件路径批量读取启用的附件（路径含 / 前缀两种形态；消除 URL 反查 N+1）。
func (m *AttachmentModel) ListByFilePaths(ctx context.Context, paths []string) ([]AttachmentEntity, error) {
	clean := make([]string, 0, len(paths)*2)
	seen := make(map[string]struct{}, len(paths)*2)
	for _, raw := range paths {
		for _, cand := range []string{raw, "/" + raw} {
			if cand == "" || cand == "/" {
				continue
			}
			if _, ok := seen[cand]; ok {
				continue
			}
			seen[cand] = struct{}{}
			clean = append(clean, cand)
		}
	}
	if len(clean) == 0 {
		return nil, nil
	}
	var rows []AttachmentEntity
	err := m.attrDB(ctx).
		Where("status = ? AND file_path IN ?", AttachmentStatusEnabled, clean).
		Order("id ASC").Find(&rows).Error
	return rows, err
}
