package mailenums

import "strings"

var (
	AutomationStatusActive  = LabelPair{"mlAutoStActive", "启用中"}
	AutomationStatusPaused  = LabelPair{"mlAutoStPaused", "已暂停"}
	AutomationStatusDraft   = LabelPair{"mlAutoStDraft", "草稿"}
	AutomationStatusUnknown = LabelPair{"mlAutoStUnknown", "未知状态"}
)

const AutomationStatusChanged = "mlAutoStChanged"

const AutomationStatusChangedFallback = "状态已更新为 {status}。"

func AutomationStatusLabel(status string) LabelPair {
	switch strings.TrimSpace(status) {
	case "active":
		return AutomationStatusActive
	case "paused":
		return AutomationStatusPaused
	case "draft":
		return AutomationStatusDraft
	default:
		return AutomationStatusUnknown
	}
}

var (
	TestSendFailedTemporary     = LabelPair{"mlTestTemporary", "测试邮件发送失败（可重试的临时故障），详情见服务端日志。"}
	TestSendFailedPermanent     = LabelPair{"mlTestPermanent", "测试邮件发送失败（被对方永久拒绝），详情见服务端日志。"}
	TestSendFailedConfiguration = LabelPair{"mlTestCfg", "测试邮件发送失败（配置问题，需人工处理），详情见服务端日志。"}
	TestSendFailedUnknown       = LabelPair{"mlTestUnknown", "测试邮件发送失败（未分类），详情见服务端日志。"}
)
