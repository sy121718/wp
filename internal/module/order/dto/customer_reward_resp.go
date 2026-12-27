package orderdto

import "time"

type CustomerRewardCoupon struct {
	ID        uint64
	Code      string
	Amount    int64
	ExpiresAt time.Time
}
