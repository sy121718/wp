package core

import (
	"testing"
)

type w105Item struct {
	URL   string `json:"url,omitempty" ct:"url"`
	Color string `json:"color,omitempty" ct:"color"`
}

type w105Props struct {
	Items []w105Item `json:"items,omitempty"`
}

func TestIsSafeURLRejectsProtocolRelativeAndScriptSchemes(t *testing.T) {
	for _, bad := range []string{
		"//evil.example/x", "javascript:alert(1)", "JavaScript:alert(1)",
		"data:text/html,<script>", "vbscript:msgbox(1)", " http://space.example",
	} {
		if IsSafeURL(bad) {
			t.Errorf("IsSafeURL(%q) 应为 false", bad)
		}
	}
	for _, ok := range []string{"/about", "#top", "https://example.com/x", "http://x", "mailto:a@b.c", "tel:123"} {
		if !IsSafeURL(ok) {
			t.Errorf("IsSafeURL(%q) 应为 true", ok)
		}
	}
}

func TestIsSafeMediaURLBlocksProtocolRelativeAndScriptSchemes(t *testing.T) {
	for _, bad := range []string{
		"//evil.example/a.jpg", "javascript:alert(1)", "data:image/svg+xml,x", "blob:https://x", "file:///etc/passwd",
		"https://x/a b.jpg", "https://x/a.jpg\";x",
	} {
		if IsSafeMediaURL(bad) {
			t.Errorf("IsSafeMediaURL(%q) 应为 false", bad)
		}
	}
	for _, ok := range []string{"/storage/a.jpg", "https://example.com/a.jpg", "https://example.com/a.jpg?x=1", "images/a.jpg"} {
		if !IsSafeMediaURL(ok) {
			t.Errorf("IsSafeMediaURL(%q) 应为 true", ok)
		}
	}
}

func TestApplyComponentCSSTmplRejectsSemicolonInSingleVar(t *testing.T) {
	b := &CSSBuckets{}
	src := "& .x {\n  color: {{ c }};\n}\n"
	if err := ApplyComponentCSSTmpl(b, ".scope", src, map[string]string{"c": "red;display:none"}); err == nil {
		t.Fatal("单值变量含分号必须报错")
	}
	if err := ApplyComponentCSSTmpl(b, ".scope", src, map[string]string{"c": "#fff"}); err != nil {
		t.Fatalf("合法单值变量不应失败: %v", err)
	}
}

func TestValidateSpecRecursesSliceElements(t *testing.T) {
	if err := ValidateSpec(&w105Props{Items: []w105Item{{URL: "javascript:alert(1)"}}}, "n1"); err == nil {
		t.Fatal("切片元素里的 ct:\"url\" 非法协议必须被拒绝")
	}
	if err := ValidateSpec(&w105Props{Items: []w105Item{{Color: "red;}body{display:none"}}}, "n1"); err == nil {
		t.Fatal("切片元素里的 ct:\"color\" 注入值必须被拒绝")
	}
	if err := ValidateSpec(&w105Props{Items: []w105Item{{URL: "https://ok.example/x", Color: "#ffffff"}}}, "n1"); err != nil {
		t.Fatalf("合法切片元素不应失败: %v", err)
	}
}
