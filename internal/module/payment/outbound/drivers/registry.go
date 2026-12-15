// Package drivers 装配支付模块的内置网关。
package drivers

import (
	"strings"

	"go_wp/config"
	"go_wp/internal/module/payment/outbound"
	"go_wp/internal/module/payment/outbound/drivers/externalapp"
	"go_wp/internal/module/payment/outbound/drivers/mock"
	"go_wp/internal/module/payment/outbound/drivers/offline"
	"go_wp/internal/module/payment/outbound/drivers/paypal"
	"go_wp/internal/module/payment/outbound/drivers/stripe"
	"go_wp/internal/module/payment/outbound/drivers/wintopay"
)

// ModeAllowsMock 报告运行模式是否允许注册/启用 mock 支付驱动。
// release（生产）模式一律禁止：mock 是零金额/可伪造回调的测试驱动。
func ModeAllowsMock(mode string) bool {
	return !strings.EqualFold(strings.TrimSpace(mode), "release")
}

// AllForMode 按运行模式构造支付网关注册表；release 模式不注册 mock。
func AllForMode(mode string) map[string]outbound.Gateway {
	list := []outbound.Gateway{offline.BankTransfer(), offline.CashOnDelivery()}
	if ModeAllowsMock(mode) {
		list = append(list, mock.New())
	}
	list = append(list, externalapp.New(), stripe.Driver{}, paypal.New(), wintopay.Driver{}, wintopay.Driver{Card: true})
	registered := make(map[string]outbound.Gateway, len(list))
	for _, driver := range list {
		registered[driver.Driver()] = driver
	}
	return registered
}

// All 按当前配置模式构造独立的网关注册表（配置未初始化时按非 release 处理，仅测试场景）。
func All() map[string]outbound.Gateway {
	mode := ""
	if snap, err := config.Current(); err == nil && snap != nil {
		mode = snap.Server.Mode
	}
	return AllForMode(mode)
}
