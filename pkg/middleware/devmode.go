package middleware

import (
	"os"
	"strings"
)

// DevMode 报告当前进程是否按开发/测试模式运行。
//
// 显式配置而不是读框架的运行模式：生产环境缺省是「非开发」，
// 需要调试能力时用环境变量打开，不会因为忘改模式而把调试行为带上生产。
func DevMode() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GOWP_ENV"))) {
	case "dev", "development", "test", "local":
		return true
	}
	return DebugHeadersEnabled()
}
