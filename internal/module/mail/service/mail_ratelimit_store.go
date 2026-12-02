package mailservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go_wp/pkg/cache"
	"go_wp/pkg/logger"
)

// rateSlotSeconds 是平滑限速的小窗口粒度：把每小时额度摊到每 10 秒一桶，
// 避免整点窗口一次性放行导致的并发惊群；桶容量按比例向上取整但至少 1。
const (
	rateSlotSeconds = 10
	rateSlotTTL     = 3 * rateSlotSeconds * time.Second
)

// rateAcquire 为账号取一个发送名额：
//   - 额度充足：返回 0，调用方可立即发送；
//   - 额度用尽：返回需等待的时长（到下一个窗口或补足令牌）；
//   - Redis 不可用：降级到 DB 近 1 小时 sent 计数，限速仍然生效（可能略宽）。
func (s *Service) rateAcquire(ctx context.Context, accountID uint64, ratePerHour int, now time.Time) (time.Duration, error) {
	if ratePerHour <= 0 || accountID == 0 {
		return 0, nil
	}
	// 每 10 秒桶容量 = rate_per_hour * 10 / 3600。容量 < 1（低速率）时不能夹底成 1，
	// 否则最高放行 6 封/分钟（360/h），击穿低配额；此时改按「两次放行最小间隔 = 3600/rate 秒」。
	bucket := ratePerHour * rateSlotSeconds / 3600
	if bucket < 1 {
		return s.acquireByMinInterval(ctx, accountID, ratePerHour, now)
	}
	slot := now.UTC().Truncate(rateSlotSeconds * time.Second)
	key := fmt.Sprintf("mail:rate:%d:%d", accountID, slot.Unix())
	if cache.IsInited() {
		n, incrErr := s.incrRateSlot(ctx, key)
		if incrErr == nil {
			if n > int64(bucket) {
				// 本桶已满：回滚占位，等到下一个 10 秒桶。
				s.decrRateSlot(ctx, key)
				wait := slot.Add(rateSlotSeconds * time.Second).Sub(now)
				if wait < time.Second {
					wait = time.Second
				}
				return wait, nil
			}
			return 0, nil
		}
		logger.Scene("mail").With("account_id", accountID).Error(incrErr, "限速 Redis 不可用，降级为数据库计数")
	}
	// DB 降级也走平滑：按近 60 秒计数与「每分钟额度（向上取整）」比较，不夹底到 1。
	sent, err := s.m.CountSentSince(ctx, accountID, now.Add(-time.Minute))
	if err != nil {
		return 0, err
	}
	perMinute := (ratePerHour + 59) / 60
	if sent >= int64(perMinute) {
		return time.Minute, nil
	}
	return 0, nil
}

// acquireByMinInterval 在低速率（<1 封/10 秒）时按「上次放行 + 最小间隔」平滑放行。
// 用 Redis `SetNX` 原子占位：先 NX 写 now；写成功即放行；写失败说明仍在间隔内，读旧值算等待。
// 键 TTL 取 2 倍间隔，避免占位永不过期把后续放行全堵死。
func (s *Service) acquireByMinInterval(ctx context.Context, accountID uint64, ratePerHour int, now time.Time) (time.Duration, error) {
	interval := time.Hour / time.Duration(ratePerHour)
	if interval < time.Second {
		interval = time.Second
	}
	if cache.IsInited() {
		if client, err := cache.GetRedis(); err == nil {
			key := fmt.Sprintf("mail:rate-last:%d", accountID)
			ok, serr := client.SetNX(ctx, key, now.Unix(), interval*2).Result()
			if serr == nil {
				if ok {
					return 0, nil
				}
				prev, gerr := client.Get(ctx, key).Int64()
				if gerr == nil && prev > 0 {
					if elapsed := now.Sub(time.Unix(prev, 0)); elapsed < interval {
						wait := interval - elapsed
						if wait < time.Second {
							wait = time.Second
						}
						return wait, nil
					}
					// 理论上 SetNX 已失败但旧值已过间隔（例如 TTL 精度）：直接刷新占位并放行。
					_ = client.Set(ctx, key, now.Unix(), interval*2).Err()
					return 0, nil
				}
				return time.Second, nil
			}
			logger.Scene("mail").With("account_id", accountID).Error(serr, "限速 Redis 不可用，降级为数据库最小间隔")
		}
	}
	return s.acquireByMinIntervalDB(ctx, accountID, ratePerHour, now)
}

// acquireByMinIntervalDB 是低速率的最小间隔判定（Redis 不可用时按最近一条 sent 日志）。
func (s *Service) acquireByMinIntervalDB(ctx context.Context, accountID uint64, ratePerHour int, now time.Time) (time.Duration, error) {
	interval := time.Hour / time.Duration(ratePerHour)
	if interval < time.Second {
		interval = time.Second
	}
	last, err := s.m.LastSentAtOfAccount(ctx, accountID)
	if err != nil || last.IsZero() {
		return 0, err
	}
	if elapsed := now.Sub(last); elapsed < interval {
		wait := interval - elapsed
		if wait < time.Second {
			wait = time.Second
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
	key := fmt.Sprintf("mail:rate:%d:%d", accountID, now.UTC().Truncate(rateSlotSeconds*time.Second).Unix())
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
