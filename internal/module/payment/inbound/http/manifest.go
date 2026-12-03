package paymenthttp

import "go_wp/pkg/modulekit"

// Manifest 登记支付模块独享的数据库表与词条。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "payment", Tables: []string{"payment_channels", "payment_transactions", "payment_webhook_logs"}, I18nShards: []string{"payment"}}
}

// ModuleManifest 交付支付模块的装配声明。
func (*PaymentModule) ModuleManifest() modulekit.Manifest { return Manifest() }
