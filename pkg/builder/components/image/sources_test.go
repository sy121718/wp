package image

import (
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func decodeProps(t *testing.T, raw string) Props {
	t.Helper()
	p, err := core.DecodeProps[Props](json.RawMessage(raw))
	if err != nil {
		t.Fatalf("props 解析失败: %v", err)
	}
	return p
}

func viewOf(t *testing.T, raw string, probe func(string) []core.AssetVariant) View {
	t.Helper()
	p := decodeProps(t, raw)
	v, err := BuildView(&p, "sky-c-t", nil, core.ImageDefaults{}, probe, nil)
	if err != nil {
		t.Fatalf("BuildView 失败: %v", err)
	}
	return v
}

// 旧文档把 src 写成字符串：归一到桌面端，其余两端留空。
func TestSourcesLegacyStringCompatible(t *testing.T) {
	p := decodeProps(t, `{"src":"https://cdn.test/a.jpg"}`)
	if p.Src.Desktop != "https://cdn.test/a.jpg" {
		t.Fatalf("旧 src 未归一到桌面端: %+v", p.Src)
	}
	if p.Src.Tablet != "" || p.Src.Mobile != "" {
		t.Fatalf("旧文档不应凭空产生三端值: %+v", p.Src)
	}
	v := viewOf(t, `{"src":"https://cdn.test/a.jpg"}`, nil)
	if v.HasPicture {
		t.Error("只有桌面图时不应输出 picture")
	}
	if v.Src != "https://cdn.test/a.jpg" {
		t.Errorf("桌面图地址错误: %q", v.Src)
	}
}

func TestBuildViewOnlyDesktop(t *testing.T) {
	v := viewOf(t, `{"src":{"desktop":"https://cdn.test/d.jpg"}}`, nil)
	if v.HasPicture || v.TabletSrc != "" || v.MobileSrc != "" {
		t.Fatalf("只设桌面不应产生窄屏源: %+v", v)
	}
}

func TestBuildViewDesktopAndTablet(t *testing.T) {
	v := viewOf(t, `{"src":{"desktop":"https://cdn.test/d.jpg","tablet":"https://cdn.test/t.jpg"}}`, nil)
	if !v.HasPicture || v.TabletSrc != "https://cdn.test/t.jpg" || v.MobileSrc != "" {
		t.Fatalf("桌面+平板: %+v", v)
	}
	if v.TabletSrcset != "https://cdn.test/t.jpg" {
		t.Errorf("没有变体时平板 srcset 应退化为裸 URL: %q", v.TabletSrcset)
	}
}

func TestBuildViewDesktopAndMobile(t *testing.T) {
	v := viewOf(t, `{"src":{"desktop":"https://cdn.test/d.jpg","mobile":"https://cdn.test/m.jpg"}}`, nil)
	if !v.HasPicture || v.MobileSrc != "https://cdn.test/m.jpg" || v.TabletSrc != "" {
		t.Fatalf("桌面+手机: %+v", v)
	}
}

// 每端的尺寸变体只挂在自己那一端，不跨端合并。
func TestBuildViewVariantProbePerEnd(t *testing.T) {
	probe := func(u string) []core.AssetVariant {
		switch u {
		case "https://cdn.test/d.jpg":
			return []core.AssetVariant{{URL: "https://cdn.test/d-800.jpg", Width: 800}}
		case "https://cdn.test/t.jpg":
			return []core.AssetVariant{{URL: "https://cdn.test/t-600.jpg", Width: 600}, {URL: "https://cdn.test/t-900.jpg", Width: 900}}
		}
		return nil
	}
	v := viewOf(t, `{"src":{"desktop":"https://cdn.test/d.jpg","tablet":"https://cdn.test/t.jpg","mobile":"https://cdn.test/m.jpg"}}`, probe)

	if v.Srcset != "https://cdn.test/d-800.jpg 800w" {
		t.Errorf("桌面变体错误: %q", v.Srcset)
	}
	if v.TabletSrcset != "https://cdn.test/t-600.jpg 600w, https://cdn.test/t-900.jpg 900w" {
		t.Errorf("平板变体错误: %q", v.TabletSrcset)
	}
	if v.MobileSrcset != "https://cdn.test/m.jpg" {
		t.Errorf("手机端没有变体时应退化为裸 URL: %q", v.MobileSrcset)
	}
	for _, leak := range []string{"d-800", "t-600"} {
		if strings.Contains(v.MobileSrcset, leak) {
			t.Errorf("手机端 srcset 混入了别的端: %q", v.MobileSrcset)
		}
	}
	if v.ImgSrcset != "" {
		t.Errorf("有 picture 时桌面变体不应再挂到 img 上: %q", v.ImgSrcset)
	}
}

// 只设了手机图时，宽屏用手机图兜底而不是空白。
func TestBuildViewFallsBackToOnlyNarrowSource(t *testing.T) {
	v := viewOf(t, `{"src":{"mobile":"https://cdn.test/m.jpg"}}`, nil)
	if v.Src != "https://cdn.test/m.jpg" {
		t.Fatalf("兜底图错误: %q", v.Src)
	}
	if !v.HasPicture || v.MobileSrc != "https://cdn.test/m.jpg" {
		t.Fatalf("手机端未生效: %+v", v)
	}
}

func TestBuildViewRejectsUnsafeSource(t *testing.T) {
	p := decodeProps(t, `{"src":{"desktop":"https://cdn.test/d.jpg"}}`)
	p.Src.Tablet = "javascript:alert(1)"
	v, err := BuildView(&p, "", nil, core.ImageDefaults{}, nil, nil)
	if err != nil {
		t.Fatalf("BuildView 失败: %v", err)
	}
	if v.TabletSrc != "" {
		t.Errorf("危险协议不应进 <source>: %q", v.TabletSrc)
	}
	if v.HasPicture {
		t.Error("唯一的窄屏源被拒绝后不应输出空 picture")
	}
}

func TestValidateExtraRequiresAnySource(t *testing.T) {
	p := decodeProps(t, `{}`)
	if err := validateExtra(&p, "n1"); err == nil {
		t.Fatal("没有任何一端图片时应报错")
	}
	p = decodeProps(t, `{"src":{"mobile":"https://cdn.test/m.jpg"}}`)
	if err := validateExtra(&p, "n1"); err != nil {
		t.Fatalf("只设手机图应合法: %v", err)
	}
}
