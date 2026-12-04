// Package flowmenu 实现「流动菜单」：大字导航行，光标进入哪一行，
// 色带就从光标所在的那一侧滑入铺满，行内项目名持续横向滚动（跑马灯式）。
//
// 语料来源 Motion Prompt #1-227（流动菜单）。方向感知是纯 CSS：每行叠左右两个透明
// 热区，悬停左半边色带从左缘生长、悬停右半边从右缘生长 —— 不记录光标进入路径
// （那需要 JS 监听坐标），指针落在哪半边色带就从哪半边来；触屏没有悬停，
// 以按压态（@active）从左侧铺色带作为等价反馈。
package flowmenu

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.flowmenu"

const (
	// maxItems 是菜单行数上限：大字导航每行占一屏的显著高度，超过一屏半就没有意义。
	maxItems = 12
	// maxLabelRunes 是单行文字上限：跑马灯按行宽滚动，过长文字会长时间读不全。
	maxLabelRunes = 24

	// copyCount 是跑马灯轨道里的同名副本数；CSS 的 translateX(-25%) 与 CSS 的
	// min-width: 400% 都按 4 份推导，改这里必须同步改 flowmenu.css。
	copyCount = 4

	defaultScrollSpeed = 10
	minScrollSpeed     = 2
	maxScrollSpeed     = 50
)

const (
	defaultFontSize    = "clamp(2.5rem, 7vw, 5rem)"
	defaultAccentColor = "var(--sky-c-primary, #2563eb)"
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("flowmenu", flowmenuTemplate)
}

// Component 是流动菜单的组件契约。
type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) Translatable() []string { return []string{"label"} }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{"label": "首页", "url": "/"},
				map[string]any{"label": "产品", "url": "/shop"},
				map[string]any{"label": "关于我们", "url": "/about"},
				map[string]any{"label": "联系我们", "url": "/contact"},
			},
			"fontSize":        "clamp(1.5rem, 3.2vw, 2.5rem)",
			"accentColor":     defaultAccentColor,
			"scrollSpeed":     defaultScrollSpeed,
			"hoverScrollOnly": true,
		},
		// 菜单项是作者内容：服务端不替作者编默认菜单，空 items 在发布时按未完成阻断。
		ContentKeys: []string{"items"},
		DisplayName: "流动菜单",
		Hint:        "大字导航行，色带滑入",
	}
}

// AlignedRepeater 让检查器直接增删改菜单项：主文案是行文字，附加字段是链接。
// 没有这张声明时，items 只能在画布里双击不了、面板也碰不到，等于写死四行默认菜单。
func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items", Field: "label", Noun: "菜单项", Label: "文字",
		AddText: "+ 添加菜单项",
		Extra: []core.RepeaterExtra{
			{Key: "url", Label: "链接，如 /about", Kind: "text"},
			{Key: "previewImage", Label: "悬停预览图（可选）", Kind: "text"},
		},
		Plain: true,
	}
}

// Item 是一条菜单行：文字 + 链接 + 可选悬停预览图。链接在发布时经站点链接解析器换算。
type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Label string `json:"label,omitempty" ct:"text,maxlen=24,sec=content,label=文字" l10n:"text"`

	URL string `json:"url,omitempty" ct:"text,maxlen=300,sec=content,label=链接" l10n:"text"`

	PreviewImage string `json:"previewImage,omitempty" ct:"media,maxlen=500,sec=content,label=悬停预览图" l10n:"-"`
}

// Props 是流动菜单的可配置项。
type Props struct {
	Items []Item `json:"items,omitempty"`

	FontSize string `json:"fontSize,omitempty" ct:"dimension,maxlen=40,sec=style,label=字号" l10n:"-"`

	AccentColor string `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=色带颜色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色" l10n:"-"`

	// ScrollSpeed 越大滚动越快：每循环耗时 100/speed 秒。
	ScrollSpeed float64 `json:"scrollSpeed,omitempty" ct:"number,min=2,max=50,step=1,help=数值越大滚动越快,sec=style,label=滚动速度"`

	HoverScrollOnly bool `json:"hoverScrollOnly,omitempty" ct:"bool,sec=style,label=仅悬停时启动滚动(常态静止清晰)"`

	OpenInNewTab bool `json:"openInNewTab,omitempty" ct:"bool,sec=content,label=新窗口打开"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	return c.ValidateSelf(node, ids)
}

// ValidateSelf 校验本节点：非法配置先于「缺内容」判定，两类问题同时存在时保持普通错误。
func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 流动菜单为原子组件，不允许子节点", node.ID)
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 节点 %s: 流动菜单至少需要一个菜单项", core.ErrIncompleteNode, node.ID)
	}
	if len(p.Items) > maxItems {
		return fmt.Errorf("节点 %s: 菜单项过多（上限 %d）", node.ID, maxItems)
	}
	for i, it := range p.Items {
		label := strings.TrimSpace(it.Label)
		if label == "" {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项缺少文字", node.ID, i+1)
		}
		if len([]rune(label)) > maxLabelRunes {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项文字过长（上限 %d 字）", node.ID, i+1, maxLabelRunes)
		}
		// 每行必须是真实链接：没有链接的导航行既不是 <a>、也不进 Tab 序列，
		// 直接按普通错误拦住，不留一个「看起来能点」的空 href。
		url := strings.TrimSpace(it.URL)
		if url == "" {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项缺少链接", node.ID, i+1)
		}
		if len(url) > 300 || !core.IsSafeURL(url) {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项链接非法: %q", node.ID, i+1, url)
		}
		if prev := strings.TrimSpace(it.PreviewImage); prev != "" && (len(prev) > 500 || !core.IsSafeURL(prev)) {
			return fmt.Errorf("节点 %s: 第 %d 个菜单项预览图非法: %q", node.ID, i+1, prev)
		}
	}
	return nil
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// scrollSeconds 把「滚动速度」换算成一个循环的秒数：速度越大耗时越短。
// 越界值在编译期夹到合法档位（校验入口已按 ct 的 min/max 拦过，这里兜底不 panic）。
func scrollSeconds(p *Props) float64 {
	speed := p.ScrollSpeed
	if speed <= 0 {
		speed = defaultScrollSpeed
	}
	if speed < minScrollSpeed {
		speed = minScrollSpeed
	}
	if speed > maxScrollSpeed {
		speed = maxScrollSpeed
	}
	return 100 / speed
}

//go:embed flowmenu.css
var flowmenuCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	vars := map[string]string{
		"fontSize":    orDefault(p.FontSize, defaultFontSize),
		"accentColor": orDefault(p.AccentColor, defaultAccentColor),
		"scrollSpeed": strconv.FormatFloat(scrollSeconds(p), 'f', 2, 64),
		"row_text":    orDefault(p.TextColor, "var(--sky-c-text, #111827)"),
		"hoverOnly":   core.BoolVar(p.HoverScrollOnly),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, flowmenuCSS, vars); err != nil {
		panic(fmt.Sprintf("flowmenu 组件样式解析失败: %v", err))
	}
}

//go:embed flowmenu.jet
var flowmenuTemplate string
