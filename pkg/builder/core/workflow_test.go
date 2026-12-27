package core

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

// wfValid 是一份最小的合法工作流：click 触发器 + 一个 show 动作。
func wfValid() *Workflow {
	return &Workflow{Rules: []WorkflowRule{{
		Trigger: Trigger{Type: WorkflowTriggerClick},
		Actions: []Action{{Type: WorkflowActionShow, Target: "panel"}},
	}}}
}

func wfReject(t *testing.T, w *Workflow, want string) {
	t.Helper()
	err := ValidateWorkflow(w, "n1")
	if err == nil {
		t.Fatalf("期望拒绝（含 %q），实际通过", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("错误信息缺少 %q: %v", want, err)
	}
}

func TestWorkflowAcceptsWellFormedRules(t *testing.T) {
	w := &Workflow{Rules: []WorkflowRule{
		{
			Trigger: Trigger{Type: WorkflowTriggerInView, Value: "40"},
			When: &CondGroup{Match: WorkflowMatchAll, Leaves: []CondLeaf{
				{Source: WorkflowSourceURL, Key: "utm_source", Op: WorkflowOpEq, Value: "ad"},
				{Source: WorkflowSourceViewport, Op: WorkflowOpGte, Value: "768"},
				{Source: WorkflowSourceTime, Op: WorkflowOpBetween, Value: "09:00-18:00"},
				{Source: WorkflowSourceTime, Key: "weekday", Op: WorkflowOpIn, Value: "1,2,3,4,5"},
				{Source: WorkflowSourceDevice, Op: WorkflowOpNe, Value: "mobile"},
			}},
			Actions: []Action{
				{Type: WorkflowActionShow, Target: "panel"},
				{Type: WorkflowActionAddClass, Target: "panel", Value: "is-open"},
				{Type: WorkflowActionSetText, Target: "title", Value: "已解锁"},
			},
			Once: true,
		},
		{
			Trigger: Trigger{Type: WorkflowTriggerClick, Target: "btn", Block: true},
			Actions: []Action{{Type: WorkflowActionGoto, Value: "/pricing"}},
		},
		{
			Trigger: Trigger{Type: WorkflowTriggerDelay, Value: "3.5"},
			When: &CondGroup{Match: WorkflowMatchAny, Negate: true, Groups: []CondGroup{
				{Leaves: []CondLeaf{{Source: WorkflowSourceField, Key: "email", Op: WorkflowOpExists}}},
			}},
			Actions: []Action{{Type: WorkflowActionHide, Target: "banner"}},
		},
	}}
	if err := ValidateWorkflow(w, "n1"); err != nil {
		t.Fatalf("合法工作流被判非法: %v", err)
	}
}

func TestWorkflowRejectsUnknownTypes(t *testing.T) {
	cases := []struct {
		name string
		w    *Workflow
		want string
	}{
		{"触发器类型", &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: "hack"},
			Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
		}}}, "rule[0].trigger.type 未支持"},
		{"条件来源", &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerLoad},
			When:    &CondGroup{Leaves: []CondLeaf{{Source: "cookie", Key: "a", Op: WorkflowOpEq, Value: "1"}}},
			Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
		}}}, "rule[0].when.leaves[0].source 未支持"},
		{"比较运算", &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerLoad},
			When:    &CondGroup{Leaves: []CondLeaf{{Source: WorkflowSourceURL, Key: "a", Op: "like", Value: "1"}}},
			Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
		}}}, "rule[0].when.leaves[0].op 不适用于 url 条件"},
		{"动作类型", &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerLoad},
			Actions: []Action{{Type: WorkflowActionShow, Target: "p"}, {Type: "eval", Target: "p"}},
		}}}, "rule[0].actions[1].type 未支持"},
		{"动作空类型", &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerLoad},
			Actions: []Action{{Type: ""}},
		}}}, "rule[0].actions[0].type 不能为空"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { wfReject(t, tc.w, tc.want) })
	}
}

