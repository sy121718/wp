package sysconfighttp

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"

	"go_wp/internal/middleware/builtin"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	"go_wp/pkg/facing"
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
	snapshot, err := h.runDiagnosticsCapture(c)
	if err != nil {
		pageview.FailScene(c, "sysconfig", err)
		return
	}
	response.Success(c, map[string]any{
		"snapshot": snapshot,
	})
}

func (h *AdminHandle) runDiagnosticsCapture(c *web.Ctx) (string, error) {
	ctx := c.Request().Context()
	uid := builtin.CurrentUserID(c)
	roles, err := actor.RoleCodes(ctx, strconv.FormatUint(uint64(uid), 10))
	if uid == 0 || err != nil || !hasRoleCode(roles, "superadmin") {
		return "", facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrDiagSuperOnly), http.StatusForbidden)
	}
	if h.captureTrace == nil {
		return "", facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrDiagDisabled), http.StatusServiceUnavailable)
	}
	path, cerr := h.captureTrace("superadmin")
	if cerr != nil {
		switch {
		case errors.Is(cerr, lifecycle.ErrFlightRecorderCooldown):
			return "", facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrDiagCooldown), http.StatusTooManyRequests)
		case errors.Is(cerr, lifecycle.ErrFlightRecorderDisabled):
			return "", facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrDiagDisabled), http.StatusServiceUnavailable)
		default:
			return "", facing.WithStatus(sysconfigenums.Err(sysconfigenums.ErrDiagFailed), http.StatusInternalServerError)
		}
	}
	return filepath.Base(path), nil
}

func hasRoleCode(codes []string, target string) bool {
	for _, code := range codes {
		if code == target {
			return true
		}
	}
	return false
}
