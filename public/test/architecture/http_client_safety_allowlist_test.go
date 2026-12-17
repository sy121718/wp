package architecture

// transportAllowance 是自定义 http.Transport 的显式白名单条目。
//
// 只减不增：凡是能用 httpclient.NewSafeTransport(...) 的场景一律不得登记到这里。
// 新增条目必须在 PR 描述里说明为什么不能用 NewSafeTransport，并补对应的 SSRF 回归测试。
//
// 每项字段：
//   - File：构造 http.Transport 的非测试源码路径（仓库相对路径，正斜杠）
//   - Constructor：该文件内构造 Transport 的构造函数名
//   - Reason：一句话说明为什么需要自定义 Transport（以及它如何等价保证 SSRF 防护）
//   - RegressionFile / RegressionTest：对应的 SSRF 回归测试文件与测试函数名，必须真实存在
type transportAllowance struct {
	File           string
	Constructor    string
	Reason         string
	RegressionFile string
	RegressionTest string
}

// customTransportAllowance 当前仅有的三处自定义 Transport。
// 三者都在拨号阶段先解析域名、逐 IP 经 ssrf.IsForbiddenIP 校验后再直拨已校验 IP，
// 与 httpclient.NewSafeTransport 的安全拨号等价，因此不放开其它自定义 Transport。
var customTransportAllowance = []transportAllowance{
	{
		File:           "internal/module/webhook/service/webhook_delivery.go",
		Constructor:    "newWebhookClient",
		Reason:         "webhook 投递需要自定义 TLS 下限 TLS1.2 与独立的拨号/握手超时；DialContext 指向 dialWebhookContext，解析域名后逐 IP 经 ssrf.IsForbiddenIP 校验再直拨已校验 IP。",
		RegressionFile: "internal/module/webhook/service/dial_ssrf_test.go",
		RegressionTest: "TestWebhookTransportRejectsDNSRebinding",
	},
	{
		File:           "internal/module/ai/service/ai_service.go",
		Constructor:    "newAIClient",
		Reason:         "AI 供应商调用需要自定义 TLS 下限 TLS1.2 与独立的拨号/握手超时；DialContext 指向 dialAIContext，解析域名后逐 IP 经 ssrf.IsForbiddenIP 校验再直拨已校验 IP。",
		RegressionFile: "internal/module/ai/service/ai_transport_ssrf_test.go",
		RegressionTest: "TestAITransportRejectsDNSRebinding",
	},
	{
		File:           "internal/module/payment/outbound/drivers/externalapp/externalapp.go",
		Constructor:    "New",
		Reason:         "外部支付应用驱动需要自定义 5 秒拨号/握手超时与 30 秒空闲连接回收；内联 DialContext 解析域名后逐 IP 经 ssrf.IsForbiddenIP 校验再直拨已校验 IP。",
		RegressionFile: "internal/module/payment/outbound/drivers/externalapp/externalapp_test.go",
		RegressionTest: "TestTransportRejectsForbiddenIP",
	},
}
