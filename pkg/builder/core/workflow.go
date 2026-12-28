package core

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"
)

// 节点级条件工作流：触发 → 条件（与/或/非，递归组合）→ 动作。
//
// 为什么是结构化类型而不是表达式字符串：页面文档存的是白名单结构，运行时只解释
// 已知的 trigger.type / cond.source / cond.op / action.type（AGENTS.md 不变量 4：
// Binding 不是 Query DSL）。作者写不出执行器不认识的东西，也就没有表达式注入面。
//
// 为什么不影响确定性构建（不变量 5）：编译期只做「结构 → JSON」的确定性序列化，
// 不读时钟、不读视口、不读请求；所有条件都在浏览器里求值。同一份文档两次构建
// 产物字节相同。

// 触发类型。
const (
	WorkflowTriggerClick  = "click"
	WorkflowTriggerInView = "inview"
	WorkflowTriggerLoad   = "load"
	WorkflowTriggerDelay  = "delay"
	WorkflowTriggerSubmit = "submit"
	WorkflowTriggerResize = "resize"
)

// 条件来源。
const (
	WorkflowSourceURL      = "url"
	WorkflowSourceViewport = "viewport"
	WorkflowSourceTime     = "time"
	WorkflowSourceDevice   = "device"
	WorkflowSourceField    = "field"
)

// 比较运算。
const (
	WorkflowOpEq       = "eq"
	WorkflowOpNe       = "ne"
	WorkflowOpGt       = "gt"
	WorkflowOpLt       = "lt"
	WorkflowOpGte      = "gte"
	WorkflowOpLte      = "lte"
	WorkflowOpContains = "contains"
	WorkflowOpExists   = "exists"
	WorkflowOpBetween  = "between"
	WorkflowOpIn       = "in"
)

// 动作类型。
const (
	WorkflowActionShow        = "show"
	WorkflowActionHide        = "hide"
	WorkflowActionToggle      = "toggle"
	WorkflowActionLoad        = "load"
	WorkflowActionAddClass    = "addclass"
	WorkflowActionRemoveClass = "removeclass"
	WorkflowActionScrollTo    = "scrollto"
	WorkflowActionSetText     = "settext"
	WorkflowActionGoto        = "goto"
	WorkflowActionOpenDialog  = "openDialog"
	WorkflowActionCloseDialog = "closeDialog"
	WorkflowActionSwitchIndex = "switchIndex"
	WorkflowActionCopy        = "copy"
	WorkflowActionToast       = "toast"
)

// 条件组匹配方式。
const (
	WorkflowMatchAll = "all"
	WorkflowMatchAny = "any"
)

// 上限：全部是硬上限，超过即拒绝，不做截断或静默丢弃。
const (
	WorkflowMaxRules          = 50
	WorkflowMaxActionsPerRule = 10
	WorkflowMaxLeavesPerGroup = 20
	WorkflowMaxGroupsPerGroup = 5
	WorkflowMaxCondDepth      = 3
	WorkflowMaxDelaySeconds   = 3600
	WorkflowMaxViewportPx     = 20000
	WorkflowMaxSetTextRunes   = 300
	WorkflowMaxClassTokens    = 8
	WorkflowMaxClassLen       = 40
	WorkflowMaxValueLen       = 500
)

var workflowTriggerTypes = map[string]bool{
	WorkflowTriggerClick: true, WorkflowTriggerInView: true, WorkflowTriggerLoad: true,
	WorkflowTriggerDelay: true, WorkflowTriggerSubmit: true, WorkflowTriggerResize: true,
}

var workflowActionTypes = map[string]bool{
	WorkflowActionShow: true, WorkflowActionHide: true, WorkflowActionToggle: true,
	WorkflowActionLoad: true, WorkflowActionAddClass: true, WorkflowActionRemoveClass: true,
	WorkflowActionScrollTo: true, WorkflowActionSetText: true, WorkflowActionGoto: true,
	WorkflowActionOpenDialog: true, WorkflowActionCloseDialog: true,
	WorkflowActionSwitchIndex: true,
	WorkflowActionCopy: true, WorkflowActionToast: true,
}

var workflowDevices = map[string]bool{"mobile": true, "tablet": true, "desktop": true}

