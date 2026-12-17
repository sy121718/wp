package readyz

// /readyz 是匿名探针：对外只回 ready / not_ready 与固定文案，
// 错误原文与内部模块积压明细只写日志。

import (
	"net/http"

	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// Handler 装配匿名就绪探针。dbReady 与 ready 决定就绪状态，
// backlog 只把观测明细写日志，任何内部细节都不进入响应。
func Handler(dbReady func() bool, ready func() error, backlog *Registry) func(*web.Ctx) {
	return func(c *web.Ctx) {
		if backlog != nil {
			backlog.Observe(c.Request().Context())
		}
		data := map[string]any{"status": "ready"}
		if dbReady != nil && !dbReady() {
			data["status"] = "not_ready"
			c.JSON(http.StatusServiceUnavailable, response.Response{
				Code:    http.StatusServiceUnavailable,
				Message: "数据库未就绪",
				Data:    data,
			})
			return
		}
		if ready != nil {
			if err := ready(); err != nil {
				logger.Scene("readyz").Error(err, "就绪检查未通过")
				data["status"] = "not_ready"
				c.JSON(http.StatusServiceUnavailable, response.Response{
					Code:    http.StatusServiceUnavailable,
					Message: "服务未就绪",
					Data:    data,
				})
				return
			}
		}
		c.JSON(http.StatusOK, response.Response{
			Code:    http.StatusOK,
			Message: "ok",
			Data:    data,
		})
	}
}
