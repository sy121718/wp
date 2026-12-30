package knowledgemodel

import (
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AccountVersion 的 ID 唯一标识一个版本，DocumentID 跨版本不变。
type AccountVersion struct {
	ID            string
	OwnerID       int64
	DocumentID    string
	DocKey        string
	Title         string
	DocType       string
	SourceURI     string
	VersionNo     int
	IsCurrent     bool
	Content       string
	ContentSHA256 string `gorm:"column:content_sha256"`
	ObservedAt    time.Time
	DeletedAt     *time.Time
}

func (AccountVersion) TableName() string { return "kb_account_documents" }

type accountChunk struct {
	OwnerID int64
	Chunk   `gorm:"embedded"`
}

// ScopeAccountTx 使用事务级设置；SQL 仍显式限定 owner_id，不依赖数据库角色一定执行 RLS。
func ScopeAccountTx(tx *gorm.DB, uid int64, publish bool) error {
	var scoped int64
	var enabled bool
	err := tx.Table("set_config('app.kb_owner_id', ?, true) AS s(uid)", strconv.FormatInt(uid, 10)).
		Select("s.uid, set_config('app.kb_platform_write', ?, true)", strconv.FormatBool(publish)).Row().Scan(&scoped, &enabled)
	if err != nil {
		return err
	}
	if scoped != uid || enabled != publish {
		return errors.New("知识库事务范围与授权不一致")
	}
	return nil
}

func ListAccountTx(tx *gorm.DB, uid int64, limit int) ([]DocumentRow, error) {
	var rows []DocumentRow
	err := tx.Table("kb_account_documents AS d").Select(`d.document_id AS id, d.owner_id, d.doc_key, d.title, d.doc_type,
 d.source_uri, d.version_no, d.observed_at AS update_time, (SELECT count(*) FROM kb_account_chunks c
 WHERE c.owner_id=d.owner_id AND c.document_version_id=d.id) AS chunk_count`).
		Where("d.owner_id IN (?,0) AND d.is_current AND d.deleted_at IS NULL", uid).
		Order("d.observed_at DESC, d.id").Limit(limit).Scan(&rows).Error
	return rows, err
}

func SearchAccountTx(tx *gorm.DB, uid int64, search ChunkQuery) ([]SearchHit, error) {
	const fields = `d.document_id, d.owner_id, d.doc_key, d.title, d.doc_type,
 d.id AS document_version_id, d.version_no, d.observed_at,
 c.id AS chunk_id, c.chunk_no, c.content,c.start_offset,c.end_offset`
	var rows []SearchHit
	q := tx.Table("kb_account_chunks AS c").
		Joins("JOIN kb_account_documents d ON d.owner_id=c.owner_id AND d.id=c.document_version_id AND d.is_current AND d.deleted_at IS NULL").
		Where("c.owner_id IN (?,0)", uid)
	if search.ExactDocKey {
		// 同键时优先当前账号，平台文档的 owner_id 为零。
		q = q.Order(clause.OrderByColumn{Column: clause.Column{Table: "d", Name: "owner_id"}, Desc: true})
	}
	err := searchChunkHits(tx, q, fields, search, &rows)
	return rows, err
}

// LockAccountTx 对同一空间的同键导入串行化，覆盖首个版本尚无行可锁的场景。
func LockAccountTx(tx *gorm.DB, owner int64, key string) (*AccountVersion, error) {
	if err := lockDocumentKeyTx(tx, "account:"+strconv.FormatInt(owner, 10), key); err != nil {
		return nil, err
	}
	var current AccountVersion
	res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "document_id", "version_no", "content_sha256", "deleted_at").
		Where("owner_id=? AND doc_key=? AND is_current", owner, key).Limit(1).Find(&current)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	return &current, nil
}

func RetireAccountVersionTx(tx *gorm.DB, owner int64, id string) error {
	return tx.Model(&AccountVersion{}).Where("owner_id=? AND id=? AND is_current", owner, id).Update("is_current", false).Error
}

func CreateAccountVersionTx(tx *gorm.DB, version *AccountVersion) error {
	return tx.Create(version).Error
}

func CreateAccountChunksTx(tx *gorm.DB, version *AccountVersion, chunks []Chunk) error {
	batch := make([]accountChunk, len(chunks))
	for i, c := range chunks {
		c.DocumentVersionID = version.ID
		batch[i] = accountChunk{OwnerID: version.OwnerID, Chunk: c}
	}
	return tx.Table("kb_account_chunks").Omit("ProjectID", "DocumentID", "CreateTime").CreateInBatches(batch, 200).Error
}

func DeleteAccountTx(tx *gorm.DB, owner int64, id string) (bool, error) {
	res := tx.Model(&AccountVersion{}).Where("owner_id=? AND document_id=? AND is_current AND deleted_at IS NULL", owner, id).Update("deleted_at", gorm.Expr("now()"))
	return res.RowsAffected > 0, res.Error
}
