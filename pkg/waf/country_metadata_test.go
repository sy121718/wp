package waf

import "testing"

func TestCountryMetadataOnlyAcceptsUppercaseAlpha2(t *testing.T) {
	for _, value := range []string{"CN", "GB", "HK", "", "cn", "C1", "USA", "../../private", "中国", "\x00A"} {
		want := ""
		if value == "CN" || value == "GB" || value == "HK" {
			want = value
		}
		got := cleanMetadata(Metadata{CountryCode: value})
		if got.CountryCode != want {
			t.Errorf("国家字段未收敛到两位大写代码: %q -> %q", value, got.CountryCode)
		}
	}
}
