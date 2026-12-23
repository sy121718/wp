package mailservice

import (
	"strings"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
)

func newTrackService(t *testing.T) *Service {
	t.Helper()
	return NewService(nil, "test-track-secret", testRenderer)
}

// TestRewriteLinksTable 覆盖外链重写的引号形式、协议、退订链接与边界。
func TestRewriteLinksTable(t *testing.T) {
	s := newTrackService(t)
	const base = "https://shop.example.com"
	cases := []struct {
		name      string
		in        string
		wantTrack bool
		wantRaw   string
	}{
		{"双引号", `<a href="https://a.example.com/x">x</a>`, true, "https://a.example.com/x"},
		{"单引号", `<a href='https://a.example.com/x'>x</a>`, true, "https://a.example.com/x"},
		{"无引号", `<a href=https://a.example.com/x>x</a>`, true, "https://a.example.com/x"},
		{"大写HREF", `<a HREF="https://a.example.com/x">x</a>`, true, "https://a.example.com/x"},
		{"mailto不追踪", `<a href="mailto:a@b.com">写信</a>`, false, ""},
		{"锚点不追踪", `<a href="#top">顶部</a>`, false, ""},
		{"模板占位不追踪", `<a href="{{.unsubscribe_url}}">退</a>`, false, ""},
		{"相对地址不追踪", `<a href="/p/1">详情</a>`, false, ""},
		{"实体只还原一次", `<a href="https://a.example.com/x?x=1&amp;y=2&#38;z=3&amp;amp;u">x</a>`, true, "https://a.example.com/x?x=1&y=2&z=3&amp;u"},
		{"带query追踪", `<a href="https://a.example.com/x?utm=1&b=2">x</a>`, true, "https://a.example.com/x?utm=1&b=2"},
		{"相对退订链接不改写", `<a href="/_t/u/tok.sig">退订</a>`, false, ""},
		{"绝对退订链接不改写", `<a href="https://shop.example.com/_t/u/tok.sig">退订</a>`, false, ""},
		{"绝对点击链接不重复改写", `<a href="https://shop.example.com/_t/c/tok.sig">x</a>`, false, ""},
		{"非法协议不追踪", `<a href="ftp://a.example.com/x">x</a>`, false, ""},
		{"javascript不追踪", `<a href="javascript:alert(1)">x</a>`, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := s.rewriteLinks(tc.in, maildto.TrackPayload{LogID: 1, CampaignID: 2, ContactID: 3}, base)
			if err != nil {
				t.Fatal(err)
			}
			// 不追踪时输出必须与输入逐字节一致；追踪时输出必然带上站点绝对前缀。
			tracked := out != tc.in
			if tracked != tc.wantTrack {
				t.Fatalf("是否改写不符：want %v got %v，输出 %q", tc.wantTrack, tracked, out)
			}
			if tc.wantTrack {
				idx := strings.Index(out, "/_t/c/")
				token := out[idx+len("/_t/c/"):]
				end := strings.IndexAny(token, `"' >`)
				if end >= 0 {
					token = token[:end]
				}
				p, perr := s.ParseTrackToken(token)
				if perr != nil {
					t.Fatalf("改写后的 token 验签失败: %v", perr)
				}
				if p.URL != tc.wantRaw {
					t.Fatalf("点击目标还原错误: want %q got %q", tc.wantRaw, p.URL)
				}
			}
		})
	}
}

// TestInjectTrackingAbsolutePixelAndBody 校验像素为绝对地址且插在 </body> 前。
func TestInjectTrackingAbsolutePixelAndBody(t *testing.T) {
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	s := newTrackService(t)

	out, err := s.InjectTracking(`<html><body><p>hi</p></body></html>`,
		maildto.TrackPayload{LogID: 1, CampaignID: 2, ContactID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `src="https://shop.example.com/_t/o/`) {
		t.Fatalf("像素应为站点绝对地址: %q", out)
	}
	if idx := strings.Index(out, "/_t/o/"); idx >= 0 {
		body := strings.Index(strings.ToLower(out), "</body>")
		if body < 0 || idx > body {
			t.Fatal("像素应插在 </body> 之前")
		}
	}
}

// TestInjectTrackingWithoutBodyAppends 无 </body> 时像素追加末尾。
func TestInjectTrackingWithoutBodyAppends(t *testing.T) {
	t.Setenv("WP_SITE_BASE_URL", "https://shop.example.com")
	s := newTrackService(t)
	out, err := s.InjectTracking(`<p>no body tag</p>`, maildto.TrackPayload{LogID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out, ".gif\" width=\"1\" height=\"1\" alt=\"\" style=\"display:none\">") {
		t.Fatalf("无 body 时像素应追加末尾: %q", out)
	}
}

// TestInjectTrackingRequiresBaseURL 缺少站点基址时营销发送必须明确报错。
func TestInjectTrackingRequiresBaseURL(t *testing.T) {
	t.Setenv("WP_SITE_BASE_URL", "")
	s := newTrackService(t)
	if _, err := s.InjectTracking(`<a href="https://a.example.com/x">x</a>`, maildto.TrackPayload{LogID: 1}); err == nil {
		t.Fatal("缺少站点基址时不应输出相对追踪地址")
	}
}
