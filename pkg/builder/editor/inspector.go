package editor

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"html"
	"sort"
	"strconv"
	"strings"
	"time"

	"go_wp/pkg/builder/core"
)

// DocNode 是编辑器文档树的最小节点形状（只读文档事实，不含业务字段）。
type DocNode struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Props    json.RawMessage `json:"props"`
	Children []DocNode       `json:"children"`
}

// FindDocNode 在文档 root 中按 ID 深度优先查找节点。
func FindDocNode(doc json.RawMessage, nodeID string) (*DocNode, error) {
	if len(doc) == 0 || nodeID == "" {
		return nil, nil
	}
	var page struct {
		Root []DocNode `json:"root"`
	}
	if err := json.Unmarshal(doc, &page); err != nil {
		return nil, err
	}
	var walk func(nodes []DocNode) *DocNode
	walk = func(nodes []DocNode) *DocNode {
		for i := range nodes {
			if nodes[i].ID == nodeID {
				return &nodes[i]
			}
			if found := walk(nodes[i].Children); found != nil {
				return found
			}
		}
		return nil
	}
	return walk(page.Root), nil
}

// OutlineNode 是大纲树输入：文档节点的展示事实。
type OutlineNode struct {
	ID       string        `json:"id"`
	Type     string        `json:"type"`
	Name     string        `json:"name"`
	Hidden   bool          `json:"hidden"`
	Locked   bool          `json:"locked"`
	Children []OutlineNode `json:"children"`
}

// OutlineLabels 是大纲树用到的宿主文案，由应用按请求语言提供。
type OutlineLabels struct {
	Toggle      string
	HiddenHint  string
	HiddenBadge string
	LockedHint  string
	LockedBadge string
	OpUp        string
	OpDown      string
	OpDup       string
	OpDel       string
}

// RenderOutlineHTML 渲染大纲树。结构、属性与转义属通用编辑器机制；
// 文案由调用方显式传入，不读模块词库。
func RenderOutlineHTML(nodes []OutlineNode, selectedID, filter string, labels OutlineLabels) string {
	var sb strings.Builder
	writeOutlineNodes(labels, &sb, nodes, selectedID, filter)
	return sb.String()
}

func writeOutlineNodes(labels OutlineLabels, sb *strings.Builder, nodes []OutlineNode, selectedID, filter string) {
	sb.WriteString("<ul>")
	for i := range nodes {
		n := &nodes[i]
		if filter != "" && !outlineSubtreeHit(n, filter) {
			continue
		}
		label := outlineLabel(n)
		cls := "wb-node"
		if n.ID == selectedID {
			cls += " is-selected"
		}
		sb.WriteString("<li>")
		sb.WriteString(`<div class="` + cls + `" role="treeitem" tabindex="0" data-id="` + html.EscapeString(n.ID) +
			`" data-type="` + html.EscapeString(n.Type) + `" draggable="true">`)
		caret := ""
		if len(n.Children) > 0 {
			caret = "▾"
		}
		sb.WriteString(`<button class="wb-caret" title="` + html.EscapeString(labels.Toggle) + `">` + caret + `</button>`)
		sb.WriteString(`<span class="wb-node-name" data-named="` + boolFlag(n.Name != "") + `">` + html.EscapeString(label) + `</span>`)
		if n.Hidden {
			sb.WriteString(`<span class="wb-node-flag" title="` + html.EscapeString(labels.HiddenHint) + `">` +
				html.EscapeString(labels.HiddenBadge) + `</span>`)
		}
		if n.Locked {
			sb.WriteString(`<span class="wb-node-flag" title="` + html.EscapeString(labels.LockedHint) + `">` +
				html.EscapeString(labels.LockedBadge) + `</span>`)
		}
		sb.WriteString(`<span class="wb-node-actions">`)
		for _, op := range []struct{ text, title, op string }{
			{"↑", labels.OpUp, "up"}, {"↓", labels.OpDown, "down"},
			{"⧉", labels.OpDup, "dup"}, {"✕", labels.OpDel, "del"},
		} {
			sb.WriteString(`<button type="button" class="wb-node-action" data-wb-op="` + op.op +
				`" title="` + html.EscapeString(op.title) + `">` + op.text + `</button>`)
		}
		sb.WriteString(`</span></div>`)
		if len(n.Children) > 0 {
			writeOutlineNodes(labels, sb, n.Children, selectedID, filter)
		}
		sb.WriteString("</li>")
	}
	sb.WriteString("</ul>")
}

func outlineLabel(n *OutlineNode) string {
	if strings.TrimSpace(n.Name) != "" {
		return n.Name
	}
	if t := strings.TrimPrefix(n.Type, "core."); t != "" {
		return t
	}
	return n.ID
}

func outlineSubtreeHit(n *OutlineNode, filter string) bool {
	if strings.Contains(strings.ToLower(outlineLabel(n)), filter) {
		return true
	}
	for i := range n.Children {
		if outlineSubtreeHit(&n.Children[i], filter) {
			return true
		}
	}
	return false
}

func boolFlag(v bool) string {
	if v {
		return "1"
	}
	return ""
}

