package mediamodel

import (
	"context"
	"go_wp/pkg/database"
	"strconv"
	"time"

	"gorm.io/gorm"
)

const tableNameSysMediaVariant = "sys_media_variant"

const (
	VariantTypeThumb = "thumb"

	VariantTypeSmall  = "small"
	VariantTypeMedium = "medium"

	VariantTypeFull = "full"

	// VariantTypeWebp 是除 JPEG 尺寸档外的 WebP 变体（保留原图尺寸的现代格式）。
	VariantTypeWebp = "webp"
)

const (
	VariantStatusPending    = "pending"
	VariantStatusProcessing = "processing"
	VariantStatusReady      = "ready"
	VariantStatusFailed     = "failed"
)

func VariantTypes() []string {

	return []string{VariantTypeThumb, VariantTypeSmall, VariantTypeMedium, VariantTypeFull, VariantTypeWebp}
}

type MediaVariantEntity struct {
	ID           uint64     `gorm:"column:id;primaryKey"`
	AttachmentID uint64     `gorm:"column:attachment_id"`
	VariantType  string     `gorm:"column:variant_type"`
	FilePath     string     `gorm:"column:file_path"`
	Width        *int       `gorm:"column:width"`
	Height       *int       `gorm:"column:height"`
	FileSize     int64      `gorm:"column:file_size"`
	MimeType     *string    `gorm:"column:mime_type"`
	Status       string     `gorm:"column:status;default:pending"`
	CreateTime   time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime   *time.Time `gorm:"column:update_time"`
}

func (MediaVariantEntity) TableName() string { return tableNameSysMediaVariant }

type MediaVariantModel struct {
	db *gorm.DB
}

func NewMediaVariantModel(db *gorm.DB) *MediaVariantModel {
	return &MediaVariantModel{db: db}
}

func (m *MediaVariantModel) varDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&MediaVariantEntity{})
}

func (m *MediaVariantModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

// LockAttachmentTx 在事务内获取单个附件的变体写咨询锁，防止跨进程并发重建触发唯一键冲突。
func (m *MediaVariantModel) LockAttachmentTx(ctx context.Context, tx *gorm.DB, attachmentID uint64) error {
	return tx.WithContext(ctx).Exec(
		"SELECT pg_advisory_xact_lock(hashtext('sys_media_variant'), hashtext(?))",
		strconv.FormatUint(attachmentID, 10),
	).Error
}

func (m *MediaVariantModel) Create(ctx context.Context, e *MediaVariantEntity) error {
	return m.varDB(ctx).Create(e).Error
}

func (m *MediaVariantModel) CreateBatch(ctx context.Context, list []*MediaVariantEntity) error {
	if len(list) == 0 {
		return nil
	}
	return m.varDB(ctx).Create(&list).Error
}

func (m *MediaVariantModel) DeleteByAttachment(ctx context.Context, attachmentID uint64) error {
	return m.varDB(ctx).Where("attachment_id = ?", attachmentID).Delete(&MediaVariantEntity{}).Error
}

func (m *MediaVariantModel) DeleteByAttachmentTx(ctx context.Context, tx *gorm.DB, attachmentID uint64) error {
	return tx.WithContext(ctx).Model(&MediaVariantEntity{}).Where("attachment_id = ?", attachmentID).Delete(&MediaVariantEntity{}).Error
}

func (m *MediaVariantModel) CreateBatchTx(ctx context.Context, tx *gorm.DB, list []*MediaVariantEntity) error {
	if len(list) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Model(&MediaVariantEntity{}).Create(&list).Error
}

func (m *MediaVariantModel) ListForAudit(ctx context.Context, limit int) ([]MediaVariantEntity, error) {
	var list []MediaVariantEntity
	err := m.varDB(ctx).Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// VariantReady 是变体生成成功后的固定列：文件位置、尺寸与类型。
type VariantReady struct {
	FilePath  string
	Width     int
	Height    int
	FileSize  int64
	MimeType  string
	UpdatedAt time.Time
}

// MarkFailed 把变体标记为生成失败。
func (m *MediaVariantModel) MarkFailed(ctx context.Context, id uint64, updatedAt time.Time) error {
	return m.varDB(ctx).Where("id = ?", id).Updates(map[string]any{
		"status": VariantStatusFailed, "update_time": updatedAt,
	}).Error
}

// MarkFailedTx 在调用方事务内把变体标记为生成失败。
func (m *MediaVariantModel) MarkFailedTx(ctx context.Context, tx *gorm.DB, id uint64, updatedAt time.Time) error {
	return tx.WithContext(ctx).Model(&MediaVariantEntity{}).Where("id = ?", id).Updates(map[string]any{
		"status": VariantStatusFailed, "update_time": updatedAt,
	}).Error
}

// MarkReady 写回变体生成成功后的固定列。
func (m *MediaVariantModel) MarkReady(ctx context.Context, id uint64, ready VariantReady) error {
	return m.varDB(ctx).Where("id = ?", id).Updates(map[string]any{
		"status":      VariantStatusReady,
		"file_path":   ready.FilePath,
		"width":       ready.Width,
		"height":      ready.Height,
		"file_size":   ready.FileSize,
		"mime_type":   ready.MimeType,
		"update_time": ready.UpdatedAt,
	}).Error
}

func (m *MediaVariantModel) GetByFilePath(ctx context.Context, filePath string) (*MediaVariantEntity, error) {
	var e MediaVariantEntity
	err := m.varDB(ctx).
		Where("file_path = ? OR file_path = ?", filePath, "/"+filePath).
		Order("id ASC").
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *MediaVariantModel) ListByAttachment(ctx context.Context, attachmentID uint64) ([]MediaVariantEntity, error) {
	var list []MediaVariantEntity
	err := m.varDB(ctx).Where("attachment_id = ?", attachmentID).Order("id ASC").Find(&list).Error
	return list, err
}

func (m *MediaVariantModel) ListByAttachmentIDs(ctx context.Context, ids []uint64) (map[uint64][]MediaVariantEntity, error) {
	out := make(map[uint64][]MediaVariantEntity)
	if len(ids) == 0 {
		return out, nil
	}
	var list []MediaVariantEntity
	if err := m.varDB(ctx).Where("attachment_id IN ?", ids).Order("id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	for _, e := range list {
		out[e.AttachmentID] = append(out[e.AttachmentID], e)
	}
	return out, nil
}

// ListByFilePaths 按文件路径批量读取变体（路径含 / 前缀两种形态；消除 URL 反查 N+1）。
func (m *MediaVariantModel) ListByFilePaths(ctx context.Context, paths []string) ([]MediaVariantEntity, error) {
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
	var rows []MediaVariantEntity
	err := m.varDB(ctx).Where("file_path IN ?", clean).Order("id ASC").Find(&rows).Error
	return rows, err
}
