package blockcontract

import (
	"context"
	"strconv"

	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
)

type (
	ListReq   = blockdto.ListReq
	DetailReq = blockdto.DetailReq
	CreateReq = blockdto.CreateReq
	UpdateReq = blockdto.UpdateReq
	DeleteReq = blockdto.DeleteReq
	CloneReq  = blockdto.CloneReq
	CloneResp = blockdto.CloneResp
	BlockResp = blockdto.BlockResp
)

type BlockService interface {
	List(ctx context.Context, req *blockdto.ListReq) (res []blockdto.BlockResp, err error)

	Detail(ctx context.Context, req *blockdto.DetailReq) (res *blockdto.BlockResp, err error)

	Create(ctx context.Context, req *blockdto.CreateReq) (res *blockdto.BlockResp, err error)

	Update(ctx context.Context, req *blockdto.UpdateReq) (res *blockdto.BlockResp, err error)

	Delete(ctx context.Context, req *blockdto.DeleteReq) (err error)

	// BulkDelete 在一个事务里删除多个块：任一失败整批回滚。
	BulkDelete(ctx context.Context, req *blockdto.BulkDeleteReq) error

	CloneAST(ctx context.Context, req *blockdto.CloneReq) (res *blockdto.CloneResp, err error)

	ListBlockSourceRefs(ctx context.Context, blockID string) ([]BlockUsage, error)
}

var (
	ErrParamRequired = blockenums.Err(blockenums.ErrBlockParamRequired)

	ErrNotFound = blockenums.Err(blockenums.ErrBlockNotFound)

	ErrProjectNotFound = blockenums.Err(blockenums.ErrProjectNotFound)

	ErrProjectRequired = blockenums.Err(blockenums.ErrBlockProjectRequired)

	ErrNameRequired = blockenums.Err(blockenums.ErrBlockNameRequired)

	ErrInvalidDoc = blockenums.Err(blockenums.ErrBlockInvalidDoc)

	ErrInvalidKind = blockenums.Err(blockenums.ErrBlockInvalidKind)

	ErrInvalidCategory = blockenums.Err(blockenums.ErrBlockInvalidCategory)

	ErrDuplicate = blockenums.Err(blockenums.ErrBlockDuplicate)

	ErrPresetUnavailable = blockenums.Err(blockenums.ErrBlockPresetUnavailable)

	ErrInvalidReuseMode = blockenums.Err(blockenums.ErrBlockInvalidReuseMode)

	ErrBlockInUse = blockenums.Err(blockenums.ErrBlockInUse)

	ErrBlockVersionConflict = blockenums.Err(blockenums.ErrBlockVersionConflict)
)

type BlockReader interface {
	List(ctx context.Context, req *blockdto.ListReq) (res []blockdto.BlockResp, err error)
	Detail(ctx context.Context, req *blockdto.DetailReq) (res *blockdto.BlockResp, err error)
}

type BlockWriter interface {
	Create(ctx context.Context, req *blockdto.CreateReq) (res *blockdto.BlockResp, err error)
	Update(ctx context.Context, req *blockdto.UpdateReq) (res *blockdto.BlockResp, err error)
	Delete(ctx context.Context, req *blockdto.DeleteReq) (err error)
}

// VersionConflictError 携带当前真实版本号，供共享出口填充 ErrBlkVerClash 的 %s 占位符。
type VersionConflictError struct{ version int64 }

func NewVersionConflictError(version int64) error {
	return &VersionConflictError{version: version}
}

func (e *VersionConflictError) Error() string { return blockenums.ErrBlockVersionConflict }

func (e *VersionConflictError) Is(target error) bool {
	return target != nil && target.Error() == blockenums.ErrBlockVersionConflict
}

// Facing 交「key|参数」：版本号是位置参数，由失败片段取词填进完整句。
func (e *VersionConflictError) Facing() (string, string) {
	return blockenums.ErrBlockVersionConflict + "|" + strconv.FormatInt(e.version, 10), ""
}

func (e *VersionConflictError) Version() string { return strconv.FormatInt(e.version, 10) }