// workflowSourceOps 是每个来源允许的比较运算。来源之间不共用同一张表：
// 「时间段的 between」「视口的数值比较」「设备的 in」语义完全不同，混用会被运行时
// 解释成意料之外的东西。
var workflowSourceOps = map[string]map[string]bool{
	WorkflowSourceURL: {
		WorkflowOpEq: true, WorkflowOpNe: true, WorkflowOpContains: true,
		WorkflowOpExists: true, WorkflowOpIn: true,
	},
	WorkflowSourceField: {
		WorkflowOpEq: true, WorkflowOpNe: true, WorkflowOpGt: true, WorkflowOpLt: true,
		WorkflowOpGte: true, WorkflowOpLte: true, WorkflowOpContains: true,
		WorkflowOpExists: true, WorkflowOpIn: true,
	},
	WorkflowSourceViewport: {
		WorkflowOpEq: true, WorkflowOpNe: true, WorkflowOpGt: true, WorkflowOpLt: true,
		WorkflowOpGte: true, WorkflowOpLte: true, WorkflowOpBetween: true,
	},
	WorkflowSourceTime:   {WorkflowOpBetween: true, WorkflowOpIn: true, WorkflowOpEq: true, WorkflowOpNe: true},
	WorkflowSourceDevice: {WorkflowOpEq: true, WorkflowOpNe: true, WorkflowOpIn: true},
}

// Workflow 挂在节点的 AdvancedProps 上；空规则表示没有工作流，产物里不出现任何标记。
type Workflow struct {
	Rules []WorkflowRule `json:"rules,omitempty"`
}

type WorkflowRule struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Trigger Trigger `json:"trigger"`

	// When 为空表示条件恒真：触发器一到就执行。
	When *CondGroup `json:"when,omitempty"`

	Actions   []Action `json:"actions"`
	Otherwise []Action `json:"otherwise,omitempty"`

	// Once 为真时规则执行一次后解绑。
	//
	// 布尔字段一律用 omitzero 而不是 omitempty：pkg/jsonx 走的是 encoding/json/v2，
	// 它的 omitempty 只判「编码后是空 JSON 值」（字符串、切片、映射、指针），
	// false 与 0 都会被写出来。omitzero 才按 Go 零值判断。
	Once bool `json:"once,omitzero"`

	// Disabled 是作者在面板里「停用」这条规则。
	//
	// 为什么是文档字段而不是编辑器本地状态：停用的规则必须真的不产出、不占目标、
	// 不参与校验 —— 否则作者把一条半成品规则关掉，页面照样编译失败。
	// 上限仍按全部规则计（停用也占规则位），避免「关掉再新建」绕过 WorkflowMaxRules。
	Disabled bool `json:"disabled,omitzero"`
}

type Trigger struct {
	Type string `json:"type" l10n:"-"`

	// Target 为空表示触发元素就是节点自身。
	Target string `json:"target,omitempty" l10n:"-"`

	// Value：delay 为秒数；inview 为可见比例阈值（0-100）；其余触发类型禁用。
	Value string `json:"value,omitempty" l10n:"-"`

	// Block 只对 click 有意义：为真时拦截默认跳转。
	Block bool `json:"block,omitzero"`
}

type CondGroup struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Match string `json:"match,omitempty" l10n:"-"`

	Negate bool `json:"negate,omitzero"`

	Leaves []CondLeaf `json:"leaves,omitempty"`

	Groups []CondGroup `json:"groups,omitempty"`
}

type CondLeaf struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Source string `json:"source" l10n:"-"`

	// Key：url 为参数名，field 为表单字段 name，time 为 weekday（留空表示时间段）。
	Key string `json:"key,omitempty" l10n:"-"`

	Op     string `json:"op" l10n:"-"`
	Value  string `json:"value,omitempty" l10n:"-"`
	Value2 string `json:"value2,omitempty" l10n:"-"`
}

type Action struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Type   string `json:"type" l10n:"-"`
	Target string `json:"target,omitempty" l10n:"-"`
	Value  string `json:"value,omitempty" l10n:"-"`
}

// IsEmpty 报告这份工作流是否什么都不做（nil 与空规则同义）。
func (w *Workflow) IsEmpty() bool {
	return w == nil || len(w.Rules) == 0
}

