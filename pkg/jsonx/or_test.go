package jsonx_test

import (
	"testing"

	"go_wp/pkg/jsonx"
)

func TestOr(t *testing.T) {
	if got := string(jsonx.Or(nil, "{}")); got != "{}" {
		t.Fatalf("Or(nil)=%q, want {}", got)
	}
	raw := jsonx.RawMessage(`{"a":1}`)
	if got := string(jsonx.Or(raw, "{}")); got != `{"a":1}` {
		t.Fatalf("Or(raw)=%q, want raw", got)
	}
}
