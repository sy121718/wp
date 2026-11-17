package membershiptasks

import (
	"context"

	membershipservice "go_wp/internal/module/membership/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出会员重算循环。
func Tasks(svc *membershipservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{Name: "membership.recalc", Start: func(ctx context.Context) func() {
		return svc.StartRecalcScheduler(ctx)
	}}}
}
