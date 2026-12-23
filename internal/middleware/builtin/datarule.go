package builtin

import (
	"context"
	"net/http"
	"strconv"

	"go_wp/pkg/auth"
	"go_wp/pkg/casbin"
	"go_wp/pkg/datarule"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func DataRuleContextMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		userIDVal, exists := c.Get("user_id")
		if !exists {
			c.Next()
			return
		}
		userID, ok := parseContextUserID(userIDVal)
		if !ok || userID == 0 {
			c.Next()
			return
		}

		session, err := auth.GetUserSession(c.Request().Context(), userID)
		if err != nil || session == nil {
			logger.Scene("middleware").With("user_id", userID).With("err", err).Warn("会话读取失败，数据规则拒绝放行（fail-closed）")
			view.FailStatus(c, http.StatusServiceUnavailable, "datarule", facing.New(enums.ErrAuthUnavailable))
			c.Abort()
			return
		}

		roleCodes, roleErr := casbin.GetRoleCodesByUserID(strconv.FormatUint(userID, 10))
		if roleErr != nil {
			logger.Scene("middleware").With("user_id", userID).With("err", roleErr).Warn("角色读取失败，数据规则拒绝放行（fail-closed）")
			view.FailStatus(c, http.StatusServiceUnavailable, "datarule", facing.New(enums.ErrAuthUnavailable))
			c.Abort()
			return
		}

		uc := &datarule.UserContext{
			UserID:  userID,
			IsAdmin: session.IsAdmin,
			Roles:   roleCodes,
		}

		ctx := context.WithValue(c.Request().Context(), datarule.UserContextKey{}, uc)
		c.SetRequest(c.Request().WithContext(ctx))

		c.Next()
	}
}

func parseContextUserID(v any) (uint64, bool) {
	switch id := v.(type) {
	case int64:
		if id <= 0 {
			return 0, false
		}
		return uint64(id), true
	case uint64:
		return id, id > 0
	case int:
		if id <= 0 {
			return 0, false
		}
		return uint64(id), true
	default:
		return 0, false
	}
}
