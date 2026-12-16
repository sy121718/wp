package unit

import (
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

func svgImageDoc(t *testing.T, props string) *builder.Page {
	t.Helper()
	return mustParse(t, `{"settings":{"layout":{"mode":"full","mainLandmark":false}},"root":[{"id":"sv1","type":"core.image","props":`+props+`}]}`)
}

func TestImagePhotoCompile(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{
		"src":"/storage/hero.jpg",
		"objectFit":"cover",
		"align":{"desktop":"center","mobile":"left"},
		"filters":{"grayscale":100},
		"hover":{"scale":"1.05","restoreColor":true,"duration":"300ms"},
		"loading":"eager",
		"fetchPriority":"high",
		"caption":"图 1.1 系统管线",
		"advanced":{"aspectRatio":{"desktop":"16 / 9"},"width":{"desktop":"60%"},"maxWidth":{"desktop":"480px"},"margin":{"desktop":{"bottom":"24px"}}}
	}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	for _, want := range []string{
		"<figure>", "<figcaption>图 1.1 系统管线</figcaption>",
		"loading=\"eager\"", "fetchpriority=\"high\"", "decoding=\"async\"",
		"aspect-ratio: 16 / 9",
		"width: 60%", "max-width: 480px",
		"filter: grayscale(100%)",
		"transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out), filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)",
		".sky-c-sv1:hover", "scale(1.05)",
		"margin-bottom: 24px",
	} {
		if !strings.Contains(c.CSS, want) && !strings.Contains(c.HTML, want) {
			t.Errorf("输出缺少 %q\nHTML: %s\nCSS: %s", want, c.HTML, c.CSS)
		}
	}
}

func TestImageExternalURL(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":"https://cdn.example.com/hero.jpg","advanced":{"width":{"desktop":"100%"}},"alt":"外链图"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.HTML, `src="https://cdn.example.com/hero.jpg"`) {
		t.Errorf("外部 URL 未生效: %s", c.HTML)
	}
	if !strings.Contains(c.HTML, `alt="外链图"`) {
		t.Errorf("alt 缺失: %s", c.HTML)
	}
}

func TestImageLightbox(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":"/storage/lightbox.jpg","clickAction":"lightbox"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	for _, want := range []string{
		`<a href="#sky-lb-sv1" data-sky-lightbox-open>`,
		`id="sky-lb-sv1" class="sky-lightbox"`,
		".sky-lightbox:target",
		"display: flex",
		`href="#"`,
		`aria-label="关闭"`,
		`data-sky-lightbox-close`,
	} {
		if !strings.Contains(c.HTML, want) && !strings.Contains(c.CSS, want) {
			t.Errorf("灯箱输出缺少 %q", want)
		}
	}
}

func TestImageObjectFitFillIsEmitted(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":"/storage/fill.jpg","objectFit":"fill"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.CSS, "object-fit: fill") {
		t.Fatalf("objectFit=fill 未输出 fill: %s", c.CSS)
	}
}

func TestImageClickActionNoneDoesNotEmitLink(t *testing.T) {
	c, err := compile(t, svgImageDoc(t, `{"src":"/storage/plain.jpg","clickAction":"none","link":"/should-not-link"}`))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if strings.Contains(c.HTML, "href=") || strings.Contains(c.HTML, "<a ") {
		t.Fatalf("clickAction=none 不应生成链接: %s", c.HTML)
	}
}

func TestImagePictureTagsAreBalanced(t *testing.T) {
	for _, action := range []string{"none", "link", "lightbox"} {
		t.Run(action, func(t *testing.T) {
			c, err := compile(t, svgImageDoc(t, `{"src":{"desktop":"/storage/d.jpg","tablet":"/storage/t.jpg","mobile":"/storage/m.jpg"},"clickAction":"`+action+`","link":"/target","caption":"图注"}`))
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if action == "lightbox" {
				want = 2
			}
			if strings.Count(c.HTML, "<picture ") != want || strings.Count(c.HTML, "</picture>") != want {
				t.Fatalf("picture 标签应成对出现 %d 次: %s", want, c.HTML)
			}
			if action != "none" && !strings.Contains(c.HTML, "</picture></a>") {
				t.Fatalf("picture 应在链接内闭合: %s", c.HTML)
			}
			if action == "lightbox" && !strings.Contains(c.HTML, `alt="" loading="lazy" decoding="async"></picture></dialog>`) {
				t.Fatalf("灯箱 picture 应在容器内闭合: %s", c.HTML)
			}
		})
	}
}

func TestImageCMSBinding(t *testing.T) {
	resolver := mapResolver{"post.featuredImage": "/storage/bind.jpg"}
	c, err := compile(t, svgImageDoc(t, `{"binding":{"field":"post.featuredImage","fallback":"/storage/fallback.jpg"}}`),
		builder.WithContentResolver(resolver))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if !strings.Contains(c.HTML, testMediaBaseURL+"/bind.jpg") || !strings.Contains(c.HTML, "<img") {
		t.Errorf("绑定解析异常: %s", c.HTML)
	}
}

func TestImageValidate(t *testing.T) {
	cases := []struct{ name, props, want string }{
		{"无媒体源", `{}`, "必须提供"},
		{"自定义比例缺值", `{"src":"https://a.com/x.jpg","advanced":{"aspectRatio":{"desktop":"16 /"}}}`, "无效的宽高比"},
		{"非法对齐", `{"src":"https://a.com/x.jpg","align":{"desktop":"middle"}}`, "无效的 desktop 端对齐"},
		{"滤镜越界", `{"src":"https://a.com/x.jpg","filters":{"contrast":150}}`, "超出上限 100"},
		{"非法绑定路径", `{"binding":{"field":"Post.x"}}`, "无效的绑定字段路径"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(t, svgImageDoc(t, tc.props), builder.WithCompileMode(builder.CompileModePublish))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("期望错误含 %q，实际: %v", tc.want, err)
			}
		})
	}
}
