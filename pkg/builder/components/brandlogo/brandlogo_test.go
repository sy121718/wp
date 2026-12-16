package brandlogo

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestValidate(t *testing.T) {
	c := &Component{}
	node := func(raw string) *core.Node {
		return &core.Node{ID: "n1", Type: Type, Props: []byte(raw)}
	}
	if err := c.Validate(node(`{}`), map[string]bool{}); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("文字字标缺文案应报未完成，实际 %v", err)
	}
	if err := c.Validate(node(`{"mode":"image"}`), map[string]bool{}); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("图片字标缺图应报未完成，实际 %v", err)
	}
	if err := c.Validate(node(`{"text":"x","href":"javascript:1"}`), map[string]bool{}); err == nil {
		t.Fatal("危险链接应报错")
	}
	if err := c.Validate(node(`{"mode":"image","imageSrc":"/static/logo.svg","width":180,"href":"/"}`), map[string]bool{}); err != nil {
		t.Fatalf("合法图片字标应通过: %v", err)
	}
	if err := c.Validate(node(`{"mode":"text","text":"品牌","textSize":80}`), map[string]bool{}); err == nil {
		t.Fatal("字号越界应报错")
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(parseProps(t, `{"mode":"image","imageSrc":"/static/logo.svg","imageAlt":"品牌字标","subtitle":"副标题","href":"/home"}`))
	if !v.IsImage || v.ImageSrc != "/static/logo.svg" || v.Alt != "品牌字标" || !v.HasSub || !v.IsLink {
		t.Errorf("视图未透出 props: %+v", v)
	}
	text := BuildView(parseProps(t, `{"text":"品牌","href":""}`))
	if text.IsImage || text.IsLink || text.Text != "品牌" {
		t.Errorf("文字形态不应渲染图片/链接: %+v", text)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("n1", parseProps(t, `{"mode":"image","width":180,"textSize":32,"fontWeight":"800","letterSpacing":"2px"}`), &b)
	css := b.String()
	for _, want := range []string{".sky-c-n1", "width: 180px", "sky-logo-img"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q: %s", want, css)
		}
	}
	var txt core.CSSBuckets
	compileCSS("n1", parseProps(t, `{"mode":"text"}`), &txt)
	if !strings.Contains(txt.String(), "font-weight: 700") || strings.Contains(txt.String(), "sky-logo-img") {
		t.Fatal("文字形态应输出字重，不应输出图片宽度")
	}
}

func TestOwnedTemplate(t *testing.T) {
	tpl, ok := core.OwnedTemplate("brandlogo")
	if !ok || !strings.Contains(tpl, ".V.IsImage") || !strings.Contains(tpl, ".V.Href") {
		t.Fatal("品牌字标模板未注册或缺少图片/链接绑定")
	}
}
