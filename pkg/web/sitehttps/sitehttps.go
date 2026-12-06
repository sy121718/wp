package sitehttps

import (
	"strings"

	"github.com/spf13/viper"
)

const siteHTTPSKey = "server.site_https"

var (
	cfg *viper.Viper
)

func Init(v *viper.Viper) {
	cfg = v
}

func Enabled() bool {
	if cfg == nil {

		// 没有配置时不假装知道运行模式：宁可不强制 HTTPS，也不在开发机上加一道
		// 连不上服务器的重定向。
		return false
	}
	if cfg.IsSet(siteHTTPSKey) {
		return cfg.GetBool(siteHTTPSKey)
	}
	return strings.EqualFold(strings.TrimSpace(cfg.GetString("server.mode")), "release")
}

func ResetForTest() {
	cfg = nil
}
