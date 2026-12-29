package unit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

// TestImageBrowserFixture 导出真实编译产物，供隔离 Chromium 回归测试使用。
func TestImageBrowserFixture(t *testing.T) {
	dir := os.Getenv("GOWP_IMAGE_FIXTURE_DIR")
	if dir == "" {
		t.Skip("仅在隔离浏览器验收时导出")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"link", "none"} {
		page := mustParse(t, `{"settings":{"layout":{"mode":"full"}},"root":[
            {"id":"fill","type":"core.image","props":{"src":"https://fixture.test/photo.svg","objectFit":"fill","clickAction":"lightbox","alt":"Fill image","advanced":{"width":{"desktop":"240px"},"height":{"desktop":"140px"}}}},
            {"id":"contain","type":"core.image","props":{"src":"https://fixture.test/photo.svg","objectFit":"contain","alt":"Contain image","advanced":{"width":{"desktop":"240px"},"height":{"desktop":"140px"}}}},
            {"id":"cover","type":"core.image","props":{"src":"https://fixture.test/photo.svg","objectFit":"cover","alt":"Cover image","advanced":{"width":{"desktop":"240px"},"height":{"desktop":"140px"}}}},
            {"id":"second","type":"core.image","props":{"src":{"desktop":"https://fixture.test/desktop.svg","tablet":"https://fixture.test/tablet.svg","mobile":"https://fixture.test/mobile.svg"},"loading":"on","clickAction":"lightbox","alt":"Responsive image","advanced":{"width":{"desktop":"240px"},"height":{"desktop":"140px"}}}},
            {"id":"action","type":"core.image","props":{"src":"https://fixture.test/photo.svg","clickAction":"`+action+`","link":"/linked","alt":"Action image"}}
        ]}`)
		c, err := compile(t, page, builder.WithCompileMode(builder.CompileModePublish))
		if err != nil {
			t.Fatal(err)
		}
		c.CSS += "body{margin:20px;font-family:sans-serif}.sky-image{margin-bottom:20px}.sky-c-action{width:100px;height:50px}"
		c.HTML = "<button id=before>Before</button>" + c.HTML + "<button id=after>After</button>"
		html, err := builder.RenderDocument(c)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(html, "initImageLightboxes") {
			t.Fatal("真实产物缺少 image 初始化脚本")
		}
		if err := os.WriteFile(filepath.Join(dir, action+".html"), []byte(html), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 与灯箱交互夹具分开，避免图片缓存复用掩盖真实选图。
	page := mustParse(t, `{"settings":{"layout":{"mode":"full"}},"root":[
		{"id":"slot","type":"core.image","props":{"src":{"desktop":"https://fixture.test/wide.svg","tablet":"https://fixture.test/square.svg","mobile":"https://fixture.test/tall.svg"},"loading":"off","clickAction":"lightbox","advanced":{"width":"100%","maxWidth":"300px"}}}
	]}`)
	probe := func(src string) []core.AssetVariant {
		height := 300
		switch src {
		case "https://fixture.test/wide.svg":
			height = 150
		case "https://fixture.test/tall.svg":
			height = 600
		}
		return []core.AssetVariant{
			{URL: src + "?w=300", Width: 300, Height: height, OriginalWidth: 2400, OriginalHeight: height * 8},
			{URL: src + "?w=1200", Width: 1200, Height: height * 4, OriginalWidth: 2400, OriginalHeight: height * 8},
		}
	}
	c, err := compile(t, page, builder.WithCompileMode(builder.CompileModePublish), builder.WithAssetProbe(probe))
	if err != nil {
		t.Fatal(err)
	}
	html, err := builder.RenderDocument(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sizes.html"), []byte(html), 0644); err != nil {
		t.Fatal(err)
	}
}
