package imagelens

import (
	"testing"

	"go_wp/pkg/builder/core"
)

func TestImageAndZoom(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"src":"https://example.org/detail.jpg","zoom":250}`, true},
		{`{"src":"javascript:alert(1)","zoom":250}`, false},
		{`{"src":"https://example.org/detail.jpg","zoom":1000}`, false},
		{`{}`, false},
	} {
		err := Widget.Validate(&core.Node{ID: "lens", Type: Type, Props: []byte(tc.raw)}, map[string]bool{})
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v", tc.raw, err)
		}
	}
	if BuildView(&Props{Src: "data:image/png,evil"}).Src != "" {
		t.Fatal("渲染不应透传不安全的图片")
	}
}
