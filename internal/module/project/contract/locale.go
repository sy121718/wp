package projectcontract

import (
	"context"
	"strings"

	"go_wp/pkg/i18n"
)

// SiteLangModeReader 是实际语言 URL 方案的窄只读口。
type SiteLangModeReader interface {
	SiteLangURLMode(context.Context, string) (string, error)
}

// DefaultLocale 返回工程的默认语言；工程读口不可用或未配置时退回系统默认。
//
// 这是纯读站点设置的语义，业务模块（如商品公开目录）与构建期都直接调用，
// 不经过发布编译层，避免业务模块反向依赖构建期代码。
func DefaultLocale(ctx context.Context, project ProjectReader, projectID string) string {
	if project != nil && strings.TrimSpace(projectID) != "" {
		if d, err := project.DefaultLocale(ctx, projectID); err == nil && d != "" {
			return d
		}
	}
	return i18n.GetDefaultLang()
}
