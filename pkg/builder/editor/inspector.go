package editor

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"slices"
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

// OutlineNodeView 是大纲树模板的节点视图：只带文档展示事实与预计算的显隐，
// HTML 结构与取词归 Jet 模板 fragments/outline_tree.html。
type OutlineNodeView struct {
	ID          string
	Type        string
	Label       string
	Named       bool
	Selected    bool
	Hidden      bool
	Locked      bool
	HasChildren bool
	Show        bool
	Children    []OutlineNodeView
}

// BuildOutlineView 把文档节点投影成大纲树视图数据；filter 为小写关键字。
func BuildOutlineView(nodes []OutlineNode, selectedID, filter string) []OutlineNodeView {
	out := make([]OutlineNodeView, 0, len(nodes))
	for i := range nodes {
		out = append(out, outlineNodeView(&nodes[i], selectedID, filter))
	}
	return out
}

func outlineNodeView(n *OutlineNode, selectedID, filter string) OutlineNodeView {
	children := make([]OutlineNodeView, 0, len(n.Children))
	for i := range n.Children {
		children = append(children, outlineNodeView(&n.Children[i], selectedID, filter))
	}
	return OutlineNodeView{
		ID: n.ID, Type: n.Type, Label: outlineLabel(n),
		Named: strings.TrimSpace(n.Name) != "", Selected: n.ID == selectedID,
		Hidden: n.Hidden, Locked: n.Locked, HasChildren: len(n.Children) > 0,
		Show: filter == "" || outlineSubtreeHit(n, filter), Children: children,
	}
}

func outlineLabel(n *OutlineNode) string {
	if strings.TrimSpace(n.Name) != "" {
		return n.Name
	}
	if meta, ok := core.PaletteOf(n.Type); ok && strings.TrimSpace(meta.DisplayName) != "" {
		return meta.DisplayName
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
	Group string
	Value string
	Label string
	// Any 表示「不限」空值项：文案由模板取词，Go 不拼成品句。
	Any bool
	// Kind 是导航位置类型（header / header_mobile / footer / footer_mobile），
	// 标签由模板按类型取词；Label 只承载业务标题。
	Kind     string
	Selected bool
}

// InspectorSubInput 是多输入控件的子输入。
type InspectorSubInput struct {
	Path        string
	Value       string
	Placeholder string

	// Part 是「一个字段拆成多个输入」时的子键（如 ratio 的 w / h）。
	// 客户端按它把多个输入合成同一个存储值。
	Part string

	// Bp / Dir / Corner 是子输入的语义坐标，标签归模板按这三者取词。
	Bp     string
	Dir    string
	Corner string
}

// InspectorRangeRow 是区间列表的一行。
type InspectorRangeRow struct {
	Min string
	Max string
}

// InspectorGridCell 是九宫格的一个单元格。
type InspectorGridCell struct {
	Value    string
	Row      string
	Col      string
	Selected bool
}

// gridPosCells 生成九宫格的九个单元格（行优先：上中下 × 左中右）。
// 空值等同左上 —— 与 heading 的 CSS 默认一致，所以空值时高亮左上那一格。
func gridPosCells(current string) []InspectorGridCell {
	rows := []struct{ key string }{
		{"top"}, {"middle"}, {"bottom"},
	}
	cols := []struct{ key string }{
		{"left"}, {"center"}, {"right"},
	}
	cells := make([]InspectorGridCell, 0, 9)
	for _, r := range rows {
		for _, c := range cols {
			value := r.key + "-" + c.key
			selected := current == value || (current == "" && value == "top-left")
			cells = append(cells, InspectorGridCell{Value: value, Row: r.key, Col: c.key, Selected: selected})
		}
	}
	return cells
}

// InspectorField 是渲染后的一个字段。
type InspectorField struct {
	Key   string
	Label string

	// Breakpoint 是分端列数的设备，显示名称由模板取词。
	Breakpoint  string
	PerView     bool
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

	// Repeater 是结构型组件重复项面板的视图数据；HTML 与取词归 Jet 模板。
	Repeater *RepeaterPanelView

	// UseGroupLabel 表示圆角合并控件应显示分组名（wbInsCorners），而不是首个角的标签。
	UseGroupLabel bool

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

	// ThemeOverride 表示节点级颜色/字号硬覆盖了全局主题令牌。
	ThemeOverride bool
}

// InspectorSection 是一个折叠分组。
type InspectorSection struct {
	Key    string
	Open   bool
	Fields []InspectorField
}

// SectionKeys 是检查器分组的固定顺序。
// custom 永远在最后：自定义 CSS 是兜底手段，作者先看常规选项，不够用才往下翻。
// arrow / dot 紧跟 style：轮播的箭头、圆点字段原先全堆在「基础样式」里，
// 一长条看不出主次。它们仍归「样式」页签（sectionInTab），只是各自成组。
var SectionKeys = []string{"content", "style", "arrow", "dot", "layout", "background", "border", "radius", "transform", "motion", "hover", "responsive", "logic", "custom"}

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
	// 卡片列表的集合与组件一一对应。手动模式不加载后台选项，后台模式不展示手工条目。
	if in.Node != nil {
		if spec := core.AlignedRepeaterFor(in.Node.Type); spec != nil && spec.AlignKey == "staticItems" {
			if props == nil {
				props = map[string]any{}
			}
			mode := propString(props, "dataMode")
			if mode == "" {
				mode = "static"
				if propString(props, "collectionSource") != "" {
					mode = "collection"
				}
				props["dataMode"] = mode
			}
			visible := items[:0]
			for _, ctl := range items {
				if ctl.Key == "collectionSource" {
					continue
				}
				if mode == "static" && (ctl.Kind == "bindingfield" || ctl.Section == "collection" && ctl.Key != "pageSize" && ctl.Key != "page") {
					continue
				}
				if ctl.Section == "collection" {
					ctl.Section = "content"
				}
				visible = append(visible, ctl)
			}
			items = visible
		}
	}
	sections := buildSections(ctx, in, items, props)
	return AppendRepeaterPanel(sections, in.Node, props, in.Tab), nil
}