func TestWorkflowRejectsOverLimit(t *testing.T) {
	t.Run("规则数 51", func(t *testing.T) {
		w := &Workflow{}
		for i := 0; i <= WorkflowMaxRules; i++ {
			w.Rules = append(w.Rules, WorkflowRule{
				Trigger: Trigger{Type: WorkflowTriggerLoad},
				Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
			})
		}
		wfReject(t, w, "规则数上限 50")
	})

	t.Run("动作数 11", func(t *testing.T) {
		actions := make([]Action, 0, WorkflowMaxActionsPerRule+1)
		for i := 0; i <= WorkflowMaxActionsPerRule; i++ {
			actions = append(actions, Action{Type: WorkflowActionShow, Target: "p"})
		}
		wfReject(t, &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerLoad},
			Actions: actions,
		}}}, "动作数上限 10")
	})

	t.Run("条件深度 4", func(t *testing.T) {
		// 深度 1 是 when 本身；再嵌三层 groups 就达到 4。
		deep := &CondGroup{Leaves: []CondLeaf{{Source: WorkflowSourceURL, Key: "a", Op: WorkflowOpExists}}}
		for i := 0; i < WorkflowMaxCondDepth; i++ {
			deep = &CondGroup{Groups: []CondGroup{*deep}}
		}
		wfReject(t, &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerLoad},
			When:    deep,
			Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
		}}}, "条件嵌套深度上限 3")
	})

	t.Run("同组条件数 21", func(t *testing.T) {
		leaves := make([]CondLeaf, 0, WorkflowMaxLeavesPerGroup+1)
		for i := 0; i <= WorkflowMaxLeavesPerGroup; i++ {
			leaves = append(leaves, CondLeaf{Source: WorkflowSourceURL, Key: "a", Op: WorkflowOpExists})
		}
		wfReject(t, &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerLoad},
			When:    &CondGroup{Leaves: leaves},
			Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
		}}}, "leaves 上限 20")
	})
}

func TestWorkflowRejectsGotoInjection(t *testing.T) {
	bad := []string{
		"javascript:alert(1)",
		" javaScript:alert(1)",
		"\tjavascript:alert(1)",
		"JAVASCRIPT:alert(1)",
		"data:text/html,x",
		" Data:text/html,<script>alert(1)</script>",
		"vbscript:msgbox(1)",
		"//evil.example.com/x",
		"relative/path",
		"ftp://example.com/x",
	}
	for _, value := range bad {
		t.Run(value, func(t *testing.T) {
			w := &Workflow{Rules: []WorkflowRule{{
				Trigger: Trigger{Type: WorkflowTriggerClick},
				Actions: []Action{{Type: WorkflowActionGoto, Value: value}},
			}}}
			wfReject(t, w, "rule[0].actions[0].value")
		})
	}

	// 前导/尾随空白先 TrimSpace 再判协议：换行包裹的 https 是要放行的合法输入，
	// 换行包裹的 javascript: 则已被上面那条子例拦下。
	good := []string{"/pricing", "/a/b?c=1#d", "https://example.com/x", "http://example.com", "\nhttps://example.com\n"}
	for _, value := range good {
		t.Run("允许 "+value, func(t *testing.T) {
			w := &Workflow{Rules: []WorkflowRule{{
				Trigger: Trigger{Type: WorkflowTriggerClick},
				Actions: []Action{{Type: WorkflowActionGoto, Value: value}},
			}}}
			if err := ValidateWorkflow(w, "n1"); err != nil {
				t.Fatalf("%q 被判非法: %v", value, err)
			}
		})
	}
}

func TestWorkflowRejectsBadTriggerValues(t *testing.T) {
	cases := []struct {
		name    string
		trigger Trigger
		want    string
	}{
		{"delay 缺值", Trigger{Type: WorkflowTriggerDelay}, "trigger.value 必填"},
		{"delay 非数字", Trigger{Type: WorkflowTriggerDelay, Value: "3s"}, "trigger.value 必须是数字"},
		{"delay 越界", Trigger{Type: WorkflowTriggerDelay, Value: "3601"}, "trigger.value 超出范围 0-3600"},
		{"delay 负数", Trigger{Type: WorkflowTriggerDelay, Value: "-1"}, "trigger.value 超出范围 0-3600"},
		{"inview 越界", Trigger{Type: WorkflowTriggerInView, Value: "101"}, "trigger.value 必须是 0-100 的整数"},
		{"click 带值", Trigger{Type: WorkflowTriggerClick, Value: "3"}, "trigger.value 不适用于 click 触发"},
		{"load 带 block", Trigger{Type: WorkflowTriggerLoad, Block: true}, "trigger.block 只对 click 触发有效"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wfReject(t, &Workflow{Rules: []WorkflowRule{{
				Trigger: tc.trigger,
				Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
			}}}, tc.want)
		})
	}
}

