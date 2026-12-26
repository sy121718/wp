package sysconfighttp

import (
	"context"
	"errors"
	"path/filepath"

	"go_wp/internal/middleware/builtin"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	"go_wp/pkg/auth"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/web"
)

// DiagnosticsPage 渲染运行期指标快照；未接线的组件显示 not_enabled。
func (h *AdminHandle) DiagnosticsPage(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	resp := (*sysconfigdto.DiagnosticsPageResp)(nil)
	if h.diag != nil {
		resp = h.diag.Snapshot(ctx)
	}
	if resp == nil {
		resp = &sysconfigdto.DiagnosticsPageResp{}
	}

	return resp, nil
}

// DiagnosticsCapture 供超管手动触发一次受冷却保护的 FlightRecorder trace 抓拍。
//
// 只返回抓拍文件名（不回传绝对路径或二进制 trace 内容），冷却窗口内返回 429。
func (h *AdminHandle) DiagnosticsCapture(c *web.Ctx) (any, error) {
	snapshot, err := h.runDiagnosticsCapture(c)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"snapshot": snapshot,
	}, nil
}

func (h *AdminHandle) runDiagnosticsCapture(c *web.Ctx) (string, error) {
	ctx := c.Request().Context()
	uid := builtin.CurrentUserID(c)
	isSuper, err := h.isSuperAdmin(ctx, uid)
	if uid == 0 || err != nil || !isSuper {
		return "", sysconfigenums.Err(sysconfigenums.ErrDiagSuperOnly)
	}
	if h.captureTrace == nil {
		return "", sysconfigenums.Err(sysconfigenums.ErrDiagDisabled)
	}
	path, cerr := h.captureTrace("superadmin")
	if cerr != nil {
		switch {
		case errors.Is(cerr, lifecycle.ErrFlightRecorderCooldown):
			return "", sysconfigenums.Err(sysconfigenums.ErrDiagCooldown)
		case errors.Is(cerr, lifecycle.ErrFlightRecorderDisabled):
			return "", sysconfigenums.Err(sysconfigenums.ErrDiagDisabled)
		default:
			return "", sysconfigenums.Err(sysconfigenums.ErrDiagFailed)
		}
	}
	return filepath.Base(path), nil
}

func (h *AdminHandle) isSuperAdmin(ctx context.Context, uid uint64) (bool, error) {
	if uid == 0 {
		return false, nil
	}
	if h != nil && h.superAdminChecker != nil {
		return h.superAdminChecker(ctx, uid)
	}
	sess, err := auth.GetUserSession(ctx, uid)
	if err != nil {
		return false, err
	}
	return sess != nil && sess.IsAdmin == 1, nil
}