// Active 只留启用的规则：停用、目标解析、校验与产物都只看它。
// 没有启用规则时返回 nil，调用方的 IsEmpty 判断照常成立。
func (w *Workflow) Active() *Workflow {
	if w == nil {
		return nil
	}
	active := make([]WorkflowRule, 0, len(w.Rules))
	for _, r := range w.Rules {
		if r.Disabled {
			continue
		}
		active = append(active, r)
	}
	if len(active) == 0 {
		return nil
	}
	return &Workflow{Rules: active}
}

// NodeWorkflow 只取节点 props.advanced.workflow，不反序列化整个组件的 Props：
// 工作流对所有组件通用，不该因为某个组件的 props 形状而解码失败。
func NodeWorkflow(node *Node) (*Workflow, error) {
	if node == nil || len(node.Props) == 0 {
		return nil, nil
	}
	var env struct {
		Advanced struct {
			Workflow *Workflow `json:"workflow"`
		} `json:"advanced"`
	}
	if err := json.Unmarshal(node.Props, &env); err != nil {
		return nil, fmt.Errorf("节点 %s 工作流解析失败: %w", node.ID, err)
	}
	if env.Advanced.Workflow.IsEmpty() {
		return nil, nil
	}
	return env.Advanced.Workflow, nil
}

// ValidateWorkflow 校验结构本身（类型白名单、上限、取值格式）。
//
// 目标节点是否存在于同一页面不在这里判：节点逐条校验时 ids 只装了「已经校验过的
// 节点」，前向引用会被误判成缺失。目标解析归 ValidateWorkflowTargets（页面级）。
func ValidateWorkflow(w *Workflow, nodeID string) (err error) {
	if w.IsEmpty() {
		return nil
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("节点 %s 工作流: %w", nodeID, err)
		}
	}()
	if len(w.Rules) > WorkflowMaxRules {
		return fmt.Errorf("规则数上限 %d（实际 %d）", WorkflowMaxRules, len(w.Rules))
	}
	for i := range w.Rules {
		// 停用的规则不校验内容：它是作者暂时搁下的草稿，关掉就该能保存。
		// 路径仍用原始下标，报错位置与面板里的「规则 N」对得上。
		if w.Rules[i].Disabled {
			continue
		}
		if err := validateWorkflowRule(w.Rules[i], fmt.Sprintf("rule[%d]", i)); err != nil {
			return err
		}
	}
	return nil
}

type workflowBranch struct {
	name    string
	actions []Action
}

func (r WorkflowRule) branches() [2]workflowBranch {
	return [2]workflowBranch{{"actions", r.Actions}, {"otherwise", r.Otherwise}}
}

func validateWorkflowRule(r WorkflowRule, path string) error {
	if err := validateWorkflowTrigger(r.Trigger, path+".trigger"); err != nil {
		return err
	}
	if len(r.Actions) == 0 {
		return fmt.Errorf("%s.actions 至少需要一个动作", path)
	}
	if len(r.Otherwise) > 0 && r.When == nil {
		return fmt.Errorf("%s.otherwise 需要先设置条件", path)
	}
	for _, branch := range r.branches() {
		if len(branch.actions) > WorkflowMaxActionsPerRule {
			return fmt.Errorf("%s.%s 动作数上限 %d（实际 %d）", path, branch.name, WorkflowMaxActionsPerRule, len(branch.actions))
		}
		for i, action := range branch.actions {
			if err := validateWorkflowAction(action, fmt.Sprintf("%s.%s[%d]", path, branch.name, i)); err != nil {
				return err
			}
		}
	}
	return validateCondGroup(r.When, path+".when", 1)
}