func TestWorkflowRejectsBadConditions(t *testing.T) {
	cases := []struct {
		name string
		leaf CondLeaf
		want string
	}{
		{"url 缺 key", CondLeaf{Source: WorkflowSourceURL, Op: WorkflowOpEq, Value: "1"}, "leaves[0].key 必须是"},
		{"url key 带空格", CondLeaf{Source: WorkflowSourceURL, Key: "a b", Op: WorkflowOpEq, Value: "1"}, "leaves[0].key 必须是"},
		{"视口非数字", CondLeaf{Source: WorkflowSourceViewport, Op: WorkflowOpGt, Value: "wide"}, "leaves[0].value 必须是像素数"},
		{"视口带 key", CondLeaf{Source: WorkflowSourceViewport, Key: "w", Op: WorkflowOpGt, Value: "768"}, "leaves[0].key 不适用于 viewport"},
		{"设备非法", CondLeaf{Source: WorkflowSourceDevice, Op: WorkflowOpEq, Value: "watch"}, "leaves[0].value 必须是 desktop"},
		{"时间缺 between", CondLeaf{Source: WorkflowSourceTime, Op: WorkflowOpEq, Value: "09:00-18:00"}, "时间段条件必须用 between"},
		{"时间格式错", CondLeaf{Source: WorkflowSourceTime, Op: WorkflowOpBetween, Value: "9-18"}, "leaves[0].value 必须是 HH:MM-HH:MM"},
		{"星期越界", CondLeaf{Source: WorkflowSourceTime, Key: "weekday", Op: WorkflowOpIn, Value: "8"}, "leaves[0].value 必须是 1-7"},
		{"星期未知 key", CondLeaf{Source: WorkflowSourceTime, Key: "month", Op: WorkflowOpIn, Value: "1"}, "leaves[0].key 只支持 weekday"},
		{"between 缺上界", CondLeaf{Source: WorkflowSourceViewport, Op: WorkflowOpBetween, Value: "320"}, "leaves[0].value2 必填"},
		{"value2 乱用", CondLeaf{Source: WorkflowSourceURL, Key: "a", Op: WorkflowOpEq, Value: "1", Value2: "2"}, "leaves[0].value2 只用于 between"},
		{"exists 带值", CondLeaf{Source: WorkflowSourceURL, Key: "a", Op: WorkflowOpExists, Value: "1"}, "leaves[0].value 不适用于 exists"},
		{"eq 缺值", CondLeaf{Source: WorkflowSourceURL, Key: "a", Op: WorkflowOpEq}, "leaves[0].value 必填"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wfReject(t, &Workflow{Rules: []WorkflowRule{{
				Trigger: Trigger{Type: WorkflowTriggerLoad},
				When:    &CondGroup{Leaves: []CondLeaf{tc.leaf}},
				Actions: []Action{{Type: WorkflowActionShow, Target: "p"}},
			}}}, tc.want)
		})
	}
}

func TestWorkflowRejectsBadActions(t *testing.T) {
	cases := []struct {
		name   string
		action Action
		want   string
	}{
		{"show 缺 target", Action{Type: WorkflowActionShow}, "actions[0].target 必填"},
		{"show 带 value", Action{Type: WorkflowActionShow, Target: "p", Value: "x"}, "actions[0].value 不适用于 show"},
		{"class 非法字符", Action{Type: WorkflowActionAddClass, Target: "p", Value: "a;b"}, "actions[0].value class 名只能含"},
		{"class 缺值", Action{Type: WorkflowActionRemoveClass, Target: "p"}, "actions[0].value 必填"},
		{"settext 缺值", Action{Type: WorkflowActionSetText, Target: "p"}, "actions[0].value 必填"},
		{"goto 带 target", Action{Type: WorkflowActionGoto, Target: "p", Value: "/x"}, "actions[0].target 不适用于 goto"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wfReject(t, &Workflow{Rules: []WorkflowRule{{
				Trigger: Trigger{Type: WorkflowTriggerLoad},
				Actions: []Action{tc.action},
			}}}, tc.want)
		})
	}
}

