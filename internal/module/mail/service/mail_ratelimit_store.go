package mailservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go_wp/pkg/cache"
	"go_wp/pkg/logger"
)

// rateSlotTTL 是 Redis 小时窗口键的保留时长：两小时足以覆盖跨窗口的在途任务。
const rateSlotTTL = 2 * time.Hour

// rateAcquire 为账号取一个发送名额：
//   - 额度充足：返回 0，调用方可立即发送；
//   - 额度用尽：返回需等待的时长（到下一个窗口或补足令牌）；
//   - Redis 不可用：降级到 DB 近 1 小时 sent 计数，限速仍然生效（可能略宽）。
func (s *Service) rateAcquire(ctx context.Context, accountID uint64, ratePerHour int, now time.Time) (time.Duration, error) {
	if ratePerHour <= 0 || accountID == 0 {
		return 0, nil
	}
	slot := now.UTC().Truncate(time.Hour)
	key := fmt.Sprintf("mail:rate:%d:%d", accountID, slot.Unix())
	if cache.IsInited() {
		n, incrErr := s.incrRateSlot(ctx, key)
		if incrErr == nil {
			if n > int64(ratePerHour) {
				// 已超出窗口：回滚本次占位，返回到下一个整点的等待时长。
				s.decrRateSlot(ctx, key)
				wait := slot.Add(time.Hour).Sub(now)
				if wait < 0 {
					wait = time.Second
				}
				return wait, nil
			}
			return 0, nil
		}
		logger.Scene("mail").With("account_id", accountID).Error(incrErr, "限速 Redis 不可用，降级为数据库计数")
	}
	sent, err := s.m.CountSentSince(ctx, accountID, now.Add(-time.Hour))
	if err != nil {
		return 0, err
	}
	if sent >= int64(ratePerHour) {
		wait := time.Minute
		if untilHour := slot.Add(time.Hour).Sub(now); untilHour > 0 && untilHour < wait {
			wait = untilHour
		}
		return wait, nil
	}
	return 0, nil
}

// rateRelease 在发送失败（未消耗额度）时归还一个名额；Redis 降级路径不需要归还。
func (s *Service) rateRelease(ctx context.Context, accountID uint64, now time.Time) {
	if accountID == 0 || !cache.IsInited() {
		return
	}
	key := fmt.Sprintf("mail:rate:%d:%d", accountID, now.UTC().Truncate(time.Hour).Unix())
	s.decrRateSlot(ctx, key)
}

func (s *Service) incrRateSlot(ctx context.Context, key string) (int64, error) {
	client, err := cache.GetRedis()
	if err != nil {
		return 0, err
	}
	pipe := client.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, rateSlotTTL)
	if _, err = pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}

func (s *Service) decrRateSlot(ctx context.Context, key string) {
	client, err := cache.GetRedis()
	if err != nil {
		return
	}
	n, derr := client.Decr(ctx, key).Result()
	if derr != nil {
		return
	}
	if n < 0 {
		_ = client.Del(ctx, key).Err()
	}
}

// errRateLimited 是队列延迟重投的哨兵：不是失败，不增加 retry_count。
var errRateLimited = errors.New("发送被限速，稍后重试")
