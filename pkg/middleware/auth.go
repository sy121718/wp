package middleware

import (
	"go_wp/pkg/auth"
	"go_wp/pkg/enums"
	"go_wp/pkg/logger"
	"go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

func SessionAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		cs, err := auth.GetCookieSession(c)
		if err != nil || cs == nil || cs.SessionID == "" {
			if err != nil {
				logger.Scene("middleware").With("reason", "会话读取失败").With("err", err).Warn("认证失败")
			}
			respondAuthFailure(c, enums.ErrUnauthorized)
			c.Abort()
			return
		}

		session, failKey, verr := auth.VerifyCookieSession(c.Request.Context(), cs)
		if verr != nil {
			respondAuthFailure(c, enums.ErrAuthUnavailable)
			c.Abort()
			return
		}
		if failKey != "" || session == nil {
			switch failKey {
			case enums.ErrForcedLogout:
				logger.Scene("middleware").With("reason", "账号被封禁下线").Warn("认证失败")
			default:
				logger.Scene("middleware").With("reason", "会话句柄无效或已失效").Warn("认证失败")
			}
			respondAuthFailure(c, failKey)
			c.Abort()
			return
		}

		c.Set("user_id", int64(session.ID))
		c.Set(view.UserNameKey, session.Username)
		c.Set(view.UserDisplayNameKey, session.Name)
		c.Set(view.UserEmailKey, session.Email)
		c.Set(view.UserAvatarKey, session.Avatar)
		c.Next()

		if c.GetBool(auth.ContextSessionRevokedKey) {
			return
		}

		if err := auth.RefreshOnline(c.Request.Context(), session.ID, 0); err != nil {
			logger.Scene("middleware").With("err", err).Warn("刷新在线心跳失败")
		}
	}
}

func respondAuthFailure(c *gin.Context, key string) {
	c.Header("Cache-Control", "no-store")
	view.FailScene(c, "middleware", enums.AuthError(key))
}
