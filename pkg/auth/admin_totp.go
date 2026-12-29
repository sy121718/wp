package auth

import (
	"context"
	"encoding/base32"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"

	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

// AdminTOTP 在主凭据验证后执行。绑定随进程启动载入，Redis 仅保存已消费时间步与失败计数。
type AdminTOTP struct {
	secrets map[uint64]string
	client  redis.UniversalClient
}

// NewAdminTOTP 只有未配置时关闭。启用后没有绑定的账号也不能仅凭密码登录。
func NewAdminTOTP(secretsJSON string, client redis.UniversalClient) (*AdminTOTP, error) {
	if secretsJSON == "" {
		return nil, nil
	}
	if client == nil {
		return nil, errors.New("管理员动态码需要 Redis")
	}
	// Valid 使用严格 JSON 规则，拒绝重复成员。禁止在错误中包含输入、解析错误或密钥。
	input := []byte(secretsJSON)
	var entries map[string]string
	if !json.Valid(input) || json.Unmarshal(input, &entries) != nil || len(entries) == 0 {
		return nil, errors.New("管理员动态码绑定必须是非空且无重复成员的 JSON 对象")
	}
	t := &AdminTOTP{client: client, secrets: make(map[uint64]string, len(entries))}
	seen := make(map[string]bool, len(entries))
	encoding := base32.StdEncoding.WithPadding(base32.NoPadding)
	for key, secret := range entries {
		id, err := strconv.ParseUint(key, 10, 64)
		if err != nil || id == 0 || strconv.FormatUint(id, 10) != key {
			return nil, errors.New("管理员动态码绑定需要规范的正整数账号 ID")
		}
		secret = strings.ToUpper(secret)
		raw, err := encoding.DecodeString(secret)
		if err != nil || len(raw) < 20 || len(raw) > 64 || encoding.EncodeToString(raw) != secret || seen[secret] || secret == strings.Repeat(secret[:1], len(secret)) {
			return nil, errors.New("管理员动态码密钥必须是独立的 20 至 64 字节随机值，使用无填充 Base32")
		}
		seen[secret] = true
		t.secrets[id] = secret
	}
	return t, nil
}

// 同一账号的键放在同一 Redis Cluster 哈希槽。一次原子操作同时限制失败次数、
// 消费新时间步并拒绝回放。首次失败后 60 秒内最多 5 次，不因后续请求延长锁定。
// 已消费时间步保留 120 秒，覆盖前后各一个时间步的有效期。
const consumeAdminStep = `
local failures = tonumber(redis.call("GET", KEYS[1]) or "0")
if failures >= 5 then return 0 end
local prev = tonumber(redis.call("GET", KEYS[2]) or "0")
local step = tonumber(ARGV[1])
if step <= prev then
  if redis.call("INCR", KEYS[1]) == 1 then redis.call("EXPIRE", KEYS[1], 60) end
  return 0
end
redis.call("SET", KEYS[2], ARGV[1], "EX", 120)
redis.call("DEL", KEYS[1])
return 1
`

func (t *AdminTOTP) Verify(ctx context.Context, adminID uint64, code string) error {
	return t.verifyAt(ctx, adminID, code, time.Now())
}

func (t *AdminTOTP) verifyAt(ctx context.Context, adminID uint64, code string, now time.Time) error {
	invalid := facing.WithStatus(facing.New("secOtpInvalid"), http.StatusUnauthorized)
	if !t.Has(adminID) {
		return invalid
	}
	busy := facing.WithStatus(facing.New("secOtpBusy"), http.StatusServiceUnavailable)
	var step int64
	if len(code) == 6 && strings.Trim(code, "0123456789") == "" {
		opts := totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}
		for _, offset := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
			at := now.Add(offset)
			ok, err := totp.ValidateCustom(code, t.secrets[adminID], at, opts)
			if err != nil {
				return busy
			}
			if ok {
				step = at.Unix() / 30
			}
		}
	}
	prefix := "user:totp:{" + strconv.FormatUint(adminID, 10) + "}:"
	ctx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	accepted, err := t.client.Eval(ctx, consumeAdminStep, []string{prefix + "fail", prefix + "step"}, step).Int()
	if err != nil || ctx.Err() != nil {
		return busy
	}
	if accepted != 1 {
		return invalid
	}
	return nil
}

// Has 仅用于启动期确认存在可用的绑定，不暴露密钥或绑定列表。
func (t *AdminTOTP) Has(adminID uint64) bool { return t != nil && t.secrets[adminID] != "" }
