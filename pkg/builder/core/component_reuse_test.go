package core

import (
	"strings"
	"testing"
)

type reuseProps struct {
	URL   string     `json:"url" ct:"url"`
	Items []w105Item `json:"items"`
}

func TestValidateSpecOwnsDeclarations(t *testing.T) {
	v := reuseProps{URL: "https://example.org", Items: []w105Item{{Color: "#abcdef"}}}
	if err := ValidateSpec(&v, "good"); err != nil {
		t.Fatal(err)
	}
	public, err := ParseControls(&v)
	if err != nil {
		t.Fatal(err)
	}
	public[0].Kind = ControlSafe
	v.URL = "javascript:alert(1)"
	if err := ValidateSpec(&v, "bad"); err == nil || !strings.Contains(err.Error(), "bad") {
		t.Fatalf("复用控件声明时漏检字段 %v", err)
	}
	v.URL = ""
	v.Items = append(v.Items, w105Item{URL: "javascript:alert(1)"})
	if err := ValidateSpec(v, "nested"); err == nil || !strings.Contains(err.Error(), "nested") {
		t.Fatalf("复用声明时漏检新增元素 %v", err)
	}
}

const reuseSheet = `/* template */
@if enabled
@media (max-width: 767px) {
@each item in items
& .{{item.name}} {
  color: {{color}};
  opacity: {{item.opacity}};
}
@endfor
}
@endif`

func TestCSSProgramRetainsNoInput(t *testing.T) {
	for _, v := range []string{"red", "blue", "red;display:none", "green"} {
		t.Run(v, func(t *testing.T) {
			t.Parallel()
			var b CSSBuckets
			vars := map[string]string{"enabled": "1", "color": v}
			lists := map[string][]map[string]string{"items": {{"name": "badge", "opacity": "0.3"}}}
			err := ApplyComponentCSSTmplLists(&b, ".node-"+v, reuseSheet, vars, lists)
			if strings.Contains(v, ";") {
				if err == nil || b.Err() == nil {
					t.Fatal("热路径漏检非法分号")
				}
				return
			}
			if err != nil || !strings.Contains(b.String(), ".node-"+v+" .badge") || !strings.Contains(b.String(), "color: "+v) {
				t.Fatalf("%v %q", err, b.String())
			}
			vars["enabled"] = ""
			var empty CSSBuckets
			if err := ApplyComponentCSSTmplLists(&empty, ".hidden", reuseSheet, vars, lists); err != nil || strings.Contains(empty.String(), ".hidden") {
				t.Fatalf("关闭条件后仍有声明 %v %q", err, empty.String())
			}
		})
	}
}

func TestCSSProgramBadBlockReturnsError(t *testing.T) {
	for _, source := range []string{"@keyframes invalid", "@property --invalid"} {
		var b CSSBuckets
		if err := ApplyComponentCSS(&b, ".broken", source); err == nil || b.Err() == nil {
			t.Errorf("错误样式未拒绝 %q", source)
		}
	}
}

func BenchmarkRepeatedComponentSpec(b *testing.B) {
	v := reuseProps{URL: "https://example.org", Items: []w105Item{{Color: "#abcdef"}, {URL: "/ok"}}}
	for b.Loop() {
		if err := ValidateSpec(&v, "node"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRepeatedComponentCSS(b *testing.B) {
	vars := map[string]string{"enabled": "1", "color": "red"}
	lists := map[string][]map[string]string{"items": {{"name": "badge", "opacity": "0.3"}, {"name": "second", "opacity": "0.8"}}}
	for b.Loop() {
		var css CSSBuckets
		if err := ApplyComponentCSSTmplLists(&css, ".node", reuseSheet, vars, lists); err != nil {
			b.Fatal(err)
		}
	}
}
