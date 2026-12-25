package commentcontract

import (
	"context"

	commentdto "go_wp/internal/module/comment/dto"
)

type QueryReader interface {
	AdminList(ctx context.Context, req *commentdto.AdminListReq) (res *commentdto.AdminListResp, err error)
}