func TestWorkflowTargetsResolveAcrossPage(t *testing.T) {
	page := func(change func(rules *Workflow)) []*Node {
		rules := wfValid()
		change(rules)
		props, err := json.Marshal(map[string]any{"advanced": map[string]any{"workflow": rules}})
		if err != nil {
			t.Fatalf("造 props 失败: %v", err)
		}
		return []*Node{
			// 规则节点写在目标节点之前：前向引用必须能解析。
			{ID: "btn", Type: "core.button", Props: props},
			{ID: "panel", Type: "core.container"},
		}
	}

	if err := ValidateWorkflowTargets(page(func(*Workflow) {})); err != nil {
		t.Fatalf("前向引用被判缺失: %v", err)
	}

	err := ValidateWorkflowTargets(page(func(w *Workflow) {
		w.Rules[0].Actions[0].Target = "ghost"
	}))
	if err == nil || !strings.Contains(err.Error(), `指向不存在的节点: "ghost"`) {
		t.Fatalf("缺失目标未被拦住: %v", err)
	}
	if !strings.Contains(err.Error(), "节点 btn 工作流 rule[0].actions[0].target") {
		t.Fatalf("错误缺少定位路径: %v", err)
	}

	triggerErr := ValidateWorkflowTargets(page(func(w *Workflow) {
		w.Rules[0].Trigger.Target = "nope"
	}))
	if triggerErr == nil || !strings.Contains(triggerErr.Error(), "rule[0].trigger.target") {
		t.Fatalf("触发器目标缺失未被拦住: %v", triggerErr)
	}
}

func TestWorkflowScriptIsCompactJSON(t *testing.T) {
	w := &Workflow{Rules: []WorkflowRule{{
		Trigger: Trigger{Type: WorkflowTriggerClick, Block: true},
		When: &CondGroup{Leaves: []CondLeaf{
			{Source: WorkflowSourceURL, Key: "utm", Op: WorkflowOpEq, Value: `x</script><!--`},
		}},
		Actions: []Action{{Type: WorkflowActionShow, Target: "panel"}},
	}}}
	html, err := WorkflowScriptHTML("btn", w, false)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if !strings.HasPrefix(html, `<script type="application/json" data-wb-wf="btn">`) {
		t.Fatalf("脚本前缀不对: %s", html)
	}
	if strings.Contains(html, "</script><!--") || strings.Count(html, "</script>") != 1 {
		t.Fatalf("脚本内容未转义，可能提前闭合: %s", html)
	}
	body := strings.TrimSuffix(strings.TrimPrefix(html, `<script type="application/json" data-wb-wf="btn">`), "</script>")
	var back struct {
		Rules []WorkflowRule `json:"rules"`
	}
	if err := json.Unmarshal([]byte(body), &back); err != nil {
		t.Fatalf("产物 JSON 解析失败: %v（%s）", err, body)
	}
	if len(back.Rules) != 1 || !back.Rules[0].Trigger.Block {
		t.Fatalf("往返丢字段: %+v", back.Rules)
	}
	if got := back.Rules[0].When.Leaves[0].Value; got != `x</script><!--` {
		t.Fatalf("字符串往返被改写: %q", got)
	}
	if strings.Contains(body, "\n") || strings.Contains(body, "  ") {
		t.Fatalf("JSON 应该是紧凑单行: %s", body)
	}

	preview, err := WorkflowScriptHTML("btn", w, true)
	if err != nil {
		t.Fatalf("预览序列化失败: %v", err)
	}
	if !strings.Contains(preview, `data-wb-wf-preview="1"`) {
		t.Fatalf("预览标记缺失: %s", preview)
	}

	empty, err := WorkflowScriptHTML("btn", &Workflow{}, false)
	if err != nil || empty != "" {
		t.Fatalf("空规则不该产出脚本: %q %v", empty, err)
	}
}

func TestWorkflowRefsMarkLazyTargets(t *testing.T) {
	w := &Workflow{Rules: []WorkflowRule{{
		Trigger: Trigger{Type: WorkflowTriggerClick},
		Actions: []Action{
			{Type: WorkflowActionShow, Target: "panel"},
			{Type: WorkflowActionLoad, Target: "deferred"},
			{Type: WorkflowActionToggle, Target: "deferred"},
		},
	}}}
	targets, lazy := WorkflowRefs(w)
	for _, id := range []string{"panel", "deferred"} {
		if !targets[id] {
			t.Fatalf("%s 未被登记为目标: %+v", id, targets)
		}
	}
	if !lazy["deferred"] {
		t.Fatalf("load 目标未标记 lazy: %+v", lazy)
	}
	if lazy["panel"] {
		t.Fatalf("show 目标不该标记 lazy: %+v", lazy)
	}
}

