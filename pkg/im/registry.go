package im

import (
	"fmt"

	"go_wp/pkg/im/provider/dingtalk"
	"go_wp/pkg/im/provider/feishu"
	"go_wp/pkg/im/provider/wecombot"
)

// NewDriver 根据平台标识构造对应的 IM 长连接与发送驱动。
func NewDriver(cfg DriverConfig) (Driver, error) {
	switch cfg.Platform {
	case PlatformFeishu, PlatformLark:
		return feishu.New(cfg)
	case PlatformDingTalk:
		return dingtalk.New(cfg)
	case PlatformWeComBot:
		return wecombot.New(cfg)
	default:
		return nil, fmt.Errorf("im: 不支持的平台 %q", cfg.Platform)
	}
}

// SupportedPlatforms 返回当前支持的 IM 平台清单。
func SupportedPlatforms() []Platform {
	return []Platform{PlatformFeishu, PlatformLark, PlatformDingTalk, PlatformWeComBot}
}