func buildSections(ctx context.Context, in InspectorInput, items []InspectorSchemaItem, props map[string]any) []InspectorSection {
	eff := effectiveControlValues(items, props, in.Device)
	buckets := map[string][]InspectorField{}
	used := map[string]bool{}
	cornersDone := false
	hideOnDone := false
	for _, ctl := range items {
		if ctl.Hidden || !inspectorFieldVisible(ctl.Key, props) {
			continue
		}
		if (ctl.Key == "advanced.syncGroup" || ctl.Key == "advanced.syncRole") && (in.Node == nil || !core.SupportsSync(in.Node.Type)) {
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
			buckets[sec] = append(buckets[sec], cornersField(ctl, props))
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
			used[sec] = true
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
			Key: key, Fields: fields,
			// 基础样式（一等视觉字段）与圆角常开：它们属于「每屏都可能调」的外观项，
			// 埋进折叠组等于没有；customCss 仍留在最后的折叠组作兜底。
			Open: used[key] || key == "content" || key == "style" || key == "radius" || len(out) == 0,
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
		out = append(out, InspectorSection{Key: k, Fields: buckets[k], Open: used[k] || len(out) == 0})
	}
	return out
}

func sectionInTab(section, tab string) bool {
	if tab == "logic" || section == "logic" {
		return tab == "" || section == tab
	}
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
	if ctl.Kind == "slider" || ctl.Kind == "int" || ctl.Kind == "number" {
		if _, err := strconv.ParseFloat(ctl.Default, 64); err == nil {
			f.Placeholder = ctl.Default
		}
	}
	if in.Node != nil && in.Node.Type == "core.productList" {
		switch ctl.Key {
		case "filters", "toolbar", "ratingOptions", "priceBounds", "priceSlider":
			f.UI, f.Value = "catalog", value
			return f
		}
	}
	if ctl.Section == "layout" && columnField(&f, ctl, value) {
		f.PerView = strings.HasPrefix(ctl.Key, "perView") && props["displayMode"] != "grid" ||
			ctl.Key == "columns" && props["layout"] == "carousel"
		return f
	}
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
				o.Selected = selected[o.Value]
				f.Options = append(f.Options, o)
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
		// 仅标记生效项，保留原始值，避免打开面板就把未设置的字段算成已修改。
		// 空字符串本身也是合法选项（如不限、继承），不能用默认值覆盖它。
		selected := value
		hasDefault, hasEmpty := false, false
		for _, o := range ctl.Options {
			hasDefault = hasDefault || ctl.Default != "" && o.Value == ctl.Default
			hasEmpty = hasEmpty || o.Value == ""
		}
		if selected == "" && hasDefault && !hasEmpty {
			selected = ctl.Default
		}
		for _, o := range ctl.Options {
			f.Options = append(f.Options, InspectorOption{Value: o.Value, Label: o.Label, Selected: o.Value == selected})
		}
		f.SegmentDefault = !hasEmpty && !hasDefault
		// 短枚举平铺成一行单选按钮：下拉要多点一次才看得到全部选项，
		// 而几个短标签平铺后正好一行。长标签 / 同名选项仍保留下拉。
		// 有 default= 声明 = 封闭取值域（如「富文本/纯文本」）：作者只能二选一，
		// 清空没有意义，不再补「（默认）」按钮 —— 那个按钮点下去与选默认项等价。
		if len(f.Options) <= 7 && (ctl.Key == "advanced.shadow" || ctl.Key == "hoverShadow") {
			// 阴影以两行小样展示，额外一格留给清除操作。
			f.UI = "segment"
		} else if segmentPlan(f.Options, f.SegmentDefault) && !preferSelect(ctl.Key) {
			f.UI = "segment"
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
		f.Inputs = spacingInputs(props, ctl.Key)
	case "boxspacing":
		f.UI = "boxspacing"
		f.Slot = "boxspacing"
	case "rselect":
		f.UI = "rselect"
		f.Slot = "rselect"
	case "rtext":
		f.UI = "rtext"
		f.Slot = "rtext"
		f.Inputs = responsiveTextInputs(props, ctl.Key)
	case "ralign":
		// 三端对齐（left/center/right）：取值域封闭，客户端渲染成三选一。
		f.UI = "ralign"
		f.Slot = "ralign"
		f.Inputs = responsiveTextInputs(props, ctl.Key)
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
	case "cssdecls":
		f.UI = "cssdecls"
		f.Value = value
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
	case "articlepicker", "productpicker":
		// 有序选择器只保存逗号分隔的 ID，浏览器按需搜索和回填名称。
		f.UI = ctl.Kind
		f.Slot = ctl.Kind
		f.Value = value
	default:
		f.UI = "text"
		f.Value = value
	}
	lowerKey := strings.ToLower(ctl.Key)
	if f.UI == "color" || strings.Contains(lowerKey, "fontsize") || strings.Contains(lowerKey, "font-size") {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" && !strings.HasPrefix(trimmed, "var(--sky-") {
			f.ThemeOverride = true
		}
	}

	return f
}

// columnField 只收拢连续列数和每屏数量。数值边界来自组件声明，非连续枚举保留原控件。
func columnField(f *InspectorField, ctl InspectorSchemaItem, value string) bool {
	var device string
	switch ctl.Key {
	case "columns", "grid.columns.desktop", "perView.desktop", "perView", "perViewDesktop":
		device = "desktop"
	case "columnsTablet", "grid.columns.tablet", "perView.tablet", "perViewTablet":
		device = "tablet"
	case "columnsMobile", "grid.columns.mobile", "perView.mobile", "perViewMobile":
		device = "mobile"
	default:
		return false
	}
	lo, hi := ctl.Min, ctl.Max
	var modes []InspectorOption
	switch ctl.Kind {
	case "select":
		lo, hi = 0, 0
		for _, option := range ctl.Options {
			if option.Value == "" || option.Value == "auto" {
				modes = append(modes, InspectorOption{Value: option.Value})
				continue
			}
			n, err := strconv.Atoi(option.Value)
			if err != nil || n < 1 || strconv.Itoa(n) != option.Value || hi != 0 && n != hi+1 {
				return false
			}
			if lo == 0 {
				lo = n
			}
			hi = n
		}
		if lo == 0 || hi <= lo || len(modes) > 1 {
			return false
		}
		if ctl.Numeric && ctl.Default == "" && len(modes) == 0 {
			modes = append(modes, InspectorOption{Value: "0"})
		}
	case "slider", "int":
		if !ctl.Numeric || !strings.HasPrefix(ctl.Key, "perView") || hi <= lo || ctl.Step > 1 {
			return false
		}
		if lo == 0 {
			lo = 1
			modes = append(modes, InspectorOption{Value: "0"})
		}
	default:
		return false
	}
	f.UI, f.Breakpoint, f.Value = "columns", device, value
	f.Min, f.Max, f.Step, f.Numeric = lo, hi, 1, ctl.Numeric
	f.Options = modes
	f.Placeholder = ctl.Default
	return true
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
	out := []InspectorOption{{Value: "", Any: true, Selected: selected == ""}}
	if in.Ports.EntityRefOptions == nil || refKind == "navigation" {
		return out
	}
	if in.ProjectID == "" {
		return out
	}
	out = append(out, in.Ports.EntityRefOptions(ctx, in.ProjectID, refKind, selected)...)
	return out
}

func cornersField(ctl InspectorSchemaItem, props map[string]any) InspectorField {
	f := InspectorField{Key: ctl.Key, Label: ctl.Label, UI: "corners", Slot: "corners"}
	// 三端合并控件一次管四个角（还带设备切换），标签用组名而不是首个角的标签。
	if _, _, ok := radiusCornerKey(ctl.Key); ok {
		f.UseGroupLabel = true
	}
	// 三端圆角：只给客户端一个键（桌面左上），客户端按当前设备读 prefix+device+corner。
	base := strings.TrimSuffix(ctl.Key, "desktop.topLeft")
	for _, pair := range []struct{ suffix, corner string }{
		{"desktop.topLeft", "topLeft"}, {"desktop.topRight", "topRight"},
		{"desktop.bottomRight", "bottomRight"}, {"desktop.bottomLeft", "bottomLeft"},
	} {
		f.Inputs = append(f.Inputs, InspectorSubInput{Path: base + pair.suffix, Corner: pair.corner, Value: propString(props, base+pair.suffix)})
	}
	return f
}

func spacingInputs(props map[string]any, key string) []InspectorSubInput {
	out := make([]InspectorSubInput, 0, 12)
	for _, bp := range []string{"desktop", "tablet", "mobile"} {
		for _, dir := range []string{"top", "right", "bottom", "left"} {
			path := fmt.Sprintf("%s.%s.%s", key, bp, dir)
			out = append(out, InspectorSubInput{Path: path, Bp: bp, Dir: dir, Value: propString(props, path), Placeholder: "0px"})
		}
	}
	return out
}

func responsiveTextInputs(props map[string]any, key string) []InspectorSubInput {
	out := make([]InspectorSubInput, 0, 3)
	for _, bp := range []string{"desktop", "tablet", "mobile"} {
		path := key + "." + bp
		out = append(out, InspectorSubInput{Path: path, Bp: bp, Value: propString(props, path)})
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
		{Path: key, Part: "w", Value: ws, Placeholder: "16"},
		{Path: key, Part: "h", Value: hs, Placeholder: "9"},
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
	device, corner, ok := radiusCornerKey(key)
	return ok && device == "desktop" && corner == "topLeft"
}

func isCornerTailKey(key string) bool {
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
	f := InspectorField{Key: "hideOn", UI: "hideon"}
	for _, ctl := range items {
		if !strings.Contains(ctl.Key, "hideOn") {
			continue
		}
		device := ctl.Key[strings.LastIndex(ctl.Key, ".")+1:]
		if device != "desktop" && device != "tablet" && device != "mobile" {
			continue
		}
		value := "false"
		if propString(props, ctl.Key) == "true" {
			value = "true"
		}
		f.Inputs = append(f.Inputs, InspectorSubInput{Path: ctl.Key, Bp: device, Value: value})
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

// 字体、字重和数据源应保持稳定的下拉入口，不能因为选项变少就切成分段按钮。
func preferSelect(key string) bool {
	switch key[strings.LastIndexByte(key, '.')+1:] {
	case "fontFamily", "fontWeight", "source", "sortBy", "dataSource", "categoryId", "templateId":
		return true
	}
	return false
}

// segmentPlan 判断一组选项能否平铺成分段单选。
//
// 判据是「点开下拉是否比直接看到更费事」：
//   - 按钮数不超过 5、总宽度不超过一行预算：再挤就要换行，不如一个下拉整齐；
//   - 每项标签不超宽：长标签（如「铺满视口(整页分页)」）平铺会撑破一行；
//   - 标签互不相同：同名选项平铺后无法分辨，只能靠 tooltip。
//
// 只为没有空选项且未声明有效默认值的字段预留清空按钮。
func segmentPlan(options []InspectorOption, needDefault bool) bool {
	if len(options) < 2 {
		return false
	}
	chips := len(options)
	if needDefault {
		chips++
	}
	if chips > segmentChipsMax {
		return false
	}
	width := 0
	if needDefault {
		width += segmentChipWidth("（默认）")
	}
	seen := make(map[string]bool, len(options))
	for _, o := range options {
		label := strings.TrimSpace(o.Label)
		if label == "" || seen[label] {
			return false
		}
		seen[label] = true
		width += segmentChipWidth(label)
	}
	return width <= segmentWidthMax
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

// RepeaterPanelView 是重复项面板的视图数据；DOM 与取词归 Jet 模板 fragments/repeater_panel.html。
type RepeaterPanelView struct {
	Type       string
	Field      string
	Noun       string
	AddText    string
	Plain      bool
	Total      int
	PanelCount int
	Matched    bool
	Rows       []RepeaterRowView
}

// RepeaterRowView 是重复项面板的一行。
type RepeaterRowView struct {
	Index        int
	InputIndex   string
	Label        string
	Value        string
	Path         string
	Placeholder  string
	Extras       []RepeaterExtraView
	ShowMoveUp   bool
	ShowMoveDown bool
}

// RepeaterExtraView 是行内附加字段的视图。
type RepeaterExtraView struct {
	Key        string
	Label      string
	Kind       string
	RawKind    string
	Index      string
	Value      string
	Checked    bool
	ColorValue string
	Options    []RepeaterOptionView
	HasCond    bool
	Cond       string
	Hidden     bool
}

// RepeaterOptionView 是行内下拉的一个选项。
type RepeaterOptionView struct {
	Value    string
	Label    string
	Selected bool
}

func buildRepeaterPanelView(spec *core.AlignedRepeaterSpec, rows []repeaterRow, panelCount int) *RepeaterPanelView {
	view := &RepeaterPanelView{
		Type: spec.Type, Field: spec.Field, Noun: spec.Noun, AddText: spec.AddText,
		Plain: spec.Plain, Total: len(rows), PanelCount: panelCount, Matched: len(rows) == panelCount,
		Rows: make([]RepeaterRowView, 0, len(rows)),
	}
	for i, row := range rows {
		// 稳定路径给自动化与辅助技术定位：即使重排/增删，当前索引下的字段路径始终可推导。
		// 用 data-wb-rep-path 而非 data-wb-path —— 后者会被 inspector.ts 的提交委托接走，
		// 与 repeater 自身的 onchange 双写同一数组。
		path := "items[" + fmt.Sprint(i) + "]." + spec.Field
		if spec.AlignKey != "" {
			path = spec.AlignKey + "[" + fmt.Sprint(i) + "]." + spec.Field
		}
		rowView := RepeaterRowView{
			Index: i, InputIndex: fmt.Sprint(i), Label: spec.Label, Value: row.Value, Path: path,
			Placeholder: spec.Noun + fmt.Sprint(i+1) + " " + spec.Label,
			ShowMoveUp:  i > 0, ShowMoveDown: i < len(rows)-1,
			Extras: make([]RepeaterExtraView, 0, len(spec.Extra)),
		}
		for _, ex := range spec.Extra {
			ev := RepeaterExtraView{
				Key: ex.Key, Label: ex.Label, Kind: ex.Kind, RawKind: ex.Kind,
				Index: fmt.Sprint(i), Value: row.Extras[ex.Key],
				Checked: row.Extras[ex.Key] == "1", ColorValue: cssColorInputValue(row.Extras[ex.Key]),
			}
			switch ex.Kind {
			case "", "bool":
				ev.Kind = "bool"
			case "select":
				// 当前值空时按组件默认取第一项：服务端不保存「未选」，下拉必须有一个落点。
				cur := row.Extras[ex.Key]
				if cur == "" && len(ex.Options) > 0 {
					cur = ex.Options[0].Value
				}
				for _, opt := range ex.Options {
					label := opt.Label
					if label == "" {
						label = opt.Value
					}
					ev.Options = append(ev.Options, RepeaterOptionView{Value: opt.Value, Label: label, Selected: opt.Value == cur})
				}
			}
			if ex.ShowWhen != nil {
				ev.HasCond = true
				ev.Cond = ex.ShowWhen.Key + "=" + strings.Join(ex.ShowWhen.Values, "|")
				ev.Hidden = true
				for _, v := range ex.ShowWhen.Values {
					if row.Extras[ex.ShowWhen.Key] == v {
						ev.Hidden = false
						break
					}
				}
			}
			rowView.Extras = append(rowView.Extras, ev)
		}
		view.Rows = append(view.Rows, rowView)
	}
	return view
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

// AppendRepeaterPanel 把结构型组件的重复项面板并入内容分组。
func AppendRepeaterPanel(sections []InspectorSection, node *DocNode, props map[string]any, tab string) []InspectorSection {
	if tab != "" && tab != "content" || node == nil {
		return sections
	}
	spec := core.AlignedRepeaterFor(node.Type)
	if spec == nil || spec.AlignKey == "staticItems" && propString(props, "dataMode") == "collection" {
		return sections
	}
	field := InspectorField{
		Key:      "__repeater",
		Repeater: buildRepeaterPanelView(spec, repeaterRowsOf(props, spec), len(node.Children)),
	}
	// 重复项是组件的主内容（折叠项、页签、菜单项本身），固定排在内容页第一位：
	// 作者打开面板第一眼就该看到「有哪些项、增删在哪」，参数类字段往后排。
	for i := range sections {
		if sections[i].Key == "content" {
			fields := sections[i].Fields
			at := 0
			if len(fields) > 0 && fields[0].Key == "dataMode" {
				at = 1
			}
			sections[i].Fields = slices.Insert(fields, at, field)
			return sections
		}
	}
	return append([]InspectorSection{{Key: "content", Open: true, Fields: []InspectorField{field}}}, sections...)
}