func TestNodeWorkflowIgnoresOtherProps(t *testing.T) {
	props, err := json.Marshal(map[string]any{
		"text":     "正文",
		"advanced": map[string]any{"workflow": wfValid()},
	})
	if err != nil {
		t.Fatalf("造 props 失败: %v", err)
	}
	w, err := NodeWorkflow(&Node{ID: "n1", Type: "core.text", Props: props})
	if err != nil || w.IsEmpty() {
		t.Fatalf("未取到工作流: %v %v", w, err)
	}

	none, err := NodeWorkflow(&Node{ID: "n2", Type: "core.text", Props: []byte(`{"text":"x"}`)})
	if err != nil || !none.IsEmpty() {
		t.Fatalf("无工作流的节点应返回空: %+v %v", none, err)
	}
}

// TestDisabledRuleIsInertAndUnvalidated 覆盖「停用」这条数据通路：
// 停用的规则不进产物、不占目标、不参与校验，但仍占规则位。
func TestDisabledRuleIsInertAndUnvalidated(t *testing.T) {
	broken := WorkflowRule{
		Trigger:  Trigger{Type: "nonsense"},
		Actions:  []Action{{Type: "explode"}},
		Disabled: true,
	}
	if err := ValidateWorkflow(&Workflow{Rules: []WorkflowRule{broken}}, "btn"); err != nil {
		t.Fatalf("停用的规则不该参与校验: %v", err)
	}
	open := WorkflowRule{
		Trigger: Trigger{Type: WorkflowTriggerClick, Block: true},
		Actions: []Action{{Type: "nonsense"}},
	}
	if err := ValidateWorkflow(&Workflow{Rules: []WorkflowRule{broken, open}}, "btn"); err == nil {
		t.Fatal("启用规则里的非法动作必须报错")
	}

	active := &Workflow{Rules: []WorkflowRule{
		broken,
		{Trigger: Trigger{Type: WorkflowTriggerClick}, Actions: []Action{{Type: WorkflowActionShow, Target: "panel"}},
			Disabled: true},
	}}
	if !active.Active().IsEmpty() {
		t.Fatal("全部停用时 Active 应为空")
	}
	if html, err := WorkflowScriptHTML("btn", active, false); err != nil || html != "" {
		t.Fatalf("全部停用不该产出脚本: %q %v", html, err)
	}
	targets, lazy := WorkflowRefs(active)
	if len(targets) != 0 || len(lazy) != 0 {
		t.Fatalf("停用规则不该占用目标: %v %v", targets, lazy)
	}

	mixed := &Workflow{Rules: []WorkflowRule{
		broken,
		{Trigger: Trigger{Type: WorkflowTriggerClick}, Actions: []Action{{Type: WorkflowActionShow, Target: "panel"}},
			Disabled: true},
		{Trigger: Trigger{Type: WorkflowTriggerClick}, Actions: []Action{{Type: WorkflowActionHide, Target: "spam"}}},
	}}
	html, err := WorkflowScriptHTML("btn", mixed, false)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if strings.Contains(html, "disabled") || strings.Contains(html, "spam") && strings.Count(html, "spam") != 1 {
		t.Fatalf("产物里不该出现停用规则: %s", html)
	}
	if !strings.Contains(html, "panel") && !strings.Contains(html, "spam") {
		t.Fatalf("启用规则必须出现在产物里: %s", html)
	}

	many := &Workflow{}
	for i := 0; i < WorkflowMaxRules+1; i++ {
		many.Rules = append(many.Rules, WorkflowRule{Trigger: Trigger{Type: WorkflowTriggerClick}, Disabled: true,
			Actions: []Action{{Type: WorkflowActionShow, Target: "panel"}}})
	}
	if err := ValidateWorkflow(many, "btn"); err == nil {
		t.Fatal("停用规则仍占规则位：超上限必须报错")
	}
}

