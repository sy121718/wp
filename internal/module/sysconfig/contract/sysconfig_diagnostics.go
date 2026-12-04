package sysconfigcontract

import (
	"context"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
)

// DiagnosticsReader 是后台诊断页的只读指标来源。
//
// 实现归组合根接线（运行期指标不属于任何业务模块）；未接线时页面显示
// not_enabled，不报错。
type DiagnosticsReader interface {
	Snapshot(ctx context.Context) *sysconfigdto.DiagnosticsPageResp
}
