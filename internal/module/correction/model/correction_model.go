package correctionmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
func (m *Model) NextVersionTx(ctx context.Context, tx *gorm.DB, docType, docID string) (int, error) {
	var n int
	err := tx.WithContext(ctx).Model(&VersionEntity{}).
		Where("doc_type = ? AND doc_id = ?", docType, docID).
		Select("COALESCE(MAX(version), 0)").Scan(&n).Error
	return n + 1, err
}

func (m *Model) InsertVersionTx(ctx context.Context, tx *gorm.DB, e *VersionEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListVersions(ctx context.Context, docType, docID string) ([]*VersionEntity, error) {
	out := make([]*VersionEntity, 0, 16)
	err := m.db.WithContext(ctx).Model(&VersionEntity{}).
		Where("doc_type = ? AND doc_id = ?", docType, docID).
		Order("version DESC").Find(&out).Error
	return out, err
}

// LoadRowTx 读可冻结单据的一行（含冻结列）；forUpdate 为真时加 FOR UPDATE 行锁，table / idColumn / frozenColumn 来自可信注册。
func (m *Model) LoadRowTx(ctx context.Context, tx *gorm.DB, table, idColumn, frozenColumn, docID string, forUpdate bool) (map[string]any, bool, error) {
	var row map[string]any
	q := tx.WithContext(ctx).Table(table).Where(idColumn+" = ?", docID).Limit(1)
	if forUpdate {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	res := q.Find(&row)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if len(row) == 0 {
		return nil, false, gorm.ErrRecordNotFound
	}
	return row, frozenValue(row[frozenColumn]), nil
}

// frozenValue 判定冻结列是否「已冻结」：显式区分类型，
// 避免空字符串、false、零值时间被误判成已冻结。
func frozenValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(x) != ""
	case time.Time:
		return !x.IsZero()
	case bool:
		return x
	case []byte:
		return strings.TrimSpace(string(x)) != ""
	default:
		return true
	}
}

// UpdateRowTx 按白名单字段更新一行；changes 的列名已在 service 校验过白名单。
func (m *Model) UpdateRowTx(ctx context.Context, tx *gorm.DB, table, idColumn, docID string, changes map[string]string) error {
	if len(changes) == 0 {
		return nil
	}
	updates := make(map[string]any, len(changes))
	for k, v := range changes {
		updates[k] = v
	}
	return tx.WithContext(ctx).Table(table).Where(idColumn+" = ?", docID).Updates(updates).Error
}

// Transaction 在事务内执行；句柄由 service 下传。
func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.db.WithContext(ctx).Transaction(fn)
}

// SetCorrectionID 在同一事务内设置 app.correction_id，放行可冻结表的防篡改触发器。
func (m *Model) SetCorrectionID(ctx context.Context, tx *gorm.DB, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("empty correction id")
	}
	return tx.WithContext(ctx).Exec("SELECT set_config('app.correction_id', ?, true)", id).Error
}
