package mailenums

import "testing"

func TestTestSendFailedLabels(t *testing.T) {
	cases := []struct {
		got           LabelPair
		key, fallback string
	}{
		{TestSendFailedTemporary, "mlTestTemporary", "测试邮件发送失败（可重试的临时故障），详情见服务端日志。"},
		{TestSendFailedPermanent, "mlTestPermanent", "测试邮件发送失败（被对方永久拒绝），详情见服务端日志。"},
		{TestSendFailedConfiguration, "mlTestCfg", "测试邮件发送失败（配置问题，需人工处理），详情见服务端日志。"},
		{TestSendFailedUnknown, "mlTestUnknown", "测试邮件发送失败（未分类），详情见服务端日志。"},
	}
	for _, tc := range cases {
		if tc.got.Key != tc.key || tc.got.Fallback != tc.fallback {
			t.Errorf("发送失败标签 = (%q, %q)，期望 (%q, %q)",
				tc.got.Key, tc.got.Fallback, tc.key, tc.fallback)
		}
	}
}
