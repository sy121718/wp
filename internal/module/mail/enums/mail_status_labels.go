package mailenums

var (
	TestSendFailedTemporary     = LabelPair{"mlTestTemporary", "测试邮件发送失败（可重试的临时故障），详情见服务端日志。"}
	TestSendFailedPermanent     = LabelPair{"mlTestPermanent", "测试邮件发送失败（被对方永久拒绝），详情见服务端日志。"}
	TestSendFailedConfiguration = LabelPair{"mlTestCfg", "测试邮件发送失败（配置问题，需人工处理），详情见服务端日志。"}
	TestSendFailedUnknown       = LabelPair{"mlTestUnknown", "测试邮件发送失败（未分类），详情见服务端日志。"}
)
