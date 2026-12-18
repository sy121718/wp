package auth

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/cache"
	"go_wp/pkg/enums"
	"go_wp/pkg/logger"

	"github.com/redis/go-redis/v9"
)

const (
	ContextSessionRevokedKey = "auth_session_revoked"

	userSessionPrefix = "user:session:"
	userBlockedPrefix = "user:blocked:"
	onlinePrefix      = "online:"

	sessionIndexPrefix = "session:sid:"

	defaultSessionTTL = 24 * time.Hour

	defaultRememberMeTTL = 30 * 24 * time.Hour
	defaultOnlineTTL     = 5 * time.Minute

	onlineRefreshMaxTrack = 10000

	blockedTTL = 7 * 24 * time.Hour
)

type UserSession struct {
	ID        uint64 `json:"id"`
	SessionID string `json:"session_id"`
	Username  string `json:"username"`
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Status    int    `json:"status"`
	IsAdmin   int    `json:"is_admin"`
}

func sessionKey(userID uint64) string {
	return fmt.Sprintf("%s%d", userSessionPrefix, userID)
}

func blockedKey(userID uint64) string {
	return fmt.Sprintf("%s%d", userBlockedPrefix, userID)
}

func onlineKey(userID uint64) string {
	return fmt.Sprintf("%s%d", onlinePrefix, userID)
}

type SessionIndex struct {
	UserID   uint64 `json:"user_id"`
	IssuedAt int64  `json:"issued_at"`
}

func sessionIndexKey(sessionID string) string {
	return sessionIndexPrefix + sessionID
}

func SaveUserSession(ctx context.Context, session *UserSession, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}
	if err := cache.SetJSON(ctx, sessionKey(session.ID), session, ttl); err != nil {
		return err
	}
	if strings.TrimSpace(session.SessionID) == "" {

		logger.Scene("auth").With("user_id", session.ID).Warn("保存用户会话时缺少 SessionID：句柄索引未写入，该会话无法通过 cookie 认证")
		return nil
	}
	return cache.SetJSON(ctx, sessionIndexKey(session.SessionID), &SessionIndex{
		UserID:   session.ID,
		IssuedAt: time.Now().Unix(),
	}, ttl)
}

func GetSessionIndex(ctx context.Context, sessionID string) (*SessionIndex, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, nil
	}
	idx, err := cache.GetJSON[SessionIndex](ctx, sessionIndexKey(sessionID))
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &idx, nil
}

func DeleteSessionIndex(ctx context.Context, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	client, err := cache.GetRedis()
	if err != nil {
		return err
	}
	return client.Del(ctx, sessionIndexKey(sessionID)).Err()
}

func RefreshUserSession(ctx context.Context, session *UserSession) error {
	ttl, err := cache.TTL(ctx, sessionKey(session.ID))
	if err != nil || ttl <= 0 {
		ttl = defaultSessionTTL
	}
	return cache.SetJSON(ctx, sessionKey(session.ID), session, ttl)
}

func SessionTTLFor(rememberMe bool) time.Duration {
	if rememberMe {
		return defaultRememberMeTTL
	}
	return defaultSessionTTL
}

