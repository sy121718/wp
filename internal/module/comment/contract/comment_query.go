package commentcontract

import (
	"context"

	commentdto "go_wp/internal/module/comment/dto"
)

type QueryReader interface {
	AdminList(ctx context.Context, req *commentdto.AdminListReq) (res *commentdto.AdminListResp, err error)
}

type ReviewWriter interface {
	Review(ctx context.Context, req *commentdto.ReviewReq) (res *commentdto.ReviewResp, err error)
}

// CommentCounter 批量交「每个实体已通过审核的评论数」。
//
// 内容 / 商品的列表页把这一列显示出来（「有评论」是列表上的业务事实，
// 不该由页面逐行去问一次）。实现必须是一次聚合查询，不做 N+1。
type CommentCounter interface {
	ApprovedCounts(ctx context.Context, projectID, entityType string, entityIDs []string) (map[string]int, error)
}

// EntityLookup 把「评论对象关键词」解析成同工程内的实体 id 集合。
//
// 方向是反的：comment 是通用能力，content / product 是业务模块，通用能力不得 import
// 业务模块 —— 所以端口声明在这里，由业务模块在组合根把只读检索接进来。
// 未装配时筛选退化为按 id 匹配。
type EntityLookup interface {
	MatchEntityIDs(ctx context.Context, projectID, entityType, keyword string, limit int) ([]string, error)
}
