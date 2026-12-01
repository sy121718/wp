package mailservice

import "testing"

func TestIsBotOpenTable(t *testing.T) {
	cases := map[string]bool{
		"GoogleImageProxy":            true,
		"Mozilla/5.0 (ggpht.com)":     true,
		"Barracuda Sentinel":          true,
		"Apple Mail Privacy Proxy":    true,
		"Mozilla/5.0 (Windows NT 10)": false,
		"":                            true,
	}
	for ua, want := range cases {
		if got := IsBotOpen(ua); got != want {
			t.Fatalf("IsBotOpen(%q)=%v want %v", ua, got, want)
		}
	}
}

func TestIsBotClickTable(t *testing.T) {
	cases := []struct {
		ua   string
		secs int64
		want bool
	}{
		{"Mozilla/5.0", 10, false},
		{"Mozilla/5.0", 1, true},
		{"Mozilla/5.0", 3, false},
		{"GoogleImageProxy", 10, true},
		{"Mozilla/5.0", -1, false},
	}
	for _, c := range cases {
		if got := IsBotClick(c.ua, c.secs); got != c.want {
			t.Fatalf("IsBotClick(%q,%d)=%v want %v", c.ua, c.secs, got, c.want)
		}
	}
}