func validateWorkflowTrigger(t Trigger, path string) error {
	kind := strings.TrimSpace(t.Type)
	if kind == "" {
		return fmt.Errorf("%s.type 不能为空（可选: %s）", path, joinKeys(workflowTriggerTypes))
	}
	if !workflowTriggerTypes[kind] {
		return fmt.Errorf("%s.type 未支持: %q（可选: %s）", path, t.Type, joinKeys(workflowTriggerTypes))
	}
	value := strings.TrimSpace(t.Value)
	switch kind {
	case WorkflowTriggerDelay:
		if value == "" {
			return fmt.Errorf("%s.value 必填（停留秒数，0-%d）", path, WorkflowMaxDelaySeconds)
		}
		sec, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(sec) || math.IsInf(sec, 0) {
			return fmt.Errorf("%s.value 必须是数字（秒）: %q", path, t.Value)
		}
		if sec < 0 || sec > WorkflowMaxDelaySeconds {
			return fmt.Errorf("%s.value 超出范围 0-%d: %q", path, WorkflowMaxDelaySeconds, t.Value)
		}
	case WorkflowTriggerInView:
		if value != "" {
			pct, err := strconv.Atoi(value)
			if err != nil || pct < 0 || pct > 100 {
				return fmt.Errorf("%s.value 必须是 0-100 的整数（可见比例阈值）: %q", path, t.Value)
			}
		}
	default:
		if value != "" {
			return fmt.Errorf("%s.value 不适用于 %s 触发", path, kind)
		}
	}
	if kind != WorkflowTriggerClick && t.Block {
		return fmt.Errorf("%s.block 只对 click 触发有效", path)
	}
	return nil
}

func validateCondGroup(g *CondGroup, path string, depth int) error {
	if g == nil {
		return nil
	}
	if depth > WorkflowMaxCondDepth {
		return fmt.Errorf("%s 条件嵌套深度上限 %d", path, WorkflowMaxCondDepth)
	}
	match := strings.TrimSpace(g.Match)
	if match != "" && match != WorkflowMatchAll && match != WorkflowMatchAny {
		return fmt.Errorf("%s.match 只支持 all / any: %q", path, g.Match)
	}
	if len(g.Leaves) == 0 && len(g.Groups) == 0 {
		return fmt.Errorf("%s 没有任何条件", path)
	}
	if len(g.Leaves) > WorkflowMaxLeavesPerGroup {
		return fmt.Errorf("%s.leaves 上限 %d（实际 %d）", path, WorkflowMaxLeavesPerGroup, len(g.Leaves))
	}
	if len(g.Groups) > WorkflowMaxGroupsPerGroup {
		return fmt.Errorf("%s.groups 上限 %d（实际 %d）", path, WorkflowMaxGroupsPerGroup, len(g.Groups))
	}
	for i := range g.Leaves {
		if err := validateCondLeaf(g.Leaves[i], fmt.Sprintf("%s.leaves[%d]", path, i)); err != nil {
			return err
		}
	}
	for i := range g.Groups {
		if err := validateCondGroup(&g.Groups[i], fmt.Sprintf("%s.groups[%d]", path, i), depth+1); err != nil {
			return err
		}
	}
	return nil
}