func TestWorkflowOtherwise(t *testing.T) {
	w := wfValid()
	r := &w.Rules[0]
	r.Otherwise = []Action{{Type: WorkflowActionOpenDialog, Target: "dialog"}}
	wfReject(t, w, ".otherwise")
	r.When = &CondGroup{Leaves: []CondLeaf{{Source: WorkflowSourceURL, Key: "q", Op: WorkflowOpExists}}}
	for _, invalid := range []Action{
		{Type: "script"}, {Type: WorkflowActionGoto, Value: "javascript:alert(1)"},
		{Type: WorkflowActionOpenDialog}, {Type: WorkflowActionCloseDialog, Target: "dialog", Value: "unexpected"},
	} {
		r.Otherwise[0] = invalid
		wfReject(t, w, ".otherwise[0]")
	}
	r.Otherwise = []Action{{Type: WorkflowActionOpenDialog, Target: "dialog"}, {Type: WorkflowActionLoad, Target: "lazy"}}
	targets, lazy := WorkflowRefs(w)
	if !targets["dialog"] || !targets["panel"] || !lazy["lazy"] || lazy["dialog"] {
		t.Fatalf("引用不完整: %v %v", targets, lazy)
	}
	for len(r.Otherwise) < WorkflowMaxActionsPerRule {
		r.Otherwise = append(r.Otherwise, r.Otherwise[0])
	}
	r.Actions = r.Otherwise
	if err := ValidateWorkflow(w, "owner"); err != nil {
		t.Fatal(err)
	}
	r.Otherwise = append(r.Otherwise, r.Otherwise[0])
	wfReject(t, w, ".otherwise 动作数上限")
}

func TestWorkflowSwitchIndexValidationAndRefs(t *testing.T) {
	for _, val := range []string{"0", "1", "12", "next", "prev"} {
		wf := &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerClick},
			Actions: []Action{{Type: WorkflowActionSwitchIndex, Target: "tabs1", Value: val}},
		}}}
		if err := ValidateWorkflow(wf, "btn"); err != nil {
			t.Fatalf("switchIndex value=%q 应合法，实际 %v", val, err)
		}
		targets, lazy := WorkflowRefs(wf)
		if !targets["tabs1"] || lazy["tabs1"] {
			t.Fatalf("switchIndex 应登记目标 tabs1 且不标 lazy: %v %v", targets, lazy)
		}
	}
	for _, bad := range []string{"", "-1", "abc", "01", "1000"} {
		wf := &Workflow{Rules: []WorkflowRule{{
			Trigger: Trigger{Type: WorkflowTriggerClick},
			Actions: []Action{{Type: WorkflowActionSwitchIndex, Target: "tabs1", Value: bad}},
		}}}
		if err := ValidateWorkflow(wf, "btn"); err == nil {
			t.Fatalf("switchIndex 非法 value=%q 应被拒绝", bad)
		}
	}
	if err := ValidateWorkflow(&Workflow{Rules: []WorkflowRule{{
		Trigger: Trigger{Type: WorkflowTriggerClick},
		Actions: []Action{{Type: WorkflowActionSwitchIndex, Value: "next"}},
	}}}, "btn"); err == nil {
		t.Fatal("switchIndex 缺 target 应被拒绝")
	}
}

func TestWorkflowDialogTargets(t *testing.T) {
	button := &Node{ID: "btn", Type: "core.button", Props: []byte(`{"advanced":{"workflow":{"rules":[
		{"trigger":{"type":"click"},"when":{"leaves":[{"op":"exists","key":"flag","source":"url"}]},
		 "actions":[{"type":"show","target":"btn"}],"otherwise":[{"type":"openDialog","target":"dlg"}]}
	]}}}`)}
	dlg := &Node{ID: "dlg", Type: "core.dialog"}
	if err := ValidateWorkflowTargets([]*Node{button, dlg}); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]*Node{
		{button},
		{button, {ID: "dlg", Type: "core.container"}},
		{button, {ID: "dlg", Type: "core.dialog", Hidden: true}},
		{button, {ID: "loop", Type: "core.articleList", Children: []*Node{dlg}}},
		{button, {ID: "hidden", Hidden: true, Children: []*Node{dlg}}},
		{{ID: "dlg", Type: "core.dialog", Children: []*Node{button}}},
	} {
		if err := ValidateWorkflowTargets(invalid); err == nil || !strings.Contains(err.Error(), "otherwise[0].target") {
			t.Errorf("无效弹窗未正确定位: %v", err)
		}
	}
	button.Props = []byte(`{"advanced":{"workflow":{"rules":[
		{"disabled":true,"trigger":{"type":"click"},"actions":[{"type":"openDialog","target":"missing"}]},
		{"trigger":{"type":"click"},"actions":[{"type":"closeDialog","target":"dlg"}]}
	]}}}`)
	dlg.Children = []*Node{button}
	if err := ValidateWorkflowTargets([]*Node{dlg}); err != nil {
		t.Fatalf("停用入口不应影响关闭按钮: %v", err)
	}
}

