package searchresults

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.searchResults"

const searchResultsPath = "/api/site/search"

const (
	ModeInline = "inline"
	ModeModal  = "modal"
)

const (
	defaultLimit       = 8
	defaultPlaceholder = "搜索站内内容"
)

type Props struct {
	Mode         string `json:"mode,omitempty" ct:"select,inline=页内搜索框,modal=弹窗搜索入口,default=inline,sec=content,label=展示形态" l10n:"-"`
	TriggerLabel string `json:"triggerLabel,omitempty" ct:"text,maxlen=24,showif=mode:modal,sec=content,label=弹窗触发按钮文字" l10n:"text"`
	Placeholder  string `json:"placeholder,omitempty" ct:"text,maxlen=40,sec=content,label=占位提示" l10n:"text"`
	Limit        int    `json:"limit,omitempty" ct:"int,min=1,max=20,default=8,sec=content,label=每类结果条数"`

	InputBg     string `json:"inputBg,omitempty" ct:"color,maxlen=200,sec=style,label=输入框背景色" l10n:"-"`
	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	Radius      string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=圆角" l10n:"-"`
	BtnBg       string `json:"btnBg,omitempty" ct:"color,maxlen=200,sec=style,label=按钮背景色" l10n:"-"`
	BtnColor    string `json:"btnColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "站内搜索",
		Hint:            "搜索框 + 结果列表（JSON数据）",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"mode":        ModeInline,
			"placeholder": "搜索站内内容",
			"limit":       8,
		},
		TypeName: Type,
	},
}

func effectiveMode(p *Props) string {
	if p != nil && strings.TrimSpace(p.Mode) == ModeModal {
		return ModeModal
	}
	return ModeInline
}

func effectivePlaceholder(p *Props) string {
	if p != nil {
		if s := strings.TrimSpace(p.Placeholder); s != "" {
			return s
		}
	}
	return defaultPlaceholder
}

func effectiveLimit(p *Props) int {
	if p == nil || p.Limit <= 0 {
		return defaultLimit
	}
	if p.Limit > 20 {
		return 20
	}
	return p.Limit
}

//go:embed searchresults.css
var searchResultsCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	inputBg := "var(--sky-c-surface, #fff)"
	borderColor := "var(--sky-c-border-strong, #d1d5db)"
	radius := "var(--sky-radius-lg, 8px)"
	btnBg := "var(--sky-c-primary, #2563eb)"
	btnColor := "var(--sky-c-surface, #fff)"
	modal := ""
	if p != nil {
		if v := strings.TrimSpace(p.InputBg); v != "" {
			inputBg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			borderColor = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
		if v := strings.TrimSpace(p.BtnBg); v != "" {
			btnBg = v
		}
		if v := strings.TrimSpace(p.BtnColor); v != "" {
			btnColor = v
		}
		if effectiveMode(p) == ModeModal {
			modal = "1"
		}
	}
	vars := map[string]string{
		"inputBg":     inputBg,
		"borderColor": borderColor,
		"radius":      radius,
		"btnBg":       btnBg,
		"btnColor":    btnColor,
		"modal":       modal,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, searchResultsCSS, vars); err != nil {
		panic(fmt.Sprintf("searchResults 组件样式解析失败: %v", err))
	}
}

//go:embed assets/enhance.js
var searchEnhanceJS string

//go:embed search_widget.jet
var searchWidgetTemplate string

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("search_widget", searchWidgetTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initSearchModals"},
		Feats:  []string{"data-search-modal"},
		Source: searchEnhanceJS,
	})
}