func validateCondLeaf(l CondLeaf, path string) error {
	src := strings.TrimSpace(l.Source)
	if src == "" {
		return fmt.Errorf("%s.source 不能为空（可选: %s）", path, strings.Join(workflowSourceNames(), " / "))
	}
	ops, known := workflowSourceOps[src]
	if !known {
		return fmt.Errorf("%s.source 未支持: %q（可选: %s）", path, l.Source, strings.Join(workflowSourceNames(), " / "))
	}
	op := strings.TrimSpace(l.Op)
	if op == "" {
		return fmt.Errorf("%s.op 不能为空（%s 可选: %s）", path, src, joinKeys(ops))
	}
	if !ops[op] {
		return fmt.Errorf("%s.op 不适用于 %s 条件: %q（可选: %s）", path, src, l.Op, joinKeys(ops))
	}

	key := strings.TrimSpace(l.Key)
	value := strings.TrimSpace(l.Value)
	value2 := strings.TrimSpace(l.Value2)
	if len(value) > WorkflowMaxValueLen || len(value2) > WorkflowMaxValueLen {
		return fmt.Errorf("%s.value 超长（上限 %d 字符）", path, WorkflowMaxValueLen)
	}
	// 时间段条件把区间写在 value 里（"09:00-18:00"），不用 value2 —— 它的上界是
	// 一个时刻而不是第二个比较值。
	timeRange := src == WorkflowSourceTime && key == ""
	if op == WorkflowOpBetween && !timeRange && value2 == "" {
		return fmt.Errorf("%s.value2 必填（between 的上界）", path)
	}
	if (op != WorkflowOpBetween || timeRange) && value2 != "" {
		return fmt.Errorf("%s.value2 只用于 between", path)
	}
	if op == WorkflowOpExists && value != "" {
		return fmt.Errorf("%s.value 不适用于 exists", path)
	}
	if op != WorkflowOpExists && value == "" {
		return fmt.Errorf("%s.value 必填（%s 需要一个比较值）", path, op)
	}

	switch src {
	case WorkflowSourceURL, WorkflowSourceField:
		if !isWorkflowKey(key) {
			return fmt.Errorf("%s.key 必须是 1-%d 位的字母/数字/_/-: %q", path, 64, l.Key)
		}
	case WorkflowSourceViewport:
		if key != "" {
			return fmt.Errorf("%s.key 不适用于 viewport 条件", path)
		}
		if !isWorkflowNumber(value) {
			return fmt.Errorf("%s.value 必须是像素数: %q", path, l.Value)
		}
		if op == WorkflowOpBetween {
			if !isWorkflowNumber(value2) {
				return fmt.Errorf("%s.value2 必须是像素数: %q", path, l.Value2)
			}
		} else if px, err := strconv.ParseFloat(value, 64); err != nil || px < 0 || px > WorkflowMaxViewportPx {
			return fmt.Errorf("%s.value 超出范围 0-%d: %q", path, WorkflowMaxViewportPx, l.Value)
		}
	case WorkflowSourceDevice:
		if key != "" {
			return fmt.Errorf("%s.key 不适用于 device 条件", path)
		}
		if err := validateDeviceValue(op, value); err != nil {
			return fmt.Errorf("%s.value %w", path, err)
		}
	case WorkflowSourceTime:
		if key == "" {
			if op != WorkflowOpBetween {
				return fmt.Errorf("%s.op 时间段条件必须用 between（值形如 09:00-18:00）: %q", path, l.Op)
			}
			if !isClockRange(value) {
				return fmt.Errorf("%s.value 必须是 HH:MM-HH:MM 时间段: %q", path, l.Value)
			}
		} else if key == "weekday" {
			if op != WorkflowOpIn && op != WorkflowOpEq && op != WorkflowOpNe {
				return fmt.Errorf("%s.op 星期条件只支持 in / eq / ne: %q", path, l.Op)
			}
			if !isWeekdayList(value) {
				return fmt.Errorf("%s.value 必须是 1-7 的星期列表（1=周一）: %q", path, l.Value)
			}
		} else {
			return fmt.Errorf("%s.key 只支持 weekday（留空表示时间段）: %q", path, l.Key)
		}
	}
	return nil
}

func validateDeviceValue(op, value string) error {
	items := []string{value}
	if op == WorkflowOpIn {
		items = splitCSV(value)
		if len(items) == 0 {
			return fmt.Errorf("必须是 desktop / tablet / mobile 的列表: %q", value)
		}
	}
	for _, it := range items {
		if !workflowDevices[it] {
			return fmt.Errorf("必须是 desktop / tablet / mobile: %q", it)
		}
	}
	return nil
}

func validateWorkflowAction(a Action, path string) error {
	kind := strings.TrimSpace(a.Type)
	if kind == "" {
		return fmt.Errorf("%s.type 不能为空（可选: %s）", path, joinKeys(workflowActionTypes))
	}
	if kind != a.Type || !workflowActionTypes[kind] {
		return fmt.Errorf("%s.type 未支持: %q（可选: %s）", path, a.Type, joinKeys(workflowActionTypes))
	}
	target := strings.TrimSpace(a.Target)
	value := strings.TrimSpace(a.Value)

	switch kind {
	case WorkflowActionShow, WorkflowActionHide, WorkflowActionToggle, WorkflowActionLoad, WorkflowActionScrollTo, WorkflowActionOpenDialog, WorkflowActionCloseDialog:
		if target == "" {
			return fmt.Errorf("%s.target 必填（要操作的节点 ID）", path)
		}
		if a.Value != "" {
			return fmt.Errorf("%s.value 不适用于 %s 动作", path, kind)
		}
	case WorkflowActionAddClass, WorkflowActionRemoveClass:
		if target == "" {
			return fmt.Errorf("%s.target 必填（要操作的节点 ID）", path)
		}
		if err := validateClassList(value); err != nil {
			return fmt.Errorf("%s.value %w", path, err)
		}
	case WorkflowActionSetText:
		if target == "" {
			return fmt.Errorf("%s.target 必填（要操作的节点 ID）", path)
		}
		if value == "" {
			return fmt.Errorf("%s.value 必填（要写入的文本）", path)
		}
		if len([]rune(value)) > WorkflowMaxSetTextRunes {
			return fmt.Errorf("%s.value 超长（上限 %d 字符）", path, WorkflowMaxSetTextRunes)
		}
	case WorkflowActionSwitchIndex:
		if target == "" {
			return fmt.Errorf("%s.target 必填（要切换的目标组件节点 ID）", path)
		}
		if err := validateSwitchIndexValue(value); err != nil {
			return fmt.Errorf("%s.value %w", path, err)
		}
	case WorkflowActionGoto:
		if target != "" {
			return fmt.Errorf("%s.target 不适用于 goto 动作", path)
		}
		if err := ValidateWorkflowGoto(a.Value); err != nil {
			return fmt.Errorf("%s.value %w", path, err)
		}
	case WorkflowActionCopy, WorkflowActionToast:
		if target != "" {
			return fmt.Errorf("%s.target 不适用于 %s 动作", path, kind)
		}
		if value == "" {
			return fmt.Errorf("%s.value 必填（要%s的文本）", path, map[string]string{WorkflowActionCopy: "复制", WorkflowActionToast: "提示"}[kind])
		}
		if len([]rune(value)) > WorkflowMaxSetTextRunes {
			return fmt.Errorf("%s.value 超长（上限 %d 字符）", path, WorkflowMaxSetTextRunes)
		}
	}
	return nil
}

