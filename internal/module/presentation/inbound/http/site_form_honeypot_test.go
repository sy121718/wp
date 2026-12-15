package presentationhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

func TestParseSubmitDropsHoneypotSubmission(t *testing.T) {
	form := strings.NewReader("project=11111111-1111-1111-1111-111111111111&page_path=%2Fcontact&_form=" + strings.Repeat("a", 64) + "&name=bot&_hp=fill-me")
	req := httptest.NewRequest(http.MethodPost, "/api/site/form/submit", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c := web.NewContext(httptest.NewRecorder(), req)
	h := &SiteFormHandle{pepper: "test-pepper"}

	parsed, honeypot, err := h.parseSubmit(c)
	if err != nil {
		t.Fatalf("parseSubmit: %v", err)
	}
	if !honeypot {
		t.Fatal("非空 _hp 必须识别为蜜罐命中")
	}
	if _, exists := parsed.Fields["_hp"]; exists {
		t.Fatal("蜜罐字段不应进入业务字段表")
	}

	clean := strings.NewReader("project=11111111-1111-1111-1111-111111111111&page_path=%2Fcontact&_form=" + strings.Repeat("a", 64) + "&name=real")
	req2 := httptest.NewRequest(http.MethodPost, "/api/site/form/submit", clean)
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c2 := web.NewContext(httptest.NewRecorder(), req2)
	_, hp2, err := h.parseSubmit(c2)
	if err != nil {
		t.Fatalf("parseSubmit clean: %v", err)
	}
	if hp2 {
		t.Fatal("空 _hp 不应被误判为蜜罐")
	}
}
