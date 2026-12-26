package templates

import (
	"os"
	"strings"
	"testing"
)

func TestUI022AdminLoginResponsiveContract(t *testing.T) {
	html, err := readTemplateAsset("admin/login.html")
	if err != nil {
		t.Fatal(err)
	}
	css, err := AssetFile("css/login.css")
	if err != nil {
		t.Fatal(err)
	}
	themeCSS := string(css)
	for _, want := range []string{"width: min(100%, 416px)", "padding: 16px", "box-sizing: border-box", "max-height: calc(100vh - 32px)", "max-width: 42%"} {
		if !strings.Contains(themeCSS, want) {
			t.Errorf("登录页样式契约（login.css）缺少 %q", want)
		}
	}
	for _, want := range []string{`role="alert"`, `aria-live="polite"`, "/static/js/ui/login.js",

		"/static/css/login.css", "/static/css/ui.min.css", "form-input", "login-input"} {
		if !strings.Contains(html, want) {
			t.Errorf("登录页契约缺少 %q", want)
		}
	}
}

func readTemplateAsset(path string) (string, error) {
	if strings.HasPrefix(path, "static/") {
		data, err := AssetFile(strings.TrimPrefix(path, "static/"))
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