func validateSwitchIndexValue(v string) error {
	if v == "next" || v == "prev" {
		return nil
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 999 && strconv.Itoa(n) == v {
		return nil
	}
	return fmt.Errorf("必须是 0~999 的整数索引或 next / prev: %q", v)
}

// ValidateWorkflowGoto 只放行站内路径与 http(s) 绝对链接。
//
// 先 TrimSpace 再小写判断前缀：前导空白（"  javascript:"）与大小写混写
// （"javaScript:"）都是浏览器照样执行的写法，不能靠原样前缀比较。
func ValidateWorkflowGoto(raw string) error {
	v := strings.TrimSpace(raw)
	if v == "" {
		return fmt.Errorf("必填（站内路径或 http(s) 链接）")
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("不能含控制字符: %q", raw)
		}
	}
	lower := strings.ToLower(v)
	for _, scheme := range []string{"javascript:", "data:", "vbscript:", "file:", "blob:"} {
		if strings.HasPrefix(lower, scheme) {
			return fmt.Errorf("不允许的协议: %q", v)
		}
	}
	switch {
	case strings.HasPrefix(v, "//"):
		return fmt.Errorf("只允许 / 开头的站内路径或 http(s) 链接（// 是协议相对外链）: %q", v)
	case strings.HasPrefix(v, "/"):
		return nil
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
		return nil
	}
	return fmt.Errorf("只允许 / 开头的站内路径或 http(s) 链接: %q", v)
}

// workflowTextKind 只声明可以单独写文字的组件。富文本、无文字的按钮另按实例判断。
func workflowTextKind(typ string) string {
	switch typ {
	case "core.heading":
		return "heading"
	case "core.button":
		return "button"
	case "core.text":
		return "plaintext"
	}
	return ""
}

// WorkflowTextCarrier 同时供保存校验与产物标记使用。禁止把整个容器当作一段文字。
func WorkflowTextCarrier(node *Node) string {
	if node == nil || len(node.Children) != 0 {
		return ""
	}
	kind := workflowTextKind(node.Type)
	if kind == "button" || kind == "plaintext" {
		var props struct {
			Text string `json:"text"`
			Mode string `json:"mode"`
		}
		if json.Unmarshal(node.Props, &props) != nil || (kind == "button" && props.Text == "") || (kind == "plaintext" && props.Mode != "plaintext") {
			return ""
		}
	}
	return kind
}

