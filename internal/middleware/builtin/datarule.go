package builtin

import (
	"context"
	"strconv"

	"go_wp/pkg/auth"
	"go_wp/pkg/casbin"
	"go_wp/pkg/datarule"
	"go_wp/pkg/logger"

	"github.com/gin-gonic/gin"
)

func DataRuleContextMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		userIDVal, exists := c.Get("user_id")
		if !exists {
			c.Next()
			return
		}
		userID := uint64(userIDVal.(int64))
		if userID == 0 {
			c.Next()
			return
		}

		session, err := auth.GetUserSession(c.Request.Context(), userID)
		if err != nil || session == nil {
			logger.Scene("middleware").With("user_id", userID).With("err", err).Warn("会话读取失败，数据规则降级")
			c.Next()
			return
		}

		roleCodes, roleErr := casbin.GetRoleCodesByUserID(strconv.FormatUint(userID, 10))
		if roleErr != nil {
			logger.Scene("middleware").With("user_id", userID).With("err", roleErr).Warn("角色读取失败，数据规则降级")
		}

		uc := &datarule.UserContext{
			UserID:  userID,
			IsAdmin: session.IsAdmin,
			Roles:   roleCodes,
		}

		ctx := context.WithValue(c.Request.Context(), datarule.UserContextKey{}, uc)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}