// InspectorSchemaItem 是组件 Inspector schema 的最小字段声明。
type InspectorSchemaItem struct {
	Key         string `json:"key"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Section     string `json:"section"`
	Default     string `json:"default"`
	Min         int    `json:"min"`
	Max         int    `json:"max"`
	Step        int    `json:"step"`
	MaxLen      int    `json:"maxLen"`
	Numeric     bool   `json:"numeric"`
	Unit        string `json:"unit"`
	Placeholder string `json:"placeholder"`
	Options     []struct {
		Value string `json:"value"`
		Label string `json:"label"`
	} `json:"options"`
	Hidden bool `json:"hidden"`

	// ShowIf 是组件声明的条件显示判据（ct tag 的 showif=）。
	// 检查器要在字段值变化时立即显隐，所以条件本身必须随 schema 一起配送。
	ShowIf []core.ShowIfCondition `json:"showIf,omitempty"`
}

// InspectorOption 是一个可选项事实（值 + 展示标签 + 选中态）。
type InspectorOption struct {
	Value    string
	Label    string
	Selected bool
}

// InspectorSubInput 是多输入控件的子输入。
type InspectorSubInput struct {
	Path        string
	Label       string
	Value       string
	Placeholder string

	// Part 是「一个字段拆成多个输入」时的子键（如 ratio 的 w / h）。
	// 客户端按它把多个输入合成同一个存储值。
	Part string
}

// InspectorRangeRow 是区间列表的一行。
type InspectorRangeRow struct {
	Min string
	Max string
}

// InspectorGridCell 是九宫格的一个单元格。
type InspectorGridCell struct {
	Value    string
	Label    string
	Selected bool
}

// gridPosCells 生成九宫格的九个单元格（行优先：上中下 × 左中右）。
// 空值等同左上 —— 与 heading 的 CSS 默认一致，所以空值时高亮左上那一格。
func gridPosCells(current string) []InspectorGridCell {
	rows := []struct{ key, label string }{
		{"top", "上"}, {"middle", "中"}, {"bottom", "下"},
	}
	cols := []struct{ key, label string }{
		{"left", "左"}, {"center", "中"}, {"right", "右"},
	}
	cells := make([]InspectorGridCell, 0, 9)
	for _, r := range rows {
		for _, c := range cols {
			value := r.key + "-" + c.key
			selected := current == value || (current == "" && value == "top-left")
			cells = append(cells, InspectorGridCell{Value: value, Label: r.label + c.label, Selected: selected})
		}
	}
	return cells
}

// InspectorField 是渲染后的一个字段。
type InspectorField struct {
	Key   string
	Label string

	UI          string
	Value       string
	Bool        bool
	Options     []InspectorOption
	Min         int
	Max         int
	Step        int
	MaxLen      int
	Numeric     bool
	Placeholder string
	Inputs      []InspectorSubInput

	Rows []InspectorRangeRow

	Slot string

	HTML string

	NavNewRef string

	KindOptions []InspectorOption

	// Extra 表示该字段还带有宿主专属控件（如导航新建），模板只输出占位，
	// 由应用宿主脚本填充，不在工具模板里写业务操作。
	Extra bool

	// GridCells 是九宫格字段的九个单元格（行优先）。
	GridCells []InspectorGridCell

	// SegmentDefault 表示分段单选要补一个空值「（默认）」项：
	// 当前值为空，而选项里没有空值项 —— 不补这一项，作者就再也回不到默认态。
	SegmentDefault bool

	// ShowIf 是条件显示的表达式原文（与原 ct tag 同语法），CondHidden 是按当前值算出的初始显隐。
	// 两者都渲染到 DOM 上：字段值变化时浏览器侧就地翻转，不需要重新请求整份清单。
	ShowIf     string
	CondHidden bool
}

// InspectorSection 是一个折叠分组。
type InspectorSection struct {
	Key    string
	Title  string
	Open   bool
	Used   int
	Fields []InspectorField
}

// SectionKeys 是检查器分组的固定顺序。
// custom 永远在最后：自定义 CSS 是兜底手段，作者先看常规选项，不够用才往下翻。
// arrow / dot 紧跟 style：轮播的箭头、圆点字段原先全堆在「基础样式」里，
// 一长条看不出主次。它们仍归「样式」页签（sectionInTab），只是各自成组。
var SectionKeys = []string{"content", "style", "arrow", "dot", "layout", "background", "border", "radius", "transform", "motion", "hover", "responsive", "custom"}

// Labels 是检查器渲染所需的宿主文案。文案按请求语言由应用解析，
// 工具不读模块词库、不拼成品句。
type Labels struct {
	Sections map[string]string

	Corners     string
	TopLeft     string
	TopRight    string
	BottomRight string
	BottomLeft  string

	BpDesktop string
	BpTablet  string
	BpMobile  string

	DirTop    string
	DirRight  string
	DirBottom string
	DirLeft   string

	PhClasses   string
	PhCSSDecls  string
	PhDimension string
	NavAny      string
	MoveUp      string
	MoveDown    string
	Remove      string
	Matched     string
	Mismatch    string
}

func (l Labels) sectionTitle(key string) string {
	if t, ok := l.Sections[key]; ok {
		return t
	}
	return key
}

// Ports 是检查器需要的应用窄端口。工具不内置实体查询或业务写入。
type Ports struct {
	// EntityRefOptions 返回某个引用种类（category/brand/tag 等）的候选实体。
	// refKind 来自组件 schema 的 options[0].value。
	EntityRefOptions func(ctx context.Context, projectID, refKind, selected string) []InspectorOption
	// NavigationKinds 返回导航位置选项（仅当处于导航新建上下文时使用）。
	NavigationKinds func() []InspectorOption
}

// InspectorInput 是一次检查器构建请求。
type InspectorInput struct {
	Node      *DocNode
	Schemas   map[string]json.RawMessage
	Tab       string
	Device    string
	ProjectID string
	Labels    Labels
	Ports     Ports
}

// BuildInspectorSections 把组件 schema + 节点 props 转成分组字段。
func BuildInspectorSections(ctx context.Context, in InspectorInput) ([]InspectorSection, error) {
	var items []InspectorSchemaItem
	if in.Node != nil {
		if raw, ok := in.Schemas[in.Node.Type]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, err
			}
		}
	}
	var props map[string]any
	if in.Node != nil && len(in.Node.Props) > 0 {
		_ = json.Unmarshal(in.Node.Props, &props)
	}
	sections := buildSections(ctx, in, items, props)
	return AppendRepeaterPanel(sections, in.Node, props, in.Tab, in.Labels), nil
}

func buildSections(ctx context.Context, in InspectorInput, items []InspectorSchemaItem, props map[string]any) []InspectorSection {
	eff := effectiveControlValues(items, props, in.Device)
	buckets := map[string][]InspectorField{}
	used := map[string]int{}
	cornersDone := false
	hideOnDone := false
	for _, ctl := range items {
		if ctl.Hidden || !inspectorFieldVisible(ctl.Key, props) {
			continue
		}
		sec := ctl.Section
		if sec == "" {
			sec = "content"
		}
		if isCornerKey(ctl.Key) {
			if cornersDone {
				continue
			}
			cornersDone = true
			buckets[sec] = append(buckets[sec], cornersField(ctl, props, in.Labels))
			continue
		}
		if isCornerTailKey(ctl.Key) {
			continue
		}
		// 三端隐藏是同一件事的三个取值，竖排三行复选框既占地方又看不出是一组。
		if isHideOnKey(ctl.Key) {
			if hideOnDone {
				continue
			}
			hideOnDone = true
			buckets[sec] = append(buckets[sec], hideOnField(items, props))
			continue
		}
		if isHideOnTailKey(ctl.Key) {
			continue
		}
		f := inspectorFieldOf(ctx, ctl, props, in)
		if f.Key == "" {
			continue
		}
		if len(ctl.ShowIf) > 0 {
			f.ShowIf = core.ShowIfExpr(ctl.ShowIf)
			f.CondHidden = !core.ShowIfVisible(ctl.ShowIf, eff)
		}
		// 被条件隐藏的字段不算「已用到」：否则整组会被顶成展开态，作者点开一片空组。
		if !f.CondHidden && (f.Value != "" || f.Bool || hasSubValue(f.Inputs)) {
			used[sec]++
		}
		buckets[sec] = append(buckets[sec], f)
	}
	out := make([]InspectorSection, 0, len(SectionKeys))
	seen := map[string]bool{}
	for _, key := range SectionKeys {
		if !sectionInTab(key, in.Tab) {
			continue
		}
		fields := buckets[key]
		if len(fields) == 0 {
			continue
		}
		seen[key] = true
		out = append(out, InspectorSection{
			Key: key, Title: in.Labels.sectionTitle(key), Fields: fields, Used: used[key],
			// 基础样式（一等视觉字段）与圆角常开：它们属于「每屏都可能调」的外观项，
			// 埋进折叠组等于没有；customCss 仍留在最后的折叠组作兜底。
			Open: used[key] > 0 || key == "content" || key == "style" || key == "radius" || len(out) == 0,
		})
	}
	rest := make([]string, 0, 4)
	for k := range buckets {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		if !sectionInTab(k, in.Tab) {
			continue
		}
		out = append(out, InspectorSection{Key: k, Title: in.Labels.sectionTitle(k), Fields: buckets[k], Used: used[k], Open: used[k] > 0 || len(out) == 0})
	}
	return out
}

func sectionInTab(section, tab string) bool {
	switch tab {
	case "content":
		return section == "content"
	case "style":
		// 「样式」页签 = 全部外观分组：基础样式、箭头(arrow)、圆点(dot)，
		// 以及 layout 之后的各组。arrow / dot 走这条默认放行，
		// 顺序由 SectionKeys 决定，不在这里重复列举。
		return section != "content"
	}
	return true
}

func inspectorFieldOf(ctx context.Context, ctl InspectorSchemaItem, props map[string]any, in InspectorInput) InspectorField {
	f := InspectorField{
		Key: ctl.Key, Label: ctl.Label,
		Min: ctl.Min, Max: ctl.Max, Step: ctl.Step,
		MaxLen: ctl.MaxLen, Placeholder: ctl.Placeholder,
	}
	if f.Label == "" {
		f.Label = ctl.Key
	}
	value := propString(props, ctl.Key)
	switch ctl.Kind {
	case "entityref":
		f.UI = "select"
		f.Value = value
		refKind := ""
		if len(ctl.Options) > 0 {
			refKind = ctl.Options[0].Value
		}
		f.Options = entityRefOptions(ctx, in, refKind, value)
		if refKind == "navigation" && in.ProjectID != "" && in.Ports.NavigationKinds != nil {
			f.NavNewRef = refKind
			f.KindOptions = in.Ports.NavigationKinds()
			f.Extra = true
		}
	case "multientityref":
		f.UI = "multientityref"
		f.Value = value
		selected := map[string]bool{}
		for _, id := range strings.Split(value, ",") {
			if id = strings.TrimSpace(id); id != "" {
				selected[id] = true
			}
		}
		for _, kindOpt := range ctl.Options {
			for _, o := range entityRefOptions(ctx, in, kindOpt.Value, "") {
				if o.Value == "" {
					continue
				}
				f.Options = append(f.Options, InspectorOption{Value: o.Value, Label: o.Label, Selected: selected[o.Value]})
			}
		}
	case "rangelist":
		f.UI = "rangelist"
		f.Value = value
		f.Rows = parseRangeRows(value)
	case "bool":
		f.UI = "bool"
		f.Bool = value == "true"
	case "select":
		f.UI = "select"
		f.Numeric = ctl.Numeric
		if ctl.Numeric && value == "0" {
			hasZero := false
			for _, o := range ctl.Options {
				if o.Value == "0" {
					hasZero = true
					break
				}
			}
			if !hasZero {
				value = ""
			}
		}
		f.Value = value
		for _, o := range ctl.Options {
			f.Options = append(f.Options, InspectorOption{Value: o.Value, Label: o.Label, Selected: o.Value == value})
		}
		// 短枚举平铺成一行单选按钮：下拉要多点一次才看得到全部选项，
		// 而几个短标签平铺后正好一行。长标签 / 同名选项仍保留下拉。
		// 有 default= 声明 = 封闭取值域（如「富文本/纯文本」）：作者只能二选一，
		// 清空没有意义，不再补「（默认）」按钮 —— 那个按钮点下去与选默认项等价。
		if ok, needDefault := segmentPlan(f.Options); ok {
			f.UI = "segment"
			f.SegmentDefault = needDefault && ctl.Default == ""
		} else {
			f.SegmentDefault = noEmptyOption(f.Options) && ctl.Default == ""
		}
	case "datetime":
		f.UI = "datetime"
		f.Value = inspectorDateTimeValue(value)
	case "textarea":
		f.UI = "textarea"
		f.Value = value
	case "text":
		// 短文本（按钮文案、标签、价格、短标题等，maxlen 1..120）用单行输入，
		// 长段落文案（未限制或超过 120 字符）才用多行文本框。
		if ctl.MaxLen > 0 && ctl.MaxLen <= 120 {
			f.UI = "text"
		} else {
			f.UI = "textarea"
		}
		f.Value = value
	case "richtext":
		f.UI = "richtext"
		f.Slot = "richtext"
		f.Value = value
	case "slider":
		f.UI = "slider"
		f.Value = value
		if f.Step == 0 {
			f.Step = 1
		}
	case "int", "number":
		f.UI = "number"
		f.Value = value
		if f.Step == 0 {
			f.Step = 1
		}
	case "color":
		f.UI = "color"
		f.Slot = "color"
		f.Value = value
	case "spacing", "margin":
		f.UI = "spacing"
		f.Slot = "spacing"
		f.Inputs = spacingInputs(props, ctl.Key, in.Labels)
	case "boxspacing":
		f.UI = "boxspacing"
		f.Slot = "boxspacing"
	case "rselect":
		f.UI = "rselect"
		f.Slot = "rselect"
	case "rtext":
		f.UI = "rtext"
		f.Slot = "rtext"
		f.Inputs = responsiveTextInputs(props, ctl.Key, in.Labels)
	case "ralign":
		// 三端对齐（left/center/right）：取值域封闭，客户端渲染成三选一。
		f.UI = "ralign"
		f.Slot = "ralign"
		f.Inputs = responsiveTextInputs(props, ctl.Key, in.Labels)
	case "gridpos":
		// 九宫格位置：九个单元格由服务端生成，模板只负责画格子。
		f.UI = "gridpos"
		f.Value = value
		f.GridCells = gridPosCells(value)
	case "rsize":
		// 三端尺寸：客户端按当前设备重读值，服务端只给 desktop 值占位。
		f.UI = "rsize"
		f.Slot = "rsize"
		f.Value = value
	case "classes":
		f.UI = "classes"
		f.Value = value
		if f.Placeholder == "" {
			f.Placeholder = in.Labels.PhClasses
		}
	case "cssdecls":
		f.UI = "cssdecls"
		f.Value = value
		if f.Placeholder == "" {
			f.Placeholder = in.Labels.PhCSSDecls
		}
	case "media":
		f.UI = "media"
		f.Slot = "media"
		f.Value = value
	case "mediaList":
		f.UI = "mediaList"
		f.Slot = "mediaList"
		f.Value = propListString(props, ctl.Key)
	case "dimension":
		f.UI = "dimension"
		f.Slot = "dimension"
		f.Value = value
		if f.Placeholder == "" {
			f.Placeholder = in.Labels.PhDimension
		}
	case "ratio":
		// 自定义宽高比：两个正整数输入，存储仍是同一个字符串键（"w / h"）。
		f.UI = "ratio"
		f.Value = value
		f.Inputs = ratioInputs(props, ctl.Key)
	case "icon":
		// 图标名：走 slot 由浏览器侧的弹层选择器填充（图标上千个，服务端不铺列表）。
		f.UI = "icon"
		f.Slot = "icon"
		f.Value = value
	case "collectionfield", "bindingfield":
		f.UI = ctl.Kind
		f.Slot = ctl.Kind
		f.Value = value
	case "workflow":
		// 条件工作流是一整套规则卡片，不是一个输入框：服务端只留挂载点，
		// 面板由浏览器侧的 controls/workflow.ts 渲染（与 media / icon 同一套 slot 机制）。
		f.UI = "workflow"
		f.Slot = "workflow"
	case "kv":
		// 键值数组绑定槽（table.rows / list.items）：由 attachDynamicBindings 挂载 ⚡ 绑定入口，不渲染文本输入框。
		f.UI = "kv"
		f.Slot = "kv"
	case "articlepicker":
		// 文章选择器要现搜现挑再调顺序：服务端只留挂载点，面板由
		// 浏览器侧的 controls/articlepicker.ts 渲染（同样走 slot 机制）。
		f.UI = "articlepicker"
		f.Slot = "articlepicker"
		f.Value = value
	default:
		f.UI = "text"
		f.Value = value
	}
	return f
}

// inspectorDateTimeValue 仅做原生输入显示转换；无时区值与编译器一样按 UTC 解释。
func inspectorDateTimeValue(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return parsed.UTC().Format("2006-01-02T15:04:05.999")
		}
	}
	return ""
}

func entityRefOptions(ctx context.Context, in InspectorInput, refKind, selected string) []InspectorOption {
	out := []InspectorOption{{Value: "", Label: in.Labels.NavAny, Selected: selected == ""}}
	if in.Ports.EntityRefOptions == nil || refKind == "navigation" {
		return out
	}
	if in.ProjectID == "" {
		return out
	}
	out = append(out, in.Ports.EntityRefOptions(ctx, in.ProjectID, refKind, selected)...)
	return out
}

func cornersField(ctl InspectorSchemaItem, props map[string]any, labels Labels) InspectorField {
	f := InspectorField{Key: ctl.Key, Label: ctl.Label, UI: "corners", Slot: "corners"}
	if f.Label == "" {
		f.Label = labels.Corners
	}
	// 三端合并控件一次管四个角（还带设备切换），标签用组名而不是首个角的标签。
	if _, _, ok := radiusCornerKey(ctl.Key); ok {
		f.Label = labels.Corners
	}
	if strings.HasSuffix(ctl.Key, "radiusTL") {
		base := strings.TrimSuffix(ctl.Key, "TL")
		for _, pair := range []struct{ suffix, label string }{
			{"TL", labels.TopLeft}, {"TR", labels.TopRight},
			{"BR", labels.BottomRight}, {"BL", labels.BottomLeft},
		} {
			f.Inputs = append(f.Inputs, InspectorSubInput{Path: base + pair.suffix, Label: pair.label, Value: propString(props, base+pair.suffix)})
		}
		return f
	}
	// 三端圆角：只给客户端一个键（桌面左上），客户端按当前设备读 prefix+device+corner。
	base := strings.TrimSuffix(ctl.Key, "desktop.topLeft")
	for _, pair := range []struct{ suffix, label string }{
		{"desktop.topLeft", labels.TopLeft}, {"desktop.topRight", labels.TopRight},
		{"desktop.bottomRight", labels.BottomRight}, {"desktop.bottomLeft", labels.BottomLeft},
	} {
		f.Inputs = append(f.Inputs, InspectorSubInput{Path: base + pair.suffix, Label: pair.label, Value: propString(props, base+pair.suffix)})
	}
	return f
}

func spacingInputs(props map[string]any, key string, labels Labels) []InspectorSubInput {
	out := make([]InspectorSubInput, 0, 12)
	for _, bp := range []struct{ key, label string }{
		{"desktop", labels.BpDesktop}, {"tablet", labels.BpTablet}, {"mobile", labels.BpMobile},
	} {
		for _, dir := range []struct{ key, label string }{
			{"top", labels.DirTop}, {"right", labels.DirRight}, {"bottom", labels.DirBottom}, {"left", labels.DirLeft},
		} {
			path := fmt.Sprintf("%s.%s.%s", key, bp.key, dir.key)
			out = append(out, InspectorSubInput{Path: path, Label: bp.label + dir.label, Value: propString(props, path), Placeholder: "0px"})
		}
	}
	return out
}

func responsiveTextInputs(props map[string]any, key string, labels Labels) []InspectorSubInput {
	out := make([]InspectorSubInput, 0, 3)
	for _, bp := range []struct{ key, label string }{
		{"desktop", labels.BpDesktop}, {"tablet", labels.BpTablet}, {"mobile", labels.BpMobile},
	} {
		path := key + "." + bp.key
		out = append(out, InspectorSubInput{Path: path, Label: bp.label, Value: propString(props, path)})
	}
	return out
}

// ratioInputs 把自定义宽高比拆成宽 / 高两个输入；历史值（"10 10"、"16:9"）当场归一化，
// 作者看到的就是他实际会存下去的形状。
func ratioInputs(props map[string]any, key string) []InspectorSubInput {
	raw := propString(props, key)
	w, h, ok := core.ParseRatio(raw)
	ws, hs := "", ""
	if ok {
		ws, hs = strconv.Itoa(w), strconv.Itoa(h)
	}
	return []InspectorSubInput{
		{Path: key, Part: "w", Label: "宽", Value: ws, Placeholder: "16"},
		{Path: key, Part: "h", Label: "高", Value: hs, Placeholder: "9"},
	}
}

// effectiveControlValues 合并「props 里的值」与「ct default」，得到条件显示用的生效值。
// 作者没碰过的字段在 props 里没有这个键；只看 props 会让 showif=clickAction:link
// 这类判据在新建节点上永远看不到目标字段。浏览器侧按同一规则计算。
func effectiveControlValues(items []InspectorSchemaItem, props map[string]any, device string) map[string]string {
	out := make(map[string]string, len(items))
	for _, ctl := range items {
		path := ctl.Key
		if ctl.Kind == string(core.ControlRSelect) {
			values := core.ResponsiveString{Desktop: propString(props, path+".desktop"), Tablet: propString(props, path+".tablet"), Mobile: propString(props, path+".mobile")}
			index := 0
			if device == "tablet" {
				index = 1
			}
			if device == "mobile" {
				index = 2
			}
			if v := values.Effective(index); v != "" {
				out[path] = v
				continue
			}
		}
		if v := propString(props, ctl.Key); v != "" {
			out[ctl.Key] = v
			continue
		}
		out[ctl.Key] = ctl.Default
	}
	return out
}

func hasSubValue(inputs []InspectorSubInput) bool {
	for _, in := range inputs {
		if in.Value != "" {
			return true
		}
	}
	return false
}

// radiusCornerKey 识别通用层三端圆角的四角键：advanced.radius.<device>.<corner>。
// 组件级 radiusTL 家族没有设备段（单端存储），仍由后缀判据处理。
func radiusCornerKey(key string) (device, corner string, ok bool) {
	for _, d := range []string{"desktop", "tablet", "mobile"} {
		for _, c := range []string{"topLeft", "topRight", "bottomRight", "bottomLeft"} {
			if strings.HasSuffix(key, ".radius."+d+"."+c) {
				return d, c, true
			}
		}
	}
	return "", "", false
}

// isCornerKey 判断是否为四角圆角的首个字段（桌面左上）：组内只渲染一个合并控件，
// 设备切换与三端读写由客户端 cornersControl 按当前设备完成。
func isCornerKey(key string) bool {
	if strings.HasSuffix(key, "radiusTL") {
		return true
	}
	device, corner, ok := radiusCornerKey(key)
	return ok && device == "desktop" && corner == "topLeft"
}

func isCornerTailKey(key string) bool {
	if strings.HasSuffix(key, "radiusTR") || strings.HasSuffix(key, "radiusBR") || strings.HasSuffix(key, "radiusBL") {
		return true
	}
	_, _, ok := radiusCornerKey(key)
	return ok && !isCornerKey(key)
}

// isHideOnKey 判断是否是「按设备隐藏」三个开关的第一个（桌面）。
func isHideOnKey(key string) bool {
	return strings.HasSuffix(key, ".desktop") && strings.Contains(key, "hideOn")
}

// isHideOnTailKey 判断是否是「按设备隐藏」的其余两个 —— 它们随第一个合并渲染。
func isHideOnTailKey(key string) bool {
	if !strings.Contains(key, "hideOn") {
		return false
	}
	return strings.HasSuffix(key, ".tablet") || strings.HasSuffix(key, ".mobile")
}

// hideOnField 把三个设备的隐藏开关合成一行：三个按钮各自独立开合，
// 而不是三行带标签的复选框 —— 它们是同一件事的三个取值。
//
// 不设 Slot：模板里 `f.Slot != ""` 的分支排在 `f.UI` 之前，
// 设了会输出一个无人填充的空占位（slot 是「客户端就地填充」的通道，
// 这个字段由模板直接渲染，不需要它）。
func hideOnField(items []InspectorSchemaItem, props map[string]any) InspectorField {
	f := InspectorField{Key: "hideOn", Label: "按设备隐藏", UI: "hideon"}
	labels := map[string]string{"desktop": "桌面", "tablet": "平板", "mobile": "手机"}
	for _, ctl := range items {
		if !strings.Contains(ctl.Key, "hideOn") {
			continue
		}
		device := ctl.Key[strings.LastIndex(ctl.Key, ".")+1:]
		label := labels[device]
		if label == "" {
			continue
		}
		value := "false"
		if propString(props, ctl.Key) == "true" {
			value = "true"
		}
		f.Inputs = append(f.Inputs, InspectorSubInput{Path: ctl.Key, Label: label, Value: value})
	}
	return f
}

func inspectorFieldVisible(key string, props map[string]any) bool {
	switch {
	case key == "visual.bgPositionXY":
		return propString(props, "visual.bgPosition") == "custom"
	case key == "visual.bgSizeValue":
		return propString(props, "visual.bgSize") == "custom"
	case strings.HasPrefix(key, "drawer.") && key != "drawer.enabled":
		return propString(props, "drawer.enabled") == "true"
	case key == "styleEx.shapeDividerPosition", key == "styleEx.shapeColor":
		return propString(props, "styleEx.shapeDivider") != ""
	case key == "plainTag":
		// 只有纯文本需要选「独占一段 / 接在文字中间」：富文本由编辑器自己产出段落，
		// 这个字段对它没有意义。key 全仓唯一（只有 text 组件声明），按名判断安全。
		return propString(props, "mode") == "plaintext"
	}
	return true
}

const (
	// segmentChipsMax 是一行按钮总数上限（含「（默认）」）。
	segmentChipsMax = 5
	// segmentWidthMax 是一行按钮的总宽度预算，单位为半角字符宽（≈6.4px）。
	//
	// 实测校准：检查器内容区 251px，「边框样式」五个按钮（（默认）+ 四个双字）
	// 实测 250px 正好一行 —— 折合约 39 单位，取 40 留一点余量。
	// 不按字符数算：汉字占两倍宽，按字符算会把「（默认）」这类全角标签算轻一半。
	segmentWidthMax = 40
)

// segmentChipWidth 估算一个按钮的显示宽度：全角字符算 2、半角算 1，
// 再加固定开销 —— 左右内边距 16px + 边框 2px + 间距 4px ≈ 3.4 单位。
//
// 不做真实字体测量：检查器宽度随面板缩放变化，用固定预算保证
// 「同一份 schema 在各种缩放下都不会挤成两行」比贴合某一次测量更重要。
func segmentChipWidth(label string) int {
	width := 3
	for _, r := range label {
		if r > 0x7F {
			width += 2
		} else {
			width++
		}
	}
	return width
}

// noEmptyOption 判断选项表里是否没有空值项（空值项即「回到默认」）。
func noEmptyOption(options []InspectorOption) bool {
	for _, o := range options {
		if o.Value == "" {
			return false
		}
	}
	return true
}

// segmentPlan 判断一组选项能否平铺成分段单选。
//
// 判据是「点开下拉是否比直接看到更费事」：
//   - 按钮数不超过 5、总宽度不超过一行预算：再挤就要换行，不如一个下拉整齐；
//   - 每项标签不超宽：长标签（如「铺满视口(整页分页)」）平铺会撑破一行；
//   - 标签互不相同：同名选项平铺后无法分辨，只能靠 tooltip。
//
// 返回的 needDefault 表示要不要补一个「（默认）」按钮：选项里没有空值项时必须补，
// 否则选定任一值之后就再也回不到默认态（下拉里那个空项也是同样的问题）。
// 判定只影响呈现，提交路径仍是同一个 data-wb-path 与同一个值语义。
func segmentPlan(options []InspectorOption) (ok bool, needDefault bool) {
	if len(options) < 2 {
		return false, false
	}
	needDefault = noEmptyOption(options)
	chips := len(options)
	if needDefault {
		chips++
	}
	if chips > segmentChipsMax {
		return false, false
	}
	width := 0
	if needDefault {
		width += segmentChipWidth("（默认）")
	}
	seen := make(map[string]bool, len(options))
	for _, o := range options {
		label := strings.TrimSpace(o.Label)
		if label == "" || seen[label] {
			return false, false
		}
		seen[label] = true
		width += segmentChipWidth(label)
	}
	return width <= segmentWidthMax, needDefault
}

func propString(props map[string]any, path string) string {
	var cur any = props
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[seg]
		if !ok {
			return ""
		}
	}
	switch v := cur.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func propListString(props map[string]any, path string) string {
	var cur any = props
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[seg]
		if !ok {
			return ""
		}
	}
	list, ok := cur.([]any)
	if !ok {
		return ""
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		switch v := item.(type) {
		case string:
			out = append(out, v)
		case map[string]any:
			for _, key := range []string{"url", "src", "value"} {
				if s, ok := v[key].(string); ok && s != "" {
					out = append(out, s)
					break
				}
			}
		}
	}
	return strings.Join(out, "\n")
}

func parseRangeRows(raw string) []InspectorRangeRow {
	var rows []InspectorRangeRow
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if min, ok := strings.CutSuffix(part, "+"); ok {
			rows = append(rows, InspectorRangeRow{Min: min})
			continue
		}
		if lo, hi, ok := strings.Cut(part, "-"); ok {
			rows = append(rows, InspectorRangeRow{Min: lo, Max: hi})
			continue
		}
		rows = append(rows, InspectorRangeRow{Min: part})
	}
	return rows
}

type repeaterRow struct {
	Value string
	// Extras 按附加字段的控件类型存字符串：布尔存 "1"/"0"，其余原样存值。
	Extras map[string]string
}

func repeaterRowsOf(props map[string]any, spec *core.AlignedRepeaterSpec) []repeaterRow {
	raw, _ := props[spec.AlignKey].([]any)
	rows := make([]repeaterRow, 0, len(raw))
	for _, it := range raw {
		entry, _ := it.(map[string]any)
		row := repeaterRow{Extras: map[string]string{}}
		if v, ok := entry[spec.Field].(string); ok {
			row.Value = v
		}
		for _, ex := range spec.Extra {
			switch ex.Kind {
			case "", "bool":
				if b, ok := entry[ex.Key].(bool); ok && b {
					row.Extras[ex.Key] = "1"
				}
			case "number":
				// 数值字段统一按字符串读出，渲染成 number 输入；
				// 客户端 setExtra 会写回数值，保持 props 原类型一致。
				switch v := entry[ex.Key].(type) {
				case string:
					row.Extras[ex.Key] = v
				case float64:
					row.Extras[ex.Key] = strconv.FormatFloat(v, 'f', -1, 64)
				}
			default:
				if v, ok := entry[ex.Key].(string); ok {
					row.Extras[ex.Key] = v
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func renderRepeaterHTML(spec *core.AlignedRepeaterSpec, rows []repeaterRow, panelCount int, labels Labels) string {
	var b strings.Builder
	b.WriteString(`<div class="wb-repeater" data-wb-rep="` + html.EscapeString(spec.Type) +
		`" data-wb-rep-field="` + html.EscapeString(spec.Field) + `">`)
	for i, row := range rows {
		// 稳定路径给自动化与辅助技术定位：即使重排/增删，当前索引下的字段路径始终可推导。
		// 用 data-wb-rep-path 而非 data-wb-path —— 后者会被 inspector.ts 的提交委托接走，
		// 与 repeater 自身的 onchange 双写同一数组。
		path := "items[" + fmt.Sprint(i) + "]." + spec.Field
		if spec.AlignKey != "" {
			path = spec.AlignKey + "[" + fmt.Sprint(i) + "]." + spec.Field
		}
		b.WriteString(`<div class="wb-repeater-row" data-wb-rep-index="` + fmt.Sprint(i) +
			`" data-wb-rep-path="` + html.EscapeString(path) + `">`)
		b.WriteString(`<div class="wb-repeater-mid">`)
		placeholder := spec.Noun + fmt.Sprint(i+1) + " " + spec.Label
		b.WriteString(`<input type="text" data-wb-rep-input="` + fmt.Sprint(i) +
			`" value="` + html.EscapeString(row.Value) + `" placeholder="` + html.EscapeString(placeholder) + `">`)
		for _, ex := range spec.Extra {
			var field strings.Builder
			switch ex.Kind {
			case "", "bool":
				checked := ""
				if row.Extras[ex.Key] == "1" {
					checked = " checked"
				}
				field.WriteString(`<label class="wb-check-field"><input type="checkbox" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) + `"` + checked + `> ` + html.EscapeString(ex.Label) + `</label>`)
			case "select":
				// 当前值空时按组件默认取第一项：服务端不保存「未选」，下拉必须有一个落点。
				cur := row.Extras[ex.Key]
				if cur == "" && len(ex.Options) > 0 {
					cur = ex.Options[0].Value
				}
				field.WriteString(`<select data-wb-rep-extra="` + html.EscapeString(ex.Key) +
					`" data-wb-rep-index="` + fmt.Sprint(i) + `" data-wb-rep-kind="select" aria-label="` + html.EscapeString(ex.Label) + `">`)
				for _, opt := range ex.Options {
					sel := ""
					if opt.Value == cur {
						sel = " selected"
					}
					label := opt.Label
					if label == "" {
						label = opt.Value
					}
					field.WriteString(`<option value="` + html.EscapeString(opt.Value) + `"` + sel + `>` + html.EscapeString(label) + `</option>`)
				}
				field.WriteString(`</select>`)
			case "color":
				// 颜色用原生取色器 + 文本双写入：客户端 setExtra 读 value，文本改动即提交。
				field.WriteString(`<div class="wb-rep-inline"><input type="color" class="wb-rep-color" style="width:32px;height:28px;padding:0;border:1px solid var(--sky-c-border,#e5e7eb);border-radius:5px;flex:0 0 auto" value="` +
					cssColorInputValue(row.Extras[ex.Key]) +
					`" aria-label="` + html.EscapeString(ex.Label) + `"><input type="text" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) +
					`" data-wb-rep-kind="color" value="` + html.EscapeString(row.Extras[ex.Key]) +
					`" placeholder="#rrggbb / var(--sky-c-…)"></div>`)
			case "number":
				field.WriteString(`<input type="number" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) +
					`" data-wb-rep-kind="number" value="` + html.EscapeString(row.Extras[ex.Key]) +
					`" placeholder="` + html.EscapeString(ex.Label) + `">`)
			case "richtext":
				// 富文本在重复项行里退化为多行文本：行内空间放不下 Trix 编辑器，
				// 值仍是原样字符串，客户端 setExtra 读 value 即可写回。
				field.WriteString(`<textarea rows="2" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) +
					`" data-wb-rep-kind="richtext" placeholder="` + html.EscapeString(ex.Label) + `">` +
					html.EscapeString(row.Extras[ex.Key]) + `</textarea>`)
			case "datetime":
				field.WriteString(`<input type="text" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) +
					`" data-wb-rep-kind="datetime" value="` + html.EscapeString(row.Extras[ex.Key]) +
					`" placeholder="` + html.EscapeString(ex.Label) + ` (YYYY-MM-DD HH:MM:SS)">`)
			case "icon":
				field.WriteString(`<div class="wb-rep-inline"><input type="text" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) +
					`" data-wb-rep-kind="icon" value="` + html.EscapeString(row.Extras[ex.Key]) +
					`" placeholder="` + html.EscapeString(ex.Label) +
					`"><button type="button" class="wb-icon-pop wb-rep-icon-btn" data-wb-rep-icon="` + fmt.Sprint(i) +
					`" data-wb-rep-extra-key="` + html.EscapeString(ex.Key) +
					`" title="从图标库选择" aria-label="` + html.EscapeString(ex.Label) + `">＋</button></div>`)
			case "media":
				field.WriteString(`<div class="wb-rep-inline"><input type="text" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) +
					`" data-wb-rep-kind="media" value="` + html.EscapeString(row.Extras[ex.Key]) +
					`" placeholder="` + html.EscapeString(ex.Label) +
					`"><button type="button" class="wb-btn wb-btn-secondary wb-btn-sm" data-wb-rep-media="` + fmt.Sprint(i) +
					`" data-wb-rep-extra-key="` + html.EscapeString(ex.Key) + `">媒体库</button></div>`)
			default:
				field.WriteString(`<input type="text" data-wb-rep-extra="` +
					html.EscapeString(ex.Key) + `" data-wb-rep-index="` + fmt.Sprint(i) +
					`" data-wb-rep-kind="` + html.EscapeString(ex.Kind) + `" value="` + html.EscapeString(row.Extras[ex.Key]) +
					`" placeholder="` + html.EscapeString(ex.Label) + `">`)
			}
			if ex.ShowWhen == nil {
				b.WriteString(field.String())
				continue
			}
			hidden := ""
			visible := false
			for _, v := range ex.ShowWhen.Values {
				if row.Extras[ex.ShowWhen.Key] == v {
					visible = true
					break
				}
			}
			if !visible {
				hidden = " hidden"
			}
			b.WriteString(`<div class="wb-rep-extra-fld" data-wb-rep-cond="` +
				html.EscapeString(ex.ShowWhen.Key+"="+strings.Join(ex.ShowWhen.Values, "|")) + `"` + hidden + `>` +
				field.String() + `</div>`)
		}
		b.WriteString(`</div><div class="wb-repeater-acts">`)
		if i > 0 {
			b.WriteString(repeaterButton("↑", labels.MoveUp, "move", i, "-1", "wb-btn wb-btn-sm wb-btn-ghost"))
		}
		if i < len(rows)-1 {
			b.WriteString(repeaterButton("↓", labels.MoveDown, "move", i, "1", "wb-btn wb-btn-sm wb-btn-ghost"))
		}
		b.WriteString(repeaterButton("✕",
			strings.ReplaceAll(labels.Remove, "{noun}", spec.Noun),
			"remove", i, "", "wb-icon-btn"))
		b.WriteString(`</div></div>`)
	}
	b.WriteString(`<button type="button" class="wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add" data-wb-rep-op="add">` +
		html.EscapeString(spec.AddText) + `</button>`)
	// 批量导入 / 清空预设：用 data-wb-rep-op 的既有委托，客户端按 spec.field 把 JSON
	// 归一成对象数组后一次 commit；结构化组件同时补齐/裁剪 children，保持双写一致。
	b.WriteString(`<div class="wb-rep-batch" style="margin-top:8px;border-top:1px dashed var(--sky-c-border,#e5e7eb);padding-top:8px">` +
		`<textarea rows="3" class="wb-rep-batch-input" data-wb-rep-batch aria-label="批量 JSON 导入" placeholder="粘贴 JSON 数组（如 [{&quot;` +
		html.EscapeString(spec.Field) + `&quot;:&quot;文案&quot;}]）或每行一个文本" style="width:100%;box-sizing:border-box;font-size:12px;border:1px solid var(--sky-c-border,#e5e7eb);border-radius:5px;padding:6px"></textarea>` +
		`<div class="wb-rep-batch-acts" style="display:flex;gap:6px;margin-top:6px">` +
		`<button type="button" class="wb-btn wb-btn-secondary wb-btn-sm" data-wb-rep-op="import">批量导入</button>` +
		`<button type="button" class="wb-btn wb-btn-ghost wb-btn-sm" data-wb-rep-op="clear">清空全部</button>` +
		`</div></div>`)
	// 原子组件（Plain）的条目没有对应面板，不报「数量不一致」——只报总数。
	if spec.Plain {
		b.WriteString(`<p class="wb-empty">共 ` + fmt.Sprint(len(rows)) + ` 项</p></div>`)
		return b.String()
	}
	b.WriteString(`<p class="wb-empty"`)
	if len(rows) != panelCount {
		b.WriteString(` style="color: var(--c-danger, #d93425)"`)
	}
	b.WriteString(`>`)
	if len(rows) == panelCount {
		b.WriteString(html.EscapeString(fillRepeaterText(labels.Matched, map[string]string{
			"{noun}": spec.Noun, "{count}": fmt.Sprint(len(rows)),
		})))
	} else {
		b.WriteString(html.EscapeString(fillRepeaterText(labels.Mismatch, map[string]string{
			"{noun}": spec.Noun, "{rows}": fmt.Sprint(len(rows)), "{panels}": fmt.Sprint(panelCount),
		})))
	}
	b.WriteString(`</p></div>`)
	return b.String()
}

// cssColorInputValue 把重复项行里的颜色归一成原生取色器能识别的 #rrggbb。
// var()/命名色/非法值一律回落到黑色 —— 取色器只是快捷入口，真实值仍由旁边的文本框承载。
func cssColorInputValue(v string) string {
	if len(v) == 7 && v[0] == '#' {
		ok := true
		for _, r := range v[1:] {
			if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
				ok = false
				break
			}
		}
		if ok {
			return v
		}
	}
	if len(v) == 4 && v[0] == '#' {
		if r, e1 := strconv.ParseUint(v[1:2], 16, 8); e1 == nil {
			if g, e2 := strconv.ParseUint(v[2:3], 16, 8); e2 == nil {
				if b, e3 := strconv.ParseUint(v[3:4], 16, 8); e3 == nil {
					return fmt.Sprintf("#%02x%02x%02x%02x%02x%02x", r, r, g, g, b, b)
				}
			}
		}
	}
	return "#000000"
}

func fillRepeaterText(text string, values map[string]string) string {
	for k, v := range values {
		text = strings.ReplaceAll(text, k, v)
	}
	return text
}

func repeaterButton(text, title, op string, index int, to, cls string) string {
	s := `<button type="button" class="` + cls + `" data-wb-rep-op="` + op +
		`" data-wb-rep-index="` + fmt.Sprint(index) + `"`
	if to != "" {
		s += ` data-wb-rep-to="` + to + `"`
	}
	return s + ` title="` + html.EscapeString(title) + `">` + html.EscapeString(text) + `</button>`
}

// AppendRepeaterPanel 把结构型组件的重复项面板并入内容分组。
func AppendRepeaterPanel(sections []InspectorSection, node *DocNode, props map[string]any, tab string, labels Labels) []InspectorSection {
	if tab == "style" || tab == "motion" || node == nil {
		return sections
	}
	spec := core.AlignedRepeaterFor(node.Type)
	if spec == nil {
		return sections
	}
	field := InspectorField{
		Key:  "__repeater",
		HTML: renderRepeaterHTML(spec, repeaterRowsOf(props, spec), len(node.Children), labels),
	}
	// 重复项是组件的主内容（折叠项、页签、菜单项本身），固定排在内容页第一位：
	// 作者打开面板第一眼就该看到「有哪些项、增删在哪」，参数类字段往后排。
	for i := range sections {
		if sections[i].Key == "content" {
			sections[i].Fields = append([]InspectorField{field}, sections[i].Fields...)
			return sections
		}
	}
	return append([]InspectorSection{{Key: "content", Title: labels.sectionTitle("content"), Open: true, Fields: []InspectorField{field}}}, sections...)
}
