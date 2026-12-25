package money

import (
	"math"
	"testing"
)

func TestFormatAudit(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0.00"},
		{math.Copysign(0, -1), "-0.00"},
		{1, "1.00"},
		{99, "99.00"},
		{99.5, "99.50"},
		{-1, "-1.00"},
		{-1234.567, "-1234.57"},
		{99.005, "99.00"},
		{0.005, "0.01"},
		{1e15, "1000000000000000.00"},
		{1e21, "1000000000000000000000.00"},
	}
	for _, c := range cases {
		if got := FormatAudit(c.in); got != c.want {
			t.Errorf("FormatAudit(%v) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestFormatYuan(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "-0"},
		{1, "1"},
		{99, "99"},
		{99.5, "99.5"},
		{99.05, "99.05"},
		{99.005, "99.005"},
		{-1, "-1"},
		{-1234.567, "-1234.567"},
		{0.1 + 0.2, "0.3"},
		{1e15, "1000000000000000"},
		{1e21, "1000000000000000000000"},
	}
	for _, c := range cases {
		if got := FormatYuan(c.in); got != c.want {
			t.Errorf("FormatYuan(%v) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestCentsToYuanText(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"},
		{1, "0.01"},
		{99, "0.99"},
		{100, "1"},
		{9950, "99.5"},
		{9999, "99.99"},
		{-1, "-0.01"},
		{-12345, "-123.45"},
		{100000000000, "1000000000"},
		{1000000000000000, "10000000000000"},
	}
	for _, c := range cases {
		got := CentsToYuanText(c.in)
		if got != c.want {
			t.Errorf("CentsToYuanText(%d) = %q，期望 %q", c.in, got, c.want)
		}
		if want := FormatYuan(float64(c.in) / 100); got != want {
			t.Errorf("CentsToYuanText(%d) = %q 与 FormatYuan 口径不一致（%q）", c.in, got, want)
		}
	}
	if got := CentsToYuanText(math.MinInt64); got != "-92233720368547758.08" {
		t.Errorf("CentsToYuanText(MinInt64) = %q, want -92233720368547758.08", got)
	}
}

func TestFormatCentsFixed(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0.00"},
		{1, "0.01"},
		{10, "0.10"},
		{100, "1.00"},
		{9950, "99.50"},
		{-1, "-0.01"},
		{-10, "-0.10"},
		{-12345, "-123.45"},
		{math.MaxInt64, "92233720368547758.07"},
		{math.MinInt64, "-92233720368547758.08"},
	}
	for _, c := range cases {
		if got := FormatCentsFixed(c.in); got != c.want {
			t.Errorf("FormatCentsFixed(%d) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestParseYuanToCents(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
		ok   bool
	}{
		{"100", 10000, true},
		{"19.5", 1950, true},
		{"19.99", 1999, true},
		{"92233720368547758.07", math.MaxInt64, true},
		{"92233720368547758.08", 0, false},
		{"184467440737095517", 0, false},
		{"0.05", 5, true},
		{" 0 ", 0, true},
		{"0.00", 0, true},
		{"", 0, false},
		{"-5", 0, false},
		{"+5", 0, false},
		{"12.345", 0, false},
		{"12.", 0, false},
		{"1.+5", 0, false},
		{".5", 0, false},
		{"1.2.3", 0, false},
		{"abc", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseYuanToCents(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseYuanToCents(%q) = (%d, %v), want (%d, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestYuanFloatToCentsChecked(t *testing.T) {
	cases := []struct {
		in   float64
		want int64
		ok   bool
	}{
		{0, 0, true},
		{19.99, 1999, true},
		{-12.345, -1235, true},
		{math.NaN(), 0, false},
		{math.Inf(1), 0, false},
		{math.Inf(-1), 0, false},
		{1e20, 0, false},
		{-1e20, 0, false},
		{float64(math.MaxInt64) / 100, 0, false},
	}
	for _, tc := range cases {
		got, ok := YuanFloatToCentsChecked(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("YuanFloatToCentsChecked(%v) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
