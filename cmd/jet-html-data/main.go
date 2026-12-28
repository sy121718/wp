// 从后台 Jet 注册表生成 VS Code HTML 自定义数据，只补充原生元素的增强指令。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode"

	"go_wp/pkg/jsonx"
	"go_wp/pkg/view/engine"
	"go_wp/pkg/view/jet"
)

const output = "docs/html-custom-data.json"

type htmlData struct {
	Version float64     `json:"version"`
	Global  []attribute `json:"globalAttributes"`
	Tags    []tag       `json:"tags"`
}

type tag struct {
	Name       string      `json:"name"`
	Attributes []attribute `json:"attributes"`
}

type attribute struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	ValueSet    string  `json:"valueSet,omitempty"`
	Values      []value `json:"values,omitempty"`
}

type value struct {
	Name string `json:"name"`
}

func main() {
	check := flag.Bool("check", false, "核对已提交的编辑器数据")
	flag.Parse()
	if err := syncFile(output, *check, build(jet.AdminSugarRegistry())); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func syncFile(path string, check bool, data htmlData) error {
	b, err := jsonx.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if check {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, b) {
			return fmt.Errorf("%s 缺失或与注册表不一致，请运行 go run ./cmd/jet-html-data", path)
		}
		return nil
	}
	return os.WriteFile(path, b, 0644)
}

func build(reg *engine.SugarRegistry) htmlData {
	doc := htmlData{Version: 1.1, Global: []attribute{
		{Name: "x-case", Description: "用于 x-switch 的直接子元素或 template，匹配静态字符串。"},
		{Name: "x-default", Description: "用于 x-switch 最后一个直接子元素或 template，没有分支匹配时渲染。", ValueSet: "v"},
		{Name: "x-if", Description: "表达式为真时渲染当前元素。"},
		{Name: "x-for", Description: "循环输出当前元素，例如 item in .Items。"},
		{Name: "t", Description: "按词条 key 翻译正文，元素内写中文兜底。"},
	}}
	// HTML 语言服务以值集 v 标记无值属性，补全时不会插入等号和引号。
	attrs := map[string][]attribute{"template": {
		{Name: "x-switch", Description: "按 Jet 表达式选择分支。"},
	}}
	for _, name := range reg.DirectiveNames() {
		switch name {
		case "x-resource":
			attrs["a"] = append(attrs["a"], attribute{Name: name, Description: "按 href 校验访问权限并填充资源链接。", ValueSet: "v"})
		case "x-can":
			doc.Global = append(doc.Global, attribute{Name: name, Description: "按元素请求地址检查权限。独立区块可填写静态方法与路径。", ValueSet: "v"})
		default:
			doc.Global = append(doc.Global, attribute{Name: name, Description: "Jet 元素指令。"})
		}
	}
	slots := map[string]bool{}
	for _, name := range reg.Tags() {
		spec, _ := reg.Lookup(name)
		elements := spec.WrapElements
		if spec.Element != "" {
			elements = []string{spec.Element}
		}
		for _, element := range elements {
			attrs[element] = append(attrs[element], attribute{Name: name, Description: describe(spec), ValueSet: "v"})
		}
		for _, slot := range spec.Slots {
			slots[slot.Name] = true
		}
	}
	slot := attribute{Name: "x-slot", Description: "插槽名须由外层组件声明。"}
	for _, name := range slices.Sorted(maps.Keys(slots)) {
		slot.Values = append(slot.Values, value{Name: name})
	}
	attrs["template"] = append(attrs["template"], slot)
	for _, name := range slices.Sorted(maps.Keys(attrs)) {
		doc.Tags = append(doc.Tags, tag{name, attrs[name]})
	}
	return doc
}

