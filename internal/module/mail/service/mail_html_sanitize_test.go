package mailservice

import (
	"strings"
	"testing"
)

func TestSanitizeRawHTML(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"script", `<p>ok</p><script>alert(1)</script>`},
		{"style", `<style>body{color:red}</style><p>x</p>`},
		{"iframe", `<iframe src="https://evil"></iframe>`},
		{"事件属性", `<img src="x" onerror="alert(1)">`},
		{"javascript协议", `<a href="javascript:alert(1)">点我</a>`},
		{"js协议单引号", `<a href='javascript:alert(1)'>点我</a>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := SanitizeRawHTML(c.in)
			low := strings.ToLower(out)
			for _, bad := range []string{"<script", "onerror", "javascript:", "<iframe", "<style"} {
				if strings.Contains(low, bad) {
					t.Fatalf("净化后仍含 %q：%s", bad, out)
				}
			}
		})
	}
	// 正常内容保留。
	if out := SanitizeRawHTML(`<p style="color:red">保留</p>`); !strings.Contains(out, "保留") {
		t.Fatalf("正常内容应保留：%s", out)
	}
}
