package sitehttps

import (
	"strings"
	"sync/atomic"
)

// Config 声明站点对外协议配置。
// Enabled 为 nil 时按 Mode 推导：release -> true，其余 -> false。
type Config struct {
	Enabled *bool  `yaml:"site_https"`
	Mode    string `yaml:"mode"`
}

var current atomic.Pointer[Config]

func Init(c Config) {
	cp := c
	if c.Enabled != nil {
		b := *c.Enabled
		cp.Enabled = &b
	}
	current.Store(&cp)
}

func Enabled() bool {
	c := current.Load()
	if c == nil {
		// 没有配置时不假装知道运行模式：宁可不强制 HTTPS，也不在开发机上加一道
		// 连不上服务器的重定向。
		return false
	}
	if c.Enabled != nil {
		return *c.Enabled
	}
	return strings.EqualFold(strings.TrimSpace(c.Mode), "release")
}

func ResetForTest() {
	current.Store(nil)
}
