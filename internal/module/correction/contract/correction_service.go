package correctioncontract

import (
	"context"

	"gorm.io/gorm"
)

// DocSpec 描述一种「可冻结单据」：类型名、表名、冻结判定列、更正白名单字段。
// 各业务模块在自己的装配处注册自己的 DocSpec，更正框架只按白名单改字段。
type DocSpec struct {
	// Type 是单据类型标识（写入 doc_corrections.doc_type）。
	Type string
	// Table 是物理表名（模型层拼 SQL 用，来自可信注册而非请求）。
	Table string
	// IDColumn 是主键列名（默认 id）。
	IDColumn string
	// FrozenColumn 是冻结时刻列名（非空即冻结，默认 frozen_at）。
	FrozenColumn string
	// AllowedFields 是允许更正的列白名单（表外字段一律拒绝）。
	AllowedFields []string

	// AfterCorrect 在版本行落库、本单更新之后调用（同事务）；用于派生字段重算
	// （例如订单改金额后重算利润）。可空；返回 error 则整次更正回滚。
	AfterCorrect AfterCorrectHook
}

// AfterCorrectHook 是更正完成后的派生字段重算回调；hook 必须使用传入的同一事务。
type AfterCorrectHook interface {
	AfterCorrect(ctx context.Context, tx gorm.DB, req *CorrectReq) error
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
//   - Guard：已冻结时返回 409（供业务写入前自检）。
//
// 注意：框架不提供任何「解冻 / 反完结」入口。
type Service interface {
	Register(spec DocSpec)
	Correct(ctx context.Context, req *CorrectReq) (*Version, error)
	History(ctx context.Context, docType, docID string) ([]*Version, error)
	IsFrozen(ctx context.Context, docType, docID string) (bool, error)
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
