package correctioncontract

import (
	"context"

	"gorm.io/gorm"
)

// Document 的读写由表所属模块实现，调用方已设置工程作用域和事务。
type Document interface {
	ReadCorrectionTx(ctx context.Context, tx *gorm.DB, projectID, id string, lock bool) (map[string]any, error)
	PatchCorrectionTx(ctx context.Context, tx *gorm.DB, projectID, id string, fields map[string]any) error
}

// Field 的零值为普通文本。金额按所属表的最小单位及精度声明。
type Field struct {
	MaxLength     int
	Cents         bool
	DecimalDigits int
	Timestamp     bool
}

type DocSpec struct {
	Type      string
	WritePath string
	NumericID bool
	Document  Document
	Fields    map[string]Field
	// Derive 在锁内校验并补齐派生字段，版本快照与实际更新共用这一组变化。
	Derive func(ctx context.Context, tx *gorm.DB, projectID, id string, changes map[string]any) error
}

// Version 是一条更正版本记录。
type Version struct {
	ID           string
	DocType      string
	DocID        string
	Version      int
	Before       string // JSON 文本
	After        string // JSON 文本
	Diff         string // JSON 文本
	Reason       string
	OperatorName string
	CreateTime   string
}

// Service 是更正框架的公共能力：
//   - Register：业务模块注册自己的可冻结单据规格；
//   - Correct：在授权与白名单校验后，同事务写版本行 + SET LOCAL app.correction_id 再改本单；
//   - History：读某单据的更正版本历史；
//   - IsFrozen：按工程与单据读取冻结事实。
//
// 注意：框架不提供任何「解冻 / 反完结」入口。
type Service interface {
	Register(spec DocSpec)
	WritePath(docType string) string
	Correct(ctx context.Context, req *CorrectReq) (*Version, error)
	History(ctx context.Context, projectID, docType, docID string) ([]*Version, error)
	IsFrozen(ctx context.Context, projectID, docType, docID string) (bool, error)
}

// CorrectReq 是一次更正请求。
type CorrectReq struct {
	ProjectID     string
	DocType       string
	DocID         string
	Reason        string
	Changes       map[string]string // 列名 → 新值（仅白名单内）
	AttachmentIDs []int64
	OperatorID    string
	OperatorName  string
}
