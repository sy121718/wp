package builder

import (
	"slices"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// 编辑器元数据与编译器共用组件契约。每个新部件还需 TestMotionComponentMatrix 命中真实 DOM。
func TestMotionTargetContract(t *testing.T) {
	palette, err := ComponentPalette()
	if err != nil {
		t.Fatal(err)
	}
	for typ, meta := range palette {
		if !slices.IsSorted(meta.MotionParts) {
			t.Errorf("%s 动效部件顺序不稳定", typ)
		}
		for _, target := range meta.MotionParts {
			switch target {
			case "title", "subtitle", "image", "icon", "price", "text", "button", "caption", "label", "badge", "value", "item":
			default:
				t.Errorf("%s 的 %s 缺少编辑器部件名称", typ, target)
			}
		}
	}
	for _, typ := range []string{"core.articleList", "core.productList", "core.collectionLoop"} {
		if !slices.Contains(palette[typ].MotionParts, "item") {
			t.Errorf("%s 缺少逐项交错目标", typ)
		}
	}
	for _, tc := range []struct {
		target, device string
		ok             bool
	}{
		{"", "", true}, {"subtitle", "desktop", true}, {"title", "tablet", true}, {"subtitle", "mobile", true},
		{"price", "mobile", false}, {"title", "phone", false}, {"title .btn", "", false}, {"title:hover", "", false},
	} {
		raw, err := json.Marshal(map[string]any{"text": "标题", "advanced": map[string]any{"interaction": core.InteractionProps{AnimationTracks: []core.AnimationTrack{{Name: "demo", Preset: "pulse", Target: tc.target, Device: tc.device}}}}})
		if err != nil {
			t.Fatal(err)
		}
		n := &core.Node{ID: "author", Type: "core.heading", Props: raw}
		if err := core.ValidateNode(n, map[string]bool{}); (err == nil) != tc.ok {
			t.Errorf("%+v 校验结果 %v", tc, err)
		}
	}
}

func TestMotionTargetDemand(t *testing.T) {
	for _, tc := range []struct {
		config string
		active bool
	}{
		{`{}`, false}, {`{"tracksDisabled":true,"animationTracks":[{"target":"image","preset":"pulse","name":"sample"}]}`, false},
		{`{"animationTracks":[{"target":"image","preset":"pulse","name":"sample"}]}`, true},
	} {
		doc := `[{"id":"card","type":"core.card","props":{"title":"图文","imageSrc":"https://example.test/a.jpg","advanced":{"interaction":` + tc.config + `}}}]`
		cp := compileMotionPage(t, doc, CompileModePublish)
		if strings.Contains(cp.CSS, "sky-track-") != tc.active || strings.Contains(cp.HTML, "sky-card-image") != tc.active {
			t.Errorf("封面动效未按需输出: %s", tc.config)
		}
		if strings.Contains(cp.CSS, "--sky-track-index:") || strings.Contains(cp.HTML, "--sky-item-index") || strings.Contains(cp.CSS, "--sky-stagger-cap:") {
			t.Errorf("普通卡片引入了列表序号: %s", tc.config)
		}
	}
}
