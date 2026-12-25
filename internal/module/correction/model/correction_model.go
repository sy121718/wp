package correctionmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

// VersionEntity 是 doc_corrections 的一行（追加式）。
type VersionEntity struct {
	ID             string    `gorm:"column:id;primaryKey"`
	ProjectID      *string   `gorm:"column:project_id"`
	DocType        string    `gorm:"column:doc_type;not null"`
	DocID          string    `gorm:"column:doc_id;not null"`
	Version        int       `gorm:"column:version;not null"`
	BeforeSnapshot string    `gorm:"column:before_snapshot;not null"`
	AfterSnapshot  string    `gorm:"column:after_snapshot;not null"`
	Diff           string    `gorm:"column:diff;not null"`
	Reason         string    `gorm:"column:reason;not null"`
	AttachmentIDs  string    `gorm:"column:attachment_ids;not null"`
	OperatorID     string    `gorm:"column:operator_id;not null"`
	OperatorName   string    `gorm:"column:operator_name;not null"`
	CreateTime     time.Time `gorm:"column:create_time;not null"`
}

func (VersionEntity) TableName() string { return "doc_corrections" }

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

// NextVersion 取某单据当前最大版本号 +1（在事务内调用，靠唯一索引兜底并发）。
func (m *Model) NextVersionTx(ctx context.Context, tx *gorm.DB, projectID, docType, docID string) (int, error) {
	var n int
	err := tx.WithContext(ctx).Model(&VersionEntity{}).
		Where("project_id=? AND doc_type = ? AND doc_id = ?", projectID, docType, docID).
		Select("COALESCE(MAX(version), 0)").Scan(&n).Error
	return n + 1, err
}

func (m *Model) InsertVersionTx(ctx context.Context, tx *gorm.DB, e *VersionEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListVersionsTx(ctx context.Context, tx *gorm.DB, projectID, docType, docID string) ([]*VersionEntity, error) {
	out := make([]*VersionEntity, 0, 16)
	err := tx.WithContext(ctx).Model(&VersionEntity{}).
		Where("project_id=? AND doc_type = ? AND doc_id = ?", projectID, docType, docID).
		Order("version DESC").Limit(200).Find(&out).Error
	return out, err
}

func (m *Model) TransactionScoped(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

// SetCorrectionID 在同一事务内设置 app.correction_id，放行可冻结表的防篡改触发器。
func (m *Model) SetCorrectionID(ctx context.Context, tx *gorm.DB, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("empty correction id")
	}
	return tx.WithContext(ctx).Exec("SELECT set_config('app.correction_id', ?, true)", id).Error
}
