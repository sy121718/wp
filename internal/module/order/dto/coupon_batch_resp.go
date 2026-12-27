package orderdto

import (
	"go_wp/pkg/pagination"
	"time"
)

type CouponBatchItemResp struct {
	CouponID    uint64
	Code, Email string
}
type CouponBatchResp struct {
	ID, ProjectID, RequestID, Prefix string
	TemplateID                       uint64
	Count                            int
	CreateTime                       time.Time
	Items                            []CouponBatchItemResp
}
type CouponBatchesResp struct {
	Pagination           pagination.Page
	SelectedTemplateID   uint64
	ProjectID, RequestID string
	Templates            []*CouponResp
	Batches              []CouponBatchResp
}