// ValidateWorkflowTargets 在页面级校验目标节点：编译期与编辑器保存都走这一份。
//
// ids 由完整节点树收集而来，所以前向引用（规则写在被引用节点之前）不会被误判。
func ValidateWorkflowTargets(roots []*Node) error {
	ids := map[string]*Node{}
	parents := map[*Node]*Node{}
	dialogs := map[string]bool{}
	var ordered []*Node
	var walk func(nodes []*Node, parent *Node, unavailable bool)
	walk = func(nodes []*Node, parent *Node, unavailable bool) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			ordered = append(ordered, n)
			if n.ID != "" {
				ids[n.ID] = n
				parents[n] = parent
			}
			// 隐藏子树不可见，重复模板中的节点 ID 无法唯一定位到一个弹窗。
			skip := unavailable || n.Hidden
			if !skip && n.Type == "core.dialog" {
				dialogs[n.ID] = true
			}
			walk(n.Children, n, skip || n.Type == "core.collectionLoop" || n.Type == "core.articleList" || n.Type == "core.productList")
		}
	}
	walk(roots, nil, false)

	for _, n := range ordered {
		w, err := NodeWorkflow(n)
		if err != nil {
			return err
		}
		active := w.Active()
		if active.IsEmpty() {
			continue
		}
		for ri := range active.Rules {
			r := active.Rules[ri]
			if err := validateWorkflowTarget(r.Trigger.Target, ids, fmt.Sprintf("节点 %s 工作流 rule[%d].trigger.target", n.ID, ri)); err != nil {
				return err
			}
			for _, branch := range r.branches() {
				for ai, action := range branch.actions {
					path := fmt.Sprintf("节点 %s 工作流 rule[%d].%s[%d].target", n.ID, ri, branch.name, ai)
					if err := validateWorkflowTarget(action.Target, ids, path); err != nil {
						return err
					}
					target := ids[action.Target]
					if action.Type == WorkflowActionSetText && WorkflowTextCarrier(target) == "" {
						return fmt.Errorf("%s 需要标题、纯文本或有文字的按钮: %q", path, action.Target)
					}
					if action.Type == WorkflowActionSwitchIndex && (target == nil || !SupportsSync(target.Type)) {
						return fmt.Errorf("%s 需要可切换项目的组件: %q", path, action.Target)
					}
					if (action.Type == WorkflowActionOpenDialog || action.Type == WorkflowActionCloseDialog) && !dialogs[action.Target] {
						return fmt.Errorf("%s 需要可用的非重复弹窗节点: %q", path, action.Target)
					}
					if action.Type == WorkflowActionOpenDialog && r.Trigger.Type == WorkflowTriggerClick {
						// 关闭状态下，弹窗内的按钮不能作为它自己的开窗入口。
						clicked := n
						if r.Trigger.Target != "" {
							clicked = ids[r.Trigger.Target]
						}
						for owner := clicked; owner != nil; owner = parents[owner] {
							if owner.ID == action.Target {
								return fmt.Errorf("%s 不能从弹窗自身或内部点击打开同一弹窗: %q", path, action.Target)
							}
						}
					}
				}
			}
		}
	}
	return nil
}

func validateWorkflowTarget(target string, ids map[string]*Node, path string) error {
	id := strings.TrimSpace(target)
	if id == "" {
		return nil
	}
	if id != target || ids[id] == nil {
		return fmt.Errorf("%s 指向不存在的节点: %q", path, id)
	}
	return nil
}

// WorkflowRefs 返回工作流引用到的目标节点，以及其中需要在初始状态就隐藏的节点
// （load 的目标：脚本执行前不该先闪一下内容）。
func WorkflowRefs(w *Workflow) (targets map[string]bool, lazy map[string]bool) {
	targets = map[string]bool{}
	lazy = map[string]bool{}
	active := w.Active()
	if active.IsEmpty() {
		return targets, lazy
	}
	for _, r := range active.Rules {
		if id := strings.TrimSpace(r.Trigger.Target); id != "" {
			targets[id] = true
		}
		for _, branch := range r.branches() {
			for _, a := range branch.actions {
				id := strings.TrimSpace(a.Target)
				if id == "" {
					continue
				}
				targets[id] = true
				if strings.TrimSpace(a.Type) == WorkflowActionLoad {
					lazy[id] = true
				}
			}
		}
	}
	return targets, lazy
}

// HasWorkflow 报告整棵树里是否有任何节点带工作流规则。
//
// 增强脚本是按 data-* 特征注入的：产物里出现了 data-wb-wf 才需要把运行时拼进去，
// 而特征集是渲染期由组件登记的，工作流不是组件、没人替它登记 —— 编译端得自己补。
func HasWorkflow(roots []*Node) bool {
	found := false
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			if n == nil || found {
				continue
			}
			if w, err := NodeWorkflow(n); err == nil && !w.Active().IsEmpty() {
				found = true
				return
			}
			walk(n.Children)
		}
	}
	walk(roots)
	return found
}