func GetUserSession(ctx context.Context, userID uint64) (*UserSession, error) {
	session, err := cache.GetJSON[UserSession](ctx, sessionKey(userID))
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func DeleteUserSession(ctx context.Context, userID uint64) error {
	client, err := cache.GetRedis()
	if err != nil {
		return err
	}
	return client.Del(ctx, sessionKey(userID), onlineKey(userID)).Err()
}

func RevokeUserSession(ctx context.Context, userID uint64) error {
	if err := BlockUser(ctx, userID, time.Now()); err != nil {
		return err
	}
	return DeleteUserSession(ctx, userID)
}

func BlockUser(ctx context.Context, userID uint64, blockedUntil time.Time) error {
	client, err := cache.GetRedis()
	if err != nil {
		return err
	}

	return client.Set(ctx, blockedKey(userID), blockedUntil.Unix(), blockedTTL).Err()
}

func UnblockUser(ctx context.Context, userID uint64) error {
	client, err := cache.GetRedis()
	if err != nil {
		return err
	}
	return client.Del(ctx, blockedKey(userID)).Err()
}

func IsBlocked(ctx context.Context, userID uint64, sessionIssuedAt int64) (bool, error) {
	client, err := cache.GetRedis()
	if err != nil {
		return false, err
	}

	blockedAt, err := client.Get(ctx, blockedKey(userID)).Int64()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if sessionIssuedAt > 0 && blockedAt > sessionIssuedAt {
		return true, nil
	}
	return false, nil
}

// VerifyCookieSession 在单次 MGet 往返内完成会话句柄索引、封禁时间戳与用户会话三重校验。
//
// 当 Cookie 已携带 HMAC 签名保护的 UserID 时，把原本每次请求的 3 次串行 Redis GET 合并为 1 次 MGet；
// 若旧 Cookie 未携带 UserID（0），自动回退为先取 SessionIndex、再单次 MGet(blocked, session)。
// 返回 failKey 非空表示鉴权拒绝原因（对应 pkg/enums 错误键）；err 非空表示底层缓存不可用。
func VerifyCookieSession(ctx context.Context, cs *CookieSession) (*UserSession, string, error) {
	if cs == nil || strings.TrimSpace(cs.SessionID) == "" {
		return nil, enums.ErrUnauthorized, nil
	}

	if cs.UserID > 0 {
		vals, err := cache.MGetBytes(ctx,
			sessionIndexKey(cs.SessionID),
			blockedKey(cs.UserID),
			sessionKey(cs.UserID),
		)
		if err != nil {
			return nil, enums.ErrAuthUnavailable, err
		}
		if len(vals) != 3 || len(vals[0]) == 0 {
			return nil, enums.ErrSessionExpired, nil
		}
		var idx SessionIndex
		if uerr := json.Unmarshal(vals[0], &idx); uerr != nil || idx.UserID == 0 || idx.UserID != cs.UserID {
			return nil, enums.ErrSessionExpired, nil
		}
		return finishSessionVerify(cs.SessionID, idx, vals[1], vals[2])
	}

	idx, err := GetSessionIndex(ctx, cs.SessionID)
	if err != nil {
		return nil, enums.ErrAuthUnavailable, err
	}
	if idx == nil || idx.UserID == 0 {
		return nil, enums.ErrSessionExpired, nil
	}
	vals, err := cache.MGetBytes(ctx, blockedKey(idx.UserID), sessionKey(idx.UserID))
	if err != nil {
		return nil, enums.ErrAuthUnavailable, err
	}
	if len(vals) != 2 {
		return nil, enums.ErrSessionExpired, nil
	}
	return finishSessionVerify(cs.SessionID, *idx, vals[0], vals[1])
}

func finishSessionVerify(sessionID string, idx SessionIndex, blockedRaw, sessionRaw []byte) (*UserSession, string, error) {
	if len(blockedRaw) > 0 {
		blockedAt, perr := strconv.ParseInt(strings.TrimSpace(string(blockedRaw)), 10, 64)
		if perr != nil {
			return nil, enums.ErrAuthUnavailable, perr
		}
		if idx.IssuedAt > 0 && blockedAt > idx.IssuedAt {
			return nil, enums.ErrForcedLogout, nil
		}
	}
	if len(sessionRaw) == 0 {
		return nil, enums.ErrSessionExpired, nil
	}
	var session UserSession
	if uerr := json.Unmarshal(sessionRaw, &session); uerr != nil || session.ID != idx.UserID || session.SessionID != sessionID {
		return nil, enums.ErrSessionExpired, nil
	}
	return &session, "", nil
}

var (
	onlineRefreshMu   sync.Mutex
	onlineLastRefresh = make(map[uint64]time.Time, 256)
)

func RefreshOnline(ctx context.Context, userID uint64, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = defaultOnlineTTL
	}
	minInterval := ttl / 3
	now := time.Now()
	onlineRefreshMu.Lock()
	if last, ok := onlineLastRefresh[userID]; ok && now.Sub(last) < minInterval {
		onlineRefreshMu.Unlock()
		return nil
	}
	if len(onlineLastRefresh) >= onlineRefreshMaxTrack {
		for id, t := range onlineLastRefresh {
			if now.Sub(t) >= ttl {
				delete(onlineLastRefresh, id)
			}
		}
	}
	if len(onlineLastRefresh) < onlineRefreshMaxTrack {
		onlineLastRefresh[userID] = now
	}
	onlineRefreshMu.Unlock()

	client, err := cache.GetRedis()
	if err != nil {
		return err
	}
	return client.Set(ctx, onlineKey(userID), "1", ttl).Err()
}