func TestCloneWorkflowReferences(t *testing.T) {
	src := &Node{ID: "box", Props: []byte(`{"unrelated":1234567890123456789,"advanced":{"opacity":75,"workflow":{"rules":[
	{"trigger":{"type":"click","target":"btn"},"actions":[{"type":"openDialog","target":"dlg"}],"otherwise":[{"type":"show","target":"external"}]},
	{"disabled":true,"otherwise":[{"type":"closeDialog","target":"dlg"}]}
	]}}}`), Children: []*Node{{ID: "btn"}, {ID: "dlg"}}}
	clone := CloneNodes([]*Node{src}, func(id string) string { return "c-" + id })[0]
	w, err := NodeWorkflow(clone)
	if err != nil || w == nil || w.Rules[0].Trigger.Target != "c-btn" || w.Rules[0].Actions[0].Target != "c-dlg" ||
		w.Rules[0].Otherwise[0].Target != "external" || w.Rules[1].Otherwise[0].Target != "c-dlg" {
		t.Fatalf("复制后的引用错误: %s %v", clone.Props, err)
	}
	if strings.Contains(string(src.Props), "c-dlg") || !strings.Contains(string(clone.Props), "1234567890123456789") || !strings.Contains(string(clone.Props), `"opacity":75`) {
		t.Fatalf("复制影响其它字段: %s %s", src.Props, clone.Props)
	}
}

func TestWorkflowTargetCapabilities(t *testing.T) {
	for _, tc := range []struct {
		typ, props, text string
		index            bool
	}{
		{"core.heading", `{"text":"标题","subtitle":"副标题"}`, "heading", false},
		{"core.text", `{"mode":"plaintext","text":"原文"}`, "plaintext", false},
		{"core.text", `{"mode":"richtext","text":"<b>内容</b>"}`, "", false},
		{"core.text", `{"text":"<p>已排版</p>"}`, "", false},
		{"core.button", `{"text":"打开"}`, "button", false},
		{"core.button", `{"text":""}`, "", false},
		{"core.form", `{}`, "", false},
		{"core.dialog", `{}`, "", false},
		{"core.container", `{}`, "", false},
		{"core.tabs", `{}`, "", true},
		{"core.accordion", `{}`, "", true},
	} {
		target := &Node{ID: "target", Type: tc.typ, Props: []byte(tc.props)}
		if got := WorkflowTextCarrier(target); got != tc.text {
			t.Fatalf("%s %s 文字载体 = %q，期望 %q", tc.typ, tc.props, got, tc.text)
		}
		for _, action := range []Action{{Type: WorkflowActionSetText, Target: "target", Value: "新文字"}, {Type: WorkflowActionSwitchIndex, Target: "target", Value: "next"}} {
			for _, branch := range []string{"actions", "otherwise"} {
				w := wfValid()
				rule := &w.Rules[0]
				rule.Actions[0].Target = "target"
				if branch == "actions" {
					rule.Actions[0] = action
				} else {
					rule.When = &CondGroup{Leaves: []CondLeaf{{Source: WorkflowSourceDevice, Op: WorkflowOpEq, Value: "mobile"}}}
					rule.Otherwise = []Action{action}
				}
				props, err := json.Marshal(map[string]any{"advanced": map[string]any{"workflow": w}})
				if err != nil {
					t.Fatal(err)
				}
				err = ValidateWorkflowTargets([]*Node{{ID: "trigger", Type: "core.button", Props: props}, target})
				allowed := action.Type == WorkflowActionSetText && tc.text != "" || action.Type == WorkflowActionSwitchIndex && tc.index
				if (err == nil) != allowed || err != nil && !strings.Contains(err.Error(), branch+"[0].target") {
					t.Errorf("%s %s %s 应允许=%t，实际 %v", tc.typ, action.Type, branch, allowed, err)
				}
			}
		}
	}
}
