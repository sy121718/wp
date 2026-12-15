// Package drivers 装配支付模块的内置网关。
package drivers

import (
	"go_wp/internal/module/payment/outbound"
	"go_wp/internal/module/payment/outbound/drivers/externalapp"
	"go_wp/internal/module/payment/outbound/drivers/mock"
	"go_wp/internal/module/payment/outbound/drivers/offline"
	"go_wp/internal/module/payment/outbound/drivers/paypal"
	"go_wp/internal/module/payment/outbound/drivers/stripe"
	"go_wp/internal/module/payment/outbound/drivers/wintopay"
)

// All 为当前支付模块构造独立的网关注册表。
func All() map[string]outbound.Gateway {
	registered := make(map[string]outbound.Gateway)
	for _, driver := range []outbound.Gateway{offline.BankTransfer(), offline.CashOnDelivery(), mock.New(), externalapp.New(), stripe.Driver{}, paypal.New(), wintopay.Driver{}, wintopay.Driver{Card: true}} {
		registered[driver.Driver()] = driver
	}
	return registered
}
