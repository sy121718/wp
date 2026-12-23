package fxservice

import (
	"context"
	"testing"

	fxenums "go_wp/internal/module/fx/enums"
)

func TestValidateRateStrictNumeric18_8(t *testing.T) {
	valid := map[string]string{
		"7":                   "7",
		"7.10":                "7.1",
		"007.5000":            "7.5",
		"0.00000001":          "0.00000001",
		"9999999999.99999999": "9999999999.99999999",
	}
	for in, want := range valid {
		got, err := validateRate(in)
		if err != nil {
			t.Errorf("validateRate(%q) 不应报错: %v", in, err)
		} else if got != want {
			t.Errorf("validateRate(%q) = %q，期望 %q", in, got, want)
		}
	}
	invalid := []string{
		"",
		"0",
		"0.00000000",
		"-1",
		"+1",
		"1/3",
		"1e-5",
		"1.123456789", // 超过 8 位小数
		"0.000000001", // 会舍入为 0
		"10000000000", // 超过 10 位整数
		"7.",
		".5",
		"1..2",
		"abc",
	}
	for _, in := range invalid {
		if got, err := validateRate(in); err == nil {
			t.Errorf("validateRate(%q) 应被拒绝，实际返回 %q", in, got)
		} else if err.Error() != fxenums.ErrRateInvalid {
			t.Errorf("validateRate(%q) 错误应为 ErrRateInvalid，实际 %v", in, err)
		}
	}
}

func TestRateFormDataPreservesBase(t *testing.T) {
	svc := &Service{defaultBase: "CNY"}
	resp, err := svc.RateFormData(context.Background(), "p-1", "EUR", "GBP")
	if err != nil {
		t.Fatalf("RateFormData failed: %v", err)
	}
	if resp.Base != "EUR" || resp.Quote != "GBP" {
		t.Fatalf("应保留查询参数 base/quote (EUR/GBP)，实际 %s/%s", resp.Base, resp.Quote)
	}
}
