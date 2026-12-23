package aitasks

import (
	"context"
	"time"

	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

func Tasks(store *aiservice.OpenAPIIdempotencyStore, tokens *aiservice.AccessTokenService) []lifecycle.BackgroundTask {
	if store == nil || tokens == nil {
		return nil
	}
	task := lifecycle.PeriodicTask{Interval: time.Hour, Timeout: time.Minute, Round: func(ctx context.Context) {
		if err := store.PurgeExpired(ctx); err != nil {
			logger.Scene("ai").Error(err, "清理过期幂等记录失败")
		}
		if err := tokens.PurgeExpiredActingAs(ctx); err != nil {
			logger.Scene("ai").Error(err, "清理过期代调令牌失败")
		}
	}}
	return []lifecycle.BackgroundTask{{Name: "ai.openapi.retention", Start: task.Start}}
}
