package productkit

import "testing"

func TestVariantComparePriceUsesExactCents(t *testing.T) {
	for _, tt := range []struct{ price, compare, want string }{
		{"10.00", "10", ""}, {"10", "9.99", ""}, {"0", "0.01", "0.01"},
		{"900719925474099.10", "900719925474099.11", "900719925474099.11"},
		{"bad", "20", ""}, {"10", "20oops", ""}, {"1", "92233720368547758.08", ""},
	} {
		raw := `[{"id":"v","enabled":true,"price":"` + tt.price + `","comparePrice":"` + tt.compare + `"}]`
		rows := ParseVariantOptions(raw, nil, "¥", "p", "zh-CN")
		display := tt.want
		if display != "" {
			display = "¥" + display
		}
		if len(rows) != 1 || rows[0].RawComparePrice != tt.want || rows[0].ComparePrice != display {
			t.Errorf("售价 %s，划线价 %s，期望 %q，实际 %+v", tt.price, tt.compare, display, rows)
		}
	}
}
