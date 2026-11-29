package reactions

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"go_wp/pkg/builder/core"
)

const Type = "core.reactions"

// 计数允许非负整数且不超过该上限，避免 Markdown 式大数把按钮撑破。
const maxCount = 999999

// items 字符串上限（按字符数计），与 ct tag 的 maxlen=200 保持一致。
const maxItemsLen = 200

// 单个 emoji 的最长字节数：常见表情 4 字节，12 字节留给带变体选择符的组合。
const maxEmojiBytes = 12

// parseItems 把「emoji:计数」逗号分隔串解析成有序条目。
// 空白项跳过；缺冒号、空 emoji、非法计数都直接判错，不静默吞掉作者输入。
func parseItems(raw string) ([]ReactionView, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var items []ReactionView
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		emoji, countText, ok := strings.Cut(part, ":")
		if !ok {
			return nil, fmt.Errorf("表情回应项 %q 缺少冒号（应写成 emoji:计数）", part)
		}
		emoji = strings.TrimSpace(emoji)
		if emoji == "" {
			return nil, fmt.Errorf("表情回应项 %q 的 emoji 为空", part)
		}
		if strings.ContainsAny(emoji, "<>&\"'") {
			return nil, fmt.Errorf("表情回应项 %q 的 emoji 含非法字符", part)
		}
		if len(emoji) > maxEmojiBytes {
			return nil, fmt.Errorf("表情回应项 %q 的 emoji 过长", part)
		}
		countText = strings.TrimSpace(countText)
		count, err := strconv.Atoi(countText)
		if err != nil || count < 0 || count > maxCount {
			return nil, fmt.Errorf("表情回应项 %q 的计数非法（需为 0~%d 的整数）", part, maxCount)
		}
		items = append(items, ReactionView{Emoji: emoji, Count: count, CountText: strconv.Itoa(count)})
	}
	return items, nil
}

type Props struct {
	Items string `json:"items,omitempty" ct:"text,maxlen=200,sec=content,label=表情与计数,placeholder=emoji:计数,help=逗号分隔，如 👍:12 🔥:5；纯静态展示"`

	Size string `json:"size,omitempty" ct:"select,sm=小,md=中,lg=大,default=md,sec=style,label=按钮尺寸"`

	ActiveIndex int `json:"activeIndex,omitempty" ct:"int,min=-1,max=19,sec=content,label=选中序号（-1 为无）"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func validateExtra(p *Props, nodeID string) error {
	if utf8.RuneCountInString(p.Items) > maxItemsLen {
		return fmt.Errorf("节点 %s: items 超长（上限 %d 字符）", nodeID, maxItemsLen)
	}
	if p.ActiveIndex < -1 {
		return fmt.Errorf("选中序号不能小于 -1: %d", p.ActiveIndex)
	}
	if p.Size != "" && p.Size != "sm" && p.Size != "md" && p.Size != "lg" {
		return fmt.Errorf("无效的尺寸 %q（可选 sm/md/lg）", p.Size)
	}
	if p.ActiveIndex >= 0 {
		items, err := parseItems(p.Items)
		if err != nil {
			return fmt.Errorf("节点 %s: %w", nodeID, err)
		}
		if p.ActiveIndex >= len(items) {
			return fmt.Errorf("节点 %s: 选中序号 %d 超出条目数 %d", nodeID, p.ActiveIndex, len(items))
		}
		return nil
	}
	if _, err := parseItems(p.Items); err != nil {
		return fmt.Errorf("节点 %s: %w", nodeID, err)
	}
	return nil
}

//go:embed reactions.css
var reactionsCSS string

// sizeFont 是三档尺寸对应的字号令牌（带兜底）：无主题页面里也要有可读字号。
var sizeFont = map[string]string{
	"sm": "var(--sky-fs-sm, 13px)",
	"md": "var(--sky-fs-md, 15px)",
	"lg": "var(--sky-fs-lg, 18px)",
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	size := p.Size
	if size == "" {
		size = "md"
	}
	font, ok := sizeFont[size]
	if !ok {
		font = sizeFont["md"]
	}
	vars := map[string]string{"size": font}
	if err := core.ApplyComponentCSSTmpl(b, "."+core.NodeClass(id), reactionsCSS, vars); err != nil {
		panic(fmt.Sprintf("reactions 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("reactions", reactionsTemplate)
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "表情回应",
		Hint:            "一排带计数的表情回应按钮",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items":       "👍:12,🔥:5,😊:3",
			"size":        "md",
			"activeIndex": -1,
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

//go:embed reactions.jet
var reactionsTemplate string
