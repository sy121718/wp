package paymentservice

import (
	"testing"

	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound/drivers"
)

func TestReleaseModeDoesNotRegisterMockDriver(t *testing.T) {
	if _, ok := drivers.AllForMode("release")["mock"]; ok {
		t.Fatal("release 模式不得注册 mock 支付驱动")
	}
	if _, ok := drivers.AllForMode("DEBUG")["mock"]; !ok {
		t.Fatal("非 release 模式应保留 mock 驱动供开发/测试")
	}
	if drivers.ModeAllowsMock("release") || drivers.ModeAllowsMock(" Release ") {
		t.Fatal("release 模式必须判定为禁止 mock")
	}
}

func TestMockSigningKeyHasNoWeakFallback(t *testing.T) {
	s := &Service{}
	if got := s.mockSigningKey(model.Channel{ProjectID: "p1", ID: "c1"}); got != "" {
		t.Fatalf("未配置密钥时不得使用硬编码弱回退签名，实际 %q", got)
	}
	if got := (&Service{secret: "strong-secret"}).mockSigningKey(model.Channel{ProjectID: "p1", ID: "c1"}); got == "" {
		t.Fatal("已配置密钥时应能派生 mock 签名")
	}
}
