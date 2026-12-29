package analyticscontract

import (
	"context"

	analyticsdto "go_wp/internal/module/analytics/dto"
)

type (
	VitalsSummary = analyticsdto.VitalsSummary
	VitalsRow     = analyticsdto.VitalsRow
	VitalsMetric  = analyticsdto.VitalsMetric
	SessionTrail  = analyticsdto.SessionTrail
	CollectReq    = analyticsdto.CollectReq
	SummaryReq    = analyticsdto.SummaryReq
	SummaryResp   = analyticsdto.SummaryResp
	DailyCount    = analyticsdto.DailyCount
	PathCount     = analyticsdto.PathCount
	RankCount     = analyticsdto.RankCount
)

type AnalyticsService interface {
	Collect(ctx context.Context, req *analyticsdto.CollectReq) (err error)

	Summary(ctx context.Context, req *analyticsdto.SummaryReq) (res *analyticsdto.SummaryResp, err error)
}

type TrafficReader interface {
	Summary(ctx context.Context, req *analyticsdto.SummaryReq) (res *analyticsdto.SummaryResp, err error)
}

// PathViewReader 按路径集合交 PV/UV（商品浏览量等按实体路径查询的消费方用）。
type PathViewReader interface {
	PathViews(ctx context.Context, req *analyticsdto.PathViewsReq) (res *analyticsdto.PathViewsResp, err error)
}
