// Package audio 实现音频播放器组件：支持极简播放条（bar）与黑胶电台卡片（vinyl）双形态，无 JS 时降级为原生 <audio controls>。
package audio

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.audio"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"image": "sky-au-cover-art", "title": "sky-au-title", "subtitle": "sky-au-sub", "badge": "sky-au-badge"})
	core.RegisterTemplate("audio", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initAudioPlayers"},
		Feats:         []string{"data-audio-player"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是音频播放器组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "音频播放器",
		Hint:            "支持极简播放条与黑胶电台卡片双形态",
		PaletteCategory: core.PaletteCategoryMedia,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"音频", "音乐", "播客", "电台", "黑胶", "audio", "radio", "vinyl", "music"},
		DefaultProps: map[string]any{
			"title":    "Midnight Radio",
			"subtitle": "CITY POP / LO-FI",
			"variant":  "vinyl",
			"loop":     true,
		},
		ContentKeys:   []string{"title", "subtitle"},
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	return Widget.Validate(node, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Src               string             `json:"src,omitempty" ct:"media,maxlen=500,sec=content,label=音频文件" l10n:"-"`
	Title             string             `json:"title,omitempty" ct:"text,maxlen=80,sec=content,label=曲目标题" l10n:"plain"`
	Subtitle          string             `json:"subtitle,omitempty" ct:"text,maxlen=120,sec=content,label=副标题/艺人" l10n:"plain"`
	Cover             string             `json:"cover,omitempty" ct:"media,maxlen=500,sec=content,label=封面图片" l10n:"-"`
	Variant           string             `json:"variant,omitempty" ct:"select,vinyl=黑胶电台卡,bar=极简播放条,default=vinyl,sec=style,label=播放器形态" l10n:"-"`
	Loop              bool               `json:"loop,omitempty" ct:"bool,sec=content,label=循环播放"`
	AccentColor       string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主强调色" l10n:"-"`
	ActiveShadowColor string             `json:"activeShadowColor,omitempty" ct:"color,maxlen=200,sec=style,label=播放态高亮阴影色" l10n:"-"`
	Advanced          core.AdvancedProps `json:"advanced" ct:"group"`
}

func normalizeVariant(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "vinyl"
	}
	return s
}

func validateExtra(p *Props, _ string) error {
	if s := strings.TrimSpace(p.Src); s != "" && !core.IsSafeURL(s) {
		return fmt.Errorf("无效的音频地址: %q", p.Src)
	}
	if c := strings.TrimSpace(p.Cover); c != "" && !core.IsSafeURL(c) {
		return fmt.Errorf("无效的封面图片地址: %q", p.Cover)
	}
	switch normalizeVariant(p.Variant) {
	case "vinyl", "bar":
	default:
		return fmt.Errorf("无效的播放器形态: %q", p.Variant)
	}
	return nil
}

//go:embed audio.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	variant := normalizeVariant(p.Variant)
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}
	activeShadow := strings.TrimSpace(p.ActiveShadowColor)
	if activeShadow == "" {
		activeShadow = "var(--sky-c-accent, #38bdf8)"
	}
	vars := map[string]string{
		"accent":       accent,
		"activeShadow": activeShadow,
		"isVinyl":      core.BoolVar(variant == "vinyl"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, vars); err != nil {
		core.ReportCSSCompileFailure("audio", err)
	}
}

//go:embed audio.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
