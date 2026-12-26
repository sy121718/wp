package mailenums

import (
	"go_wp/pkg/facing"
	"go_wp/pkg/mailer"
	"net/http"
	"testing"
)

func TestTestSendFailedLabels(t *testing.T) {
	cases := []struct {
		kind          string
		key, fallback string
	}{
		{string(mailer.KindTemporary), "mlTestTemporary", "测试邮件发送失败（可重试的临时故障），详情见服务端日志。"},
		{string(mailer.KindPermanent), "mlTestPermanent", "测试邮件发送失败（被对方永久拒绝），详情见服务端日志。"},
		{string(mailer.KindConfiguration), "mlTestCfg", "测试邮件发送失败（配置问题，需人工处理），详情见服务端日志。"},
		{"unknown", "mlTestUnknown", "测试邮件发送失败（未分类），详情见服务端日志。"},
	}
	for _, tc := range cases {
		err := TestSendFailure(tc.kind)
		got, ok := facing.FactOf(err)
		status, _ := facing.StatusOf(err)
		if !ok || status != http.StatusBadRequest || got.Key != tc.key || got.Fallback != tc.fallback {
			t.Errorf("发送失败标签 = (%q, %q)，期望 (%q, %q)",
				got.Key, got.Fallback, tc.key, tc.fallback)
		}
	}
}
