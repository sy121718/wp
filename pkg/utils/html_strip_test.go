package utils

import (
	"strings"
	"testing"
)

func TestStripHTMLRuntimeTags(t *testing.T) {
	in := `<html><head><style>.a{}</style></head><body><div>Hello</div><script src="/app.js"></script><noscript><p>Enable JS</p></noscript></body></html>`
	out := StripHTMLRuntimeTags(in)
	if strings.Contains(strings.ToLower(out), "<script") {
		t.Fatalf("expected <script> to be stripped: %s", out)
	}
	if strings.Contains(strings.ToLower(out), "<noscript") {
		t.Fatalf("expected <noscript> to be stripped: %s", out)
	}
	if !strings.Contains(out, "<style>.a{}</style>") || !strings.Contains(out, "<div>Hello</div>") {
		t.Fatalf("expected styles and body content preserved: %s", out)
	}
}