// WorkflowLazyTargets 汇总整页里需要初始隐藏的节点（load 动作的目标）。
// 编译端据此给样式表补一条隐藏规则：等脚本执行才隐藏的话，首屏会先闪一下内容。
func WorkflowLazyTargets(roots []*Node) map[string]bool {
	lazy := map[string]bool{}
	var walk func(nodes []*Node) error
	walk = func(nodes []*Node) error {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			w, err := NodeWorkflow(n)
			if err != nil {
				return err
			}
			if !w.Active().IsEmpty() {
				_, l := WorkflowRefs(w)
				for id := range l {
					lazy[id] = true
				}
			}
			if err := walk(n.Children); err != nil {
				return err
			}
		}
		return nil
	}
	_ = walk(roots)
	return lazy
}

// WorkflowScriptHTML 产出节点的工作流 JSON 脚本块（紧凑、单行、确定性）。
//
// preview 为真时多带一个标记属性：编辑器画布是同一条编译链产物，运行时看到这个
// 标记就整体跳过，避免编辑期执行 hide / load / goto 把画布搅乱。
func WorkflowScriptHTML(nodeID string, w *Workflow, preview bool) (string, error) {
	// 产物里只出现启用的规则：停用规则连字节都不该留在页面上。
	active := w.Active()
	if active.IsEmpty() {
		return "", nil
	}
	body, err := json.Marshal(struct {
		Rules []WorkflowRule `json:"rules"`
	}{Rules: active.Rules})
	if err != nil {
		return "", fmt.Errorf("节点 %s 工作流序列化失败: %w", nodeID, err)
	}
	var b strings.Builder
	b.WriteString(`<script type="application/json" data-wb-wf="`)
	b.WriteString(escapeHTMLAttr(nodeID))
	b.WriteString(`"`)
	if preview {
		b.WriteString(` data-wb-wf-preview="1"`)
	}
	b.WriteString(">")
	// jsonx 默认开 EscapeForHTML，字符串里的 </script 已是 \u003c；这里再兜一层，
	// 保证手写结构（例如未来加的字段）也不会提前闭合脚本。
	b.WriteString(escapeScriptJSON(string(body)))
	b.WriteString("</script>")
	return b.String(), nil
}

func escapeScriptJSON(s string) string {
	return strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "&", `\u0026`).Replace(s)
}

func escapeHTMLAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func workflowSourceNames() []string {
	names := make([]string, 0, len(workflowSourceOps))
	for k := range workflowSourceOps {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func joinKeys(m map[string]bool) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, " / ")
}

func isWorkflowKey(s string) bool {
	if len(s) < 1 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func isWorkflowNumber(s string) bool {
	if s == "" {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// isClockRange 认 "HH:MM-HH:MM"；跨零点（22:00-02:00）合法，由运行时按环形区间处理。
func isClockRange(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) != 2 {
		return false
	}
	return isClock(parts[0]) && isClock(parts[1])
}

func isClock(s string) bool {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 || len(parts[0]) == 0 || len(parts[1]) != 2 {
		return false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && h >= 0 && h <= 23 && m >= 0 && m <= 59
}

func isWeekdayList(s string) bool {
	items := splitCSV(s)
	if len(items) == 0 {
		return false
	}
	for _, it := range items {
		n, err := strconv.Atoi(it)
		if err != nil || n < 1 || n > 7 {
			return false
		}
	}
	return true
}

func splitCSV(s string) []string {
	out := make([]string, 0, 4)
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func validateClassList(value string) error {
	tokens := strings.Fields(value)
	if len(tokens) == 0 {
		return fmt.Errorf("必填（要增减的 class 名）")
	}
	if len(tokens) > WorkflowMaxClassTokens {
		return fmt.Errorf("class 数量上限 %d（实际 %d）", WorkflowMaxClassTokens, len(tokens))
	}
	for _, t := range tokens {
		if len(t) > WorkflowMaxClassLen {
			return fmt.Errorf("class 名超长（上限 %d 字符）: %q", WorkflowMaxClassLen, t)
		}
		for _, r := range t {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
				return fmt.Errorf("class 名只能含字母/数字/_/-: %q", t)
			}
		}
	}
	return nil
}
