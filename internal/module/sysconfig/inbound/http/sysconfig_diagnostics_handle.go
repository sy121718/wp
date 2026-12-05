package sysconfighttp

import (
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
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
