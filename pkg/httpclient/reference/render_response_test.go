package reference

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

func TestRendererMustBeBound(t *testing.T) {
	t.Setenv("GOWP_CHROME", "/usr/bin/google-chrome")
	url := "https://example.org/"
	html := []byte("<h1>公开</h1>")
	if _, e := Capture(t.Context(), url, html); !errors.Is(e, ErrRendererUnavailable) {
		t.Fatalf("未连接就启动了浏览器 %v", e)
	}
	if _, e := Compare(t.Context(), &CaptureResult{URL: url}, string(html), ""); !errors.Is(e, ErrRendererUnavailable) {
		t.Fatalf("未连接时不应编译截图 %v", e)
	}
}

func TestRendererRejectsUntrustedObservation(t *testing.T) {
	page := "https://example.org/"
	source := []byte(`<h1>公开</h1><a href="/safe">详情</a><img src="/img.jpg"><script>bad()</script><input value="private">`)
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1440, 900))); e != nil {
		t.Fatal(e)
	}
	tests := map[string]func(*Section, *[]byte){
		"私网文本": func(s *Section, _ *[]byte) { s.Title = "http://127.0.0.1/" },
		"参数凭据": func(s *Section, _ *[]byte) { s.Paragraphs = []string{"https://site.example.org/?token=private"} },
		"额外链接": func(s *Section, _ *[]byte) { s.Actions[0].URL = "https://evil.example.org/" },
		"凭据":   func(s *Section, _ *[]byte) { s.Headings = []string{"Authorization: Bearer sensitive"} },
		"子项伪造": func(s *Section, _ *[]byte) { s.Slides = []Slide{{Image: "0", URL: "https://example.org/?key=private"}} },
		"异域图片": func(s *Section, _ *[]byte) { s.Images = []string{"https://example.org/a.png"} },
		"伪造编号": func(s *Section, _ *[]byte) { s.Images = []string{"101"} },
		"内容超限": func(s *Section, _ *[]byte) { s.Text = strings.Repeat("长", 5001) },
		"尺寸超限": func(s *Section, _ *[]byte) { s.Desktop.Height = 1000001 },
		"光影注入": func(s *Section, _ *[]byte) {
			s.ImageEffects = []ImageEffect{{Index: 0, Hover: true, Tint: "url(javascript:bad())"}}
		},
		"轨道越界": func(s *Section, _ *[]byte) {
			s.Tracks = []ScrollTrack{{Role: "title", Frames: []MotionFrame{{}, {Offset: 105}}}}
		},
		"PNG 截断":  func(_ *Section, b *[]byte) { *b = (*b)[:80] },
		"PNG 尾注入": func(_ *Section, b *[]byte) { *b = append(*b, 'x') },
		"PNG 尺寸不符": func(_ *Section, b *[]byte) {
			var small bytes.Buffer
			if e := png.Encode(&small, image.NewGray(image.Rect(0, 0, 12, 12))); e != nil {
				t.Fatal(e)
			}
			*b = small.Bytes()
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := WithRenderer(t.Context(), func(_ context.Context, html string, w, h, limit int) ([]byte, error) {
				if strings.Contains(html, "bad()") || strings.Contains(html, "private") || !strings.Contains(html, "Content-Security-Policy") || w != 1440 || h != 900 || limit != 11000 {
					t.Fatal("未清洗或继续处理非法返回值")
				}
				screen := bytes.Clone(b.Bytes())
				section := Section{Order: 1, Kind: "content", Title: "公开", Desktop: Layout{Width: w, Height: h, Columns: 1}, Images: []string{"0"}, Actions: []Action{{URL: page + "safe", Label: "详情"}}}
				mutate(&section, &screen)
				return json.Marshal(map[string]any{"observation": observation{Sections: []Section{section}, Height: h}, "png": screen})
			})
			if _, e := Capture(ctx, page, source); !errors.Is(e, errRenderResult) {
				t.Fatalf("未拒绝伪造的扩展数据 %v", e)
			}
		})
	}
}
