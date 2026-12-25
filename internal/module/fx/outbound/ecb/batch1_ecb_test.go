package ecb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBatch1ECBRejectsNonEURBase(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"base":"USD","rates":{"EUR":0.9,"CNY":7.2}}`))
	}))
	defer srv.Close()

	p := &Provider{client: srv.Client(), url: srv.URL}
	if _, err := p.Fetch(context.Background(), "USD", "CNY"); err == nil || !strings.Contains(err.Error(), "EUR") {
		t.Fatalf("非 EUR base 应报错，实际 %v", err)
	}
}
