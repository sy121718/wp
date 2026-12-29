// Package voicepulse 实现语音脉冲波组件：向外扩散脉冲圆环 + 15 柱实时律动均衡器。
package voicepulse

import (
	_ "embed"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.voicepulse"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-vp-title", "label": "sky-vp-status"})
	core.RegisterTemplate("voicepulse", componentTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initVoicePulse"},
		Feats:         []string{"data-voicepulse"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

// Widget 是语音脉冲波组件契约。
var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "语音脉冲波",
		Hint:            "扩散波纹与均衡器音量条",
		PaletteCategory: core.PaletteCategoryMedia,
		PaletteIcon:     "component",
		PaletteKeywords: []string{"语音", "声波", "音频", "均衡器", "脉冲", "voice", "pulse", "equalizer"},
		DefaultProps: map[string]any{
			"title":      "AI 实时语音监听",
			"activeText": "正在拾音 · 点击暂停",
			"pausedText": "已暂停 · 点击继续",
			"autoActive": true,
		},
		ContentKeys: []string{"title", "activeText", "pausedText"},
		Cacheable:   true,
	},
}

type Component struct{}

func (c *Component) Type() string   { return Type }
func (c *Component) PropsSpec() any { return &Props{} }
func (c *Component) Validate(n *core.Node, ids map[string]bool) error {
	return Widget.Validate(n, ids)
}
func (c *Component) Palette() core.PaletteMeta { return Widget.Palette() }

type Props struct {
	Title string `json:"title,omitempty" ct:"text,maxlen=80,sec=content,label=标题" l10n:"plain"`

	ActiveText string `json:"activeText,omitempty" ct:"text,maxlen=40,sec=content,label=播放中状态文案" l10n:"plain"`

	PausedText string `json:"pausedText,omitempty" ct:"text,maxlen=40,sec=content,label=暂停态状态文案" l10n:"plain"`

	AutoActive bool `json:"autoActive,omitempty" ct:"bool,sec=content,label=默认开启脉冲律动"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=主脉冲色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

//go:embed voicepulse.css
var componentCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	accent := strings.TrimSpace(p.AccentColor)
	if accent == "" {
		accent = "var(--sky-c-primary, #2563eb)"
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, componentCSS, map[string]string{"accent": accent}); err != nil {
		core.ReportCSSCompileFailure("voicepulse", err)
	}
}

//go:embed voicepulse.html
var componentTemplate string

//go:embed assets/enhance.js
var enhanceJS string
