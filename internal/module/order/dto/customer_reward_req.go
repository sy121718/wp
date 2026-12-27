package orderdto

import "time"

type CustomerRewardCouponReq struct {
	ProjectID           string
	SiteID              string
	AuthenticatedUserID uint64
	Code                string
	Amount              int64
	ExpiresAt           time.Time
}