// 组件参数只在对应指令的悬停提示中列出，避免覆盖 HTML 原有属性及污染其他同名元素。
func describe(spec engine.SugarComponent) string {
	parts := []string{spec.Import + " · " + spec.Block}
	if spec.FixedAttr != "" {
		text := fmt.Sprintf("%s=%q", spec.FixedAttr, spec.FixedValue)
		if spec.ImplicitFixed {
			text += " 可省略"
		}
		parts = append(parts, text)
	}
	required := slices.Clone(spec.Required)
	if spec.RequireLabel {
		required = append(required, "label")
	}
	add := func(prefix string, names []string) {
		if len(names) > 0 {
			parts = append(parts, prefix+strings.Join(names, "、"))
		}
	}
	var req, opt, aliases, slots, requiredSlots []string
	seen := map[string]bool{}
	for _, field := range slices.Concat(spec.Props, spec.CloseProps, spec.SharedProps, spec.OptionProps) {
		if seen[field] {
			continue
		}
		seen[field] = true
		if slices.Contains(required, field) {
			req = append(req, attrName(field))
		} else {
			opt = append(opt, attrName(field))
		}
	}
	for alias, target := range spec.Aliases {
		aliases = append(aliases, attrName(alias)+" → "+attrName(target))
	}
	slices.Sort(aliases)
	for _, slot := range spec.Slots {
		if slot.Required {
			requiredSlots = append(requiredSlots, slot.Name)
		} else {
			slots = append(slots, slot.Name)
		}
	}
	add("必填 ", req)
	add("可选 ", opt)
	if spec.RequireLabelIfLeaf {
		parts = append(parts, "空正文需提供 label")
	}
	add("别名 ", aliases)
	add("必填插槽 ", requiredSlots)
	add("插槽 ", slots)
	switch spec.Tag {
	case "x-data-item":
		parts = append(parts, "value 与正文互斥。纯文本用 value，徽标或链接写在正文中")
	case "x-tabs":
		parts = append(parts, "active 填初始面板 ID，按钮与面板共用这一选择")
	case "x-tab":
		parts = append(parts, "panel 对应面板 ID，正文可写文本、t 取词或子元素")
	case "x-tab-panel":
		parts = append(parts, "panel 与按钮一致，由最近的 x-tabs 指定初始选择")
	case "x-filter-links":
		parts = append(parts, "url 提供基础地址，name 指定查询参数，value 指定当前项。直接子级 a 用 value 或 :value 声明选项，可用 t 取词")
	case "x-segmented", "x-multiselect":
		parts = append(parts, "用 :value 统一匹配手写 option 或 :options，支持数字与字符串值，多选传值列表")
	case "x-field":
		parts = append(parts, "加 filter 使用 filter-field 容器和可见标签。已有容器时用 sr-only 仅生成无障碍标签，保留原生控件")
		parts = append(parts, "input 的静态 type=checkbox 使用单项复选布局，仅 label 必填，不能与 filter 同用")
		parts = append(parts, "普通字段自动将帮助与错误 ID 并入 aria-describedby。data-show-if-field 与 data-show-if-value 成对控制字段容器，field-hidden 控制容器初始隐藏，hidden 仍属于原生控件")
	case "x-date-range":
		parts = append(parts, "按起止顺序放两个原生日期输入，分别保留字段名")
	case "x-action":
		parts = append(parts, "独立 POST 表单，内写原生字段与提交按钮时省略 params、label、icon-name 和 class，不可嵌套表单。id 可供外部按钮 form 关联。hidden 声明外置隐藏表单（须配 id，省略内部状态区，禁用 feedback=inline）。host-status 声明复用外层 [data-write-host] 的唯一可见状态区（省略内部状态区）。danger 需配合 confirm 或 t:confirm 声明危险确认。dirty-guard 声明脏改守卫。feedback 仅支持静态 toast、inline 或 silent。swap 默认 innerHTML，指定 outerHTML、delete 或 morph 时 target 用 this 或 #id")
	case "x-drawer-trigger":
		parts = append(parts, "正文自定义时省略 label 和 icon-name，抽屉标题可用 t:title 单独设置")
	case "x-badge":
		parts = append(parts, "tone 指定外观，正文取词可用 t 配合标签内的兜底文本")
	case "x-bulk-bar":
		parts = append(parts, "默认使用已选数量词条，自定义 count 保留 {n}")
	case "x-bulk-btn":
		parts = append(parts, "保留原生 form、formaction、formmethod、name、value 和 disabled，正文支持 t 取词")
	case "x-table":
		parts = append(parts, "head 只写业务列，check-form 指定全选框关联的外部表单 ID，与行勾选框的 form 保持一致，selectable 控制勾选列，actions 控制操作列。脚本从单行表头补齐普通单元格的 data-label，保留显式值")
	case "x-row-actions":
		parts = append(parts, "仅用于 x-table 内，单个按钮的条件写在格内")
	case "x-row-check":
		parts = append(parts, "继承 x-table 的勾选列，行级 selectable 为假时保留空格。外部表单的 form 与表格 check-form 指向同一静态 ID。name 默认为 ids，需用静态字段名，disabled 保留禁用框")
	case "x-empty-cell", "x-empty-row":
		parts = append(parts, "在 x-table 内自动跨列，独立使用时需指定 cols")
	}
	return strings.Join(parts, "。")
}

func attrName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsUpper(r) {
			b.WriteByte('-')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
