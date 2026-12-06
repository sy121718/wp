package sysconfighttp

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"

	"go_wp/internal/middleware/builtin"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

// DiagnosticsPageTemplate 是只读诊断页模板。
const DiagnosticsPageTemplate = "admin/system/diagnostics"

// DiagnosticsPage 渲染运行期指标快照；未接线的组件显示 not_enabled。
func (h *AdminHandle) DiagnosticsPage(c *web.Ctx) {
	resp := (*sysconfigdto.DiagnosticsPageResp)(nil)
	if h.diag != nil {
		resp = h.diag.Snapshot(c.Request().Context())
	}
	if resp == nil {
		resp = &sysconfigdto.DiagnosticsPageResp{}
	}
	pageview.RenderPage(c, DiagnosticsPageTemplate, resp)
}

// DiagnosticsCapture 供超管手动触发一次受冷却保护的 FlightRecorder trace 抓拍。
//
// 只返回抓拍文件名（不回传绝对路径或二进制 trace 内容），冷却窗口内返回 429。
func (h *AdminHandle) DiagnosticsCapture(c *web.Ctx) {
	ctx := c.Request().Context()
	uid := builtin.CurrentUserID(c)
	roles, err := actor.RoleCodes(ctx, strconv.FormatUint(uint64(uid), 10))
	if uid == 0 || err != nil || !hasRoleCode(roles, "superadmin") {
		c.JSON(http.StatusForbidden, response.Response{Code: http.StatusForbidden, Message: "仅超级管理员可手动触发黑匣子抓拍"})
		return
	}
	if h.captureTrace == nil {
		c.JSON(http.StatusServiceUnavailable, response.Response{Code: http.StatusServiceUnavailable, Message: "FlightRecorder 未启用"})
		return
	}
	path, cerr := h.captureTrace("superadmin")
	if cerr != nil {
		switch {
		case errors.Is(cerr, lifecycle.ErrFlightRecorderCooldown):
			c.JSON(http.StatusTooManyRequests, response.Response{Code: http.StatusTooManyRequests, Message: "黑匣子抓拍冷却中，请稍后再试"})
		case errors.Is(cerr, lifecycle.ErrFlightRecorderDisabled):
			c.JSON(http.StatusServiceUnavailable, response.Response{Code: http.StatusServiceUnavailable, Message: "FlightRecorder 未启用"})
		default:
			c.JSON(http.StatusInternalServerError, response.Response{Code: http.StatusInternalServerError, Message: "黑匣子抓拍失败"})
		}
		return
	}
	response.Success(c, map[string]any{
		"snapshot": filepath.Base(path),
	})
}

func hasRoleCode(codes []string, target string) bool {
	for _, code := range codes {
		if code == target {
			return true
		}
	}
	return false
}
