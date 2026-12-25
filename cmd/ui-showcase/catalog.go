package main

import "strings"

type showcaseItem struct {
	ID         string
	Category   string
	Behaviors  []string
	TitleZH    string
	TitleEN    string
	SummaryZH  string
	SummaryEN  string
	Template   string
	Minimal    string
	ComposedZH string
	ComposedEN string
	States     []string
	Attrs      []string
	KeyboardZH string
	KeyboardEN string
	Assets     []string
	TestRef    string
}

type renderedItem struct {
	ID        string
	Category  string
	Behaviors string
	Title     string
	Summary   string
	HTML      string
	Minimal   string
	Source    string
	Composed  string
	States    string
	Attrs     string
	Keyboard  string
	Assets    string
	TestRef   string
}

type filterOption struct {
	Value string
	Label string
}

func categoriesFor(lang string) []filterOption {
	if lang == "en-US" {
		return []filterOption{
			{"all", "All"},
			{"foundations", "Foundations"},
			{"controls", "Base Controls"},
			{"overlays", "Overlays & Nav"},
			{"composites", "Composites"},
			{"scenarios", "4 Micro Scenarios"},
		}
	}
	return []filterOption{
		{"all", "全部"},
		{"foundations", "视觉基础"},
		{"controls", "基础控件"},
		{"overlays", "弹层与导航"},
		{"composites", "组合部件"},
		{"scenarios", "四个微交互场景"},
	}
}

func behaviorsFor(lang string) []filterOption {
	if lang == "en-US" {
		return []filterOption{
			{"all", "All behaviors"},
			{"keyboard", "Keyboard"},
			{"async", "Async / Form"},
			{"drag", "Drag / Interrupt"},
			{"a11y", "Accessibility"},
			{"reduced-motion", "Reduced motion"},
		}
	}
	return []filterOption{
		{"all", "全部行为"},
		{"keyboard", "键盘操作"},
		{"async", "异步 / 表单"},
		{"drag", "拖动 / 中断"},
		{"a11y", "无障碍"},
		{"reduced-motion", "减少动态效果"},
	}
}

func matchesSearch(s showcaseItem, q, _ string) bool {
	ql := strings.ToLower(q)
	hay := strings.ToLower(strings.Join([]string{
		s.ID, s.Category, s.TitleZH, s.TitleEN, s.SummaryZH, s.SummaryEN,
		s.ComposedZH, s.ComposedEN,
		strings.Join(s.Behaviors, " "), strings.Join(s.Attrs, " "),
	}, " "))
	return strings.Contains(hay, ql)
}

var catalog = []showcaseItem{
	{
		ID:         "tokens-alignment",
		Category:   "foundations",
		Behaviors:  []string{"a11y"},
		TitleZH:    "令牌、色板与同行尺寸对齐",
		TitleEN:    "Tokens, Palette & Same-Row Alignment",
		SummaryZH:  "校验紧凑（28px）、默认（36px）、大（42px）三档高度，Button / Input / Select / DateRange / Stepper 同行基线对齐。",
		SummaryEN:  "Verifies compact (28px), default (36px), and large (42px) heights aligned across Button, Input, Select, DateRange, and Stepper.",
		Template:   "demos/tokens_alignment.jet",
		Minimal:    `<div class="sc-row">` + "\n" + `    <button type="button" class="btn btn-primary">Save</button>` + "\n" + `    <input type="text" class="form-input" aria-label="Name">` + "\n" + `    <select class="form-select" aria-label="Role"><option>Admin</option></select>` + "\n" + `</div>`,
		ComposedZH: "搭配 theme.css 与 ui.css 的 --ui-control-h-{sm,md,lg} 与 --sky-c-border-input（≥3:1 交互边界）。",
		ComposedEN: "Uses --ui-control-h-{sm,md,lg} and --sky-c-border-input (>=3:1 boundary) from theme.css and ui.css.",
		States:     []string{"compact 28px", "default 36px", "large 42px", "light/dark/palette"},
		Attrs:      []string{"data-theme", "data-ui-palette"},
		KeyboardZH: "Tab 依次穿过同行控件，焦点环统一 2px 且清晰可见。",
		KeyboardEN: "Tab moves across row controls with a uniform 2px visible focus ring.",
		Assets:     []string{"theme.min.css", "ui.min.css"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "button",
		Category:   "controls",
		Behaviors:  []string{"keyboard", "a11y", "reduced-motion"},
		TitleZH:    "Button 按钮",
		TitleEN:    "Button",
		SummaryZH:  "默认、主操作、次操作、幽灵、危险、图标按钮，覆盖三档尺寸、禁用与忙碌态。",
		SummaryEN:  "Default, primary, secondary, ghost, danger, and icon buttons across sizes, disabled, and busy states.",
		Template:   "demos/button.jet",
		Minimal:    `<button type="button" class="btn btn-primary">Save</button>`,
		ComposedZH: "可直接写原生 <button class=\"btn btn-primary\">，或 import \"/ui/button.jet\" 调用 uiButton。",
		ComposedEN: "Use native <button class=\"btn btn-primary\"> or import \"/ui/button.jet\" and call uiButton.",
		States:     []string{"default", "hover", "focus-visible", "active", "disabled", "busy"},
		Attrs:      []string{"type", "disabled", "aria-busy", "class=btn*"},
		KeyboardZH: "Tab 聚焦，Enter / Space 触发；disabled 自动跳过。",
		KeyboardEN: "Tab focuses, Enter / Space activates; disabled buttons are skipped.",
		Assets:     []string{"ui.min.css", "admin-ui.bundle.min.js (busy)"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "input-textarea",
		Category:   "controls",
		Behaviors:  []string{"keyboard", "a11y"},
		TitleZH:    "Input / Textarea / Label & Field",
		TitleEN:    "Input / Textarea / Label & Field",
		SummaryZH:  "原生输入与多行文本，配合 x-field 自动关联 label、必填号、help 与 aria-invalid/error。",
		SummaryEN:  "Native inputs and textareas enhanced with x-field for label, required, help, and aria-invalid/error.",
		Template:   "demos/input_textarea.jet",
		Minimal:    `<input x-field id="site-title" name="title" :label='t("title", "Title")' required>`,
		ComposedZH: "表单校验失败时保留输入并把错误 ID 合并进 aria-describedby。",
		ComposedEN: "Preserves input on validation failure and merges error IDs into aria-describedby.",
		States:     []string{"default", "focus-visible", "readonly", "disabled", "invalid", "help"},
		Attrs:      []string{"x-field", "id", "name", "required", "readonly", "disabled", "aria-invalid"},
		KeyboardZH: "Tab 聚焦，输入自动关联 label；错误态通过 aria-describedby 朗读。",
		KeyboardEN: "Tab focuses via associated label; error hints are exposed through aria-describedby.",
		Assets:     []string{"ui.min.css"},
		TestRef:    "pkg/view/jet (TestNativeField*)",
	},
	{
		ID:         "select",
		Category:   "controls",
		Behaviors:  []string{"keyboard", "a11y"},
		TitleZH:    "Select（原生与增强）",
		TitleEN:    "Select (Native & Enhanced)",
		SummaryZH:  "原生 select.form-select（含 compact / sm / lg）与 data-ui-select 增强下拉共用同一外观与键盘语义。",
		SummaryEN:  "Native select.form-select (compact / sm / lg) and enhanced data-ui-select share tokens and keyboard semantics.",
		Template:   "demos/select.jet",
		Minimal:    `<select class="form-select" name="region" aria-label="Region"><option value="hz">Hangzhou</option></select>`,
		ComposedZH: "增强下拉保留隐藏原生 <select>，表单 name/value 与 FormData 原样提交；.wbs 自动继承 compact/lg 高度。",
		ComposedEN: "Enhanced select keeps the hidden native <select> so FormData submits unchanged; .wbs inherits compact/lg height.",
		States:     []string{"default", "focus-visible", "disabled", "invalid", "searchable"},
		Attrs:      []string{"data-ui-select", "data-wb-search", "name", "id", "disabled"},
		KeyboardZH: "Enter / Space / ↓ 展开，↑/↓/Home/End 漫游，Esc 关闭并恢复焦点至触发器。",
		KeyboardEN: "Enter / Space / ArrowDown opens, arrows / Home / End navigate, Esc closes and restores focus.",
		Assets:     []string{"ui.min.css", "select.js (admin-ui.bundle.min.js)"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "check-radio-switch",
		Category:   "controls",
		Behaviors:  []string{"keyboard", "a11y", "reduced-motion"},
		TitleZH:    "Checkbox / Radio / Switch",
		TitleEN:    "Checkbox / Radio / Switch",
		SummaryZH:  "原生复选、单选与纯 CSS role=\"switch\" 开关；无 JS 可用，完整保留 FormData。",
		SummaryEN:  "Native checkbox, radio, and pure-CSS role=\"switch\" toggle with zero JS required and intact FormData.",
		Template:   "demos/check_radio_switch.jet",
		Minimal:    `<label class="ui-switch"><input type="checkbox" role="switch" name="enabled" value="1"> <span>Enabled</span></label>`,
		ComposedZH: "可直接使用 .checkbox / .radio / .ui-switch，或调用 ui/{checkbox,radio,switch}.jet。",
		ComposedEN: "Use .checkbox / .radio / .ui-switch directly, or call ui/{checkbox,radio,switch}.jet.",
		States:     []string{"unchecked", "checked", "disabled", "focus-visible", "invalid"},
		Attrs:      []string{"type=checkbox|radio", "role=switch", "name", "value", "checked", "disabled"},
		KeyboardZH: "Space 切换 Checkbox / Switch；方向键切换同组 Radio。",
		KeyboardEN: "Space toggles Checkbox / Switch; Arrow keys switch Radio group items.",
		Assets:     []string{"ui.min.css"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "badge-sep-spinner",
		Category:   "controls",
		Behaviors:  []string{"a11y", "reduced-motion"},
		TitleZH:    "Badge / Separator / Spinner / Alert / Skeleton",
		TitleEN:    "Badge / Separator / Spinner / Alert / Skeleton",
		SummaryZH:  "五档语义徽标、水平/垂直分隔线、加载指示器（减动效静止虚环）、提示条与骨架屏。",
		SummaryEN:  "Semantic badges, horizontal/vertical separators, reduced-motion-safe spinner, alerts, and skeletons.",
		Template:   "demos/badge_sep_spinner.jet",
		Minimal:    `<span x-badge tone="success">Published</span>` + "\n" + `<span class="ui-spinner" role="status" aria-label="Loading"></span>`,
		ComposedZH: "独立加载指示器传 label 输出 role=\"status\"；按钮内装饰省略 label 保持 aria-hidden。",
		ComposedEN: "Standalone spinner outputs role=\"status\" when label is set; decorative inline spinners stay aria-hidden.",
		States:     []string{"success", "warning", "danger", "info", "mute", "active", "spinner sm/md/lg"},
		Attrs:      []string{"x-badge", "role=separator", "role=status", "x-alert", "x-skeleton"},
		KeyboardZH: "静态提示不抢焦点；assertive / polite 通过 ARIA live 播报。",
		KeyboardEN: "Static indicators avoid stealing focus; live regions announce via ARIA.",
		Assets:     []string{"ui.min.css"},
		TestRef:    "internal/templates/ui_css_test.go",
	},
	{
		ID:         "overlays-nav",
		Category:   "overlays",
		Behaviors:  []string{"keyboard", "a11y", "reduced-motion"},
		TitleZH:    "Dialog / Drawer / Dropdown / Popover / Tooltip / Tabs / Toast",
		TitleEN:    "Dialog / Drawer / Dropdown / Popover / Tooltip / Tabs / Toast",
		SummaryZH:  "全部弹层复用 WBUI.layer / popover / roving，Esc 只关最上层并正确恢复焦点。",
		SummaryEN:  "All overlays share WBUI.layer / popover / roving so Esc closes only the topmost layer and restores focus.",
		Template:   "demos/overlays_nav.jet",
		Minimal:    `<button type="button" class="btn btn-sm" data-modal-open="my-modal">Open Dialog</button>` + "\n" + `<dialog x-modal id="my-modal" title="Confirm"><p>Body</p></dialog>`,
		ComposedZH: "支持抽屉内打开弹窗/下拉嵌套验证；脏表单关闭取消后抽屉仍可被 Esc 关闭。",
		ComposedEN: "Supports nested Drawer -> Dialog/Dropdown; cancelling a dirty-guard confirm keeps Esc active on the drawer.",
		States:     []string{"closed", "open", "nested", "disabled-item", "focus-restore"},
		Attrs:      []string{"x-modal", "data-drawer-open", "x-dropdown", "x-popover", "data-wb-hover", "x-tabs"},
		KeyboardZH: "Esc 只关栈顶并归还焦点；菜单 ↑/↓/Home/End 跳过禁用项；Tab 关闭非模态菜单；Tabs ←/→/Home/End。",
		KeyboardEN: "Esc dismisses top layer only; menus skip disabled items; Tab closes menu; Tabs support Arrow/Home/End.",
		Assets:     []string{"ui.min.css", "primitives.js", "modal.js", "drawer.js", "dropdown.js", "hovercard.js", "tabs.js", "toast.js"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "composites",
		Category:   "composites",
		Behaviors:  []string{"async", "keyboard", "a11y"},
		TitleZH:    "组合部件：写表单（取消/403/单次提交）、日期区间、分页与折叠",
		TitleEN:    "Composites: Write Form (Cancel/403/Single Submit), Date Range, Pagination & Details",
		SummaryZH:  "原生 <form x-write> 对接回环模拟 Action 端点，演示成功单次提交、403 保留输入、字段错误定位与原生 details。",
		SummaryEN:  "Native <form x-write> against loopback mock Action endpoint covering single submit, 403 input preservation, and native details.",
		Template:   "demos/composites.jet",
		Minimal:    `<div x-date-range><input type="date" name="from" aria-label="From"><input type="date" name="to" aria-label="To"></div>`,
		ComposedZH: "分页直接消费 pagination.NewPage 计算结果；折叠直接使用原生 <details>/<summary>。",
		ComposedEN: "Pagination renders pagination.NewPage facts directly; collapse uses native <details>/<summary>.",
		States:     []string{"ok", "403-preserve", "field-error", "dirty-cancel", "empty", "details-open"},
		Attrs:      []string{"data-write", "data-write-feedback", "x-date-range", "x-pagination", "details"},
		KeyboardZH: "Enter 提交并防重复；错误自动聚焦首个 aria-invalid 控件；details 原生 Enter/Space 折叠。",
		KeyboardEN: "Enter submits with dedup; errors focus first aria-invalid field; details uses native keyboard toggle.",
		Assets:     []string{"ui.min.css", "request.js", "native-form.js", "daterange.js"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "scenario-split-button",
		Category:   "scenarios",
		Behaviors:  []string{"keyboard", "a11y", "reduced-motion"},
		TitleZH:    "场景① 拆分按钮（Split Button）",
		TitleEN:    "Scenario 1: Split Button",
		SummaryZH:  "主操作与下拉菜单独立；含完整菜单（跳过禁用项）、权限减少无菜单项时自动隐藏空箭头按钮。",
		SummaryEN:  "Independent primary action and menu; skips disabled items and hides empty toggle when permissions remove all items.",
		Template:   "demos/scenario_split_button.jet",
		Minimal:    `{{import "/ui/split_button.jet"}}` + "\n" + `{{yield splitButtonOpen(label="Publish", showToggle=false)}}{{yield splitButtonClose()}}`,
		ComposedZH: "基于 pkg/view/ui/templates/ui/split_button.jet 与 split_button.ts（复用 WBUI.popover + layer + roving）。",
		ComposedEN: "Built on pkg/view/ui/templates/ui/split_button.jet and split_button.ts (reuses WBUI.popover, layer, and roving).",
		States:     []string{"normal", "open", "disabled-item", "permission-reduced-single"},
		Attrs:      []string{"data-wb-split-btn", "data-split-primary", "data-split-toggle", "data-split-single"},
		KeyboardZH: "主按钮独立 Enter/Space；箭头键 ↓/Enter/Space 展开，↑/↓/Home/End 跳过禁用项，Esc 焦点回到箭头按钮。",
		KeyboardEN: "Primary submits independently; toggle opens menu, roving skips disabled items, Esc restores focus to toggle.",
		Assets:     []string{"ui.min.css", "primitives.js", "split_button.js"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "scenario-numeric-reset",
		Category:   "scenarios",
		Behaviors:  []string{"drag", "keyboard", "a11y", "reduced-motion"},
		TitleZH:    "场景② 数值精调与复位（Scrub / Stepper / Vernier / Reset Dot）",
		TitleEN:    "Scenario 2: Numeric Precision & Reset",
		SummaryZH:  "支持键盘上下键与四则算式、拖动调节、Esc/pointercancel 取消恢复初值、精度上下限一致及改动点复位。",
		SummaryEN:  "Keyboard stepping, safe arithmetic, horizontal scrub, vernier drag cancel/Esc restore, step/min/max bounds, and reset dot.",
		Template:   "demos/scenario_numeric_reset.jet",
		Minimal:    `<div x-stepper id="qty" name="qty" value="10" min="0" max="100" step="1" ariaLabel="Quantity"></div>`,
		ComposedZH: "组合 stepper.jet / vernier_range.jet / reset_dot.jet；reset_dot 通过 data-reset-for 声明式绑定默认值。",
		ComposedEN: "Combines stepper.jet, vernier_range.jet, and reset_dot.jet; reset_dot binds defaults via data-reset-for.",
		States:     []string{"default", "dirty", "dragging", "cancelled-restored", "at-limit", "reset"},
		Attrs:      []string{"data-wb-stepper", "data-wb-scrub", "data-wb-vernier", "data-wb-reset-dot", "data-reset-for"},
		KeyboardZH: "↑/↓ 按 step 调节；拖动中按 Esc 恢复拖动前初值；算式回车结算；Tab 可聚焦复位点回车恢复默认值。",
		KeyboardEN: "Arrow keys step; Esc during drag restores start value; Enter evaluates formula; Reset dot restores default via keyboard.",
		Assets:     []string{"ui.min.css", "spring.js", "scrub.js", "vernier.js", "reset_dot.js"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "scenario-table-check",
		Category:   "scenarios",
		Behaviors:  []string{"drag", "keyboard", "a11y"},
		TitleZH:    "场景③ 表格跨行勾选、树表隐藏与外部批量表单",
		TitleEN:    "Scenario 3: Table Swipe Check, Tree Hidden Rows & External Bulk Form",
		SummaryZH:  "复用 x-table 与 data-tree-table，跳过禁用与折叠隐藏行，支持外部批量表单关联，触屏滑动不误选。",
		SummaryEN:  "Reuses x-table and data-tree-table, excludes disabled and collapsed hidden rows, binds external bulk form, ignores touch scroll.",
		Template:   "demos/scenario_table_check.jet",
		Minimal:    `<form id="bulk"><span data-check-count>0</span></form>` + "\n" + `<td x-row-check-for :value="r.ID" form="bulk"></td>`,
		ComposedZH: "checkForm 与 x-row-check-for 的 form 指向同一静态表单 ID；计数与提交均剔除隐藏/禁用项。",
		ComposedEN: "checkForm and x-row-check-for point to the same static form ID; counts and submissions exclude hidden/disabled rows.",
		States:     []string{"unchecked", "indeterminate", "all-visible-checked", "collapsed-hidden", "disabled-row", "external-form"},
		Attrs:      []string{"x-table", "data-tree-table", "checkForm", "data-check-all", "data-check-item", "data-check-count"},
		KeyboardZH: "Space 勾选当前行或全选；树表折叠按钮 Enter/Space 切换子行并自动取消隐藏行勾选。",
		KeyboardEN: "Space toggles row or select-all; tree toggle hides child rows and unchecks them from bulk count.",
		Assets:     []string{"ui.min.css", "swipe_check.js", "tree-table.js", "check_count.js", "admin.js"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "scenario-state-switch",
		Category:   "scenarios",
		Behaviors:  []string{"async", "keyboard", "a11y", "reduced-motion"},
		TitleZH:    "场景④ 状态开关（等待 / 成功 / 失败回滚 / 迟到响应 / 保险盖）",
		TitleEN:    "Scenario 4: State Switch (Pending / OK / Rollback / Stale / Guarded Lid)",
		SummaryZH:  "覆盖乐观切换的 aria-busy、慢请求微转圈、成功提交、409 失败回滚、取消终态锁定与乱序丢弃，以及防误触保护盖。",
		SummaryEN:  "Covers aria-busy pending, delayed spinner, success commit, rollback on failure, cancel terminal lock, stale discard, and guarded lid.",
		Template:   "demos/scenario_state_switch.jet",
		Minimal:    `<label class="ui-switch" data-wb-opt-switch="1"><input type="checkbox" role="switch" name="active"> <span>Active</span></label>`,
		ComposedZH: "终态（成功/失败/取消）一次锁定，迟到或无序号回调均不得覆盖；高风险操作须依赖服务端鉴权与确认框。",
		ComposedEN: "Terminal states (ok/fail/cancel) settle once so late or unsequenced callbacks are ignored; lids never replace server authz.",
		States:     []string{"idle", "pending", "ok", "fail-rollback", "cancelled-locked", "stale-ignored", "lid-closed/open"},
		Attrs:      []string{"data-wb-opt-switch", "data-wb-guarded-switch", "aria-busy", "data-switch-state", "data-switch-seq"},
		KeyboardZH: "Space 拨动开关；保护盖开启时 Esc 自动合盖并把焦点还给盖子按钮。",
		KeyboardEN: "Space toggles switch; Esc closes open guarded lid and restores focus to lid trigger.",
		Assets:     []string{"ui.min.css", "guarded_switch.js"},
		TestRef:    "pkg/view/ui/assets/js/ui/design-system-browser.test.cjs",
	},
	{
		ID:         "x-action-patterns",
		Category:   "composites",
		Behaviors:  []string{"async", "keyboard", "a11y"},
		TitleZH:    "x-action 四类行操作模式（内联 / 隐藏 / 共享宿主 / 危险确认）",
		TitleEN:    "x-action Row Patterns (Inline / Hidden / Shared Host / Danger)",
		SummaryZH:  "使用真实 Jet 编译展示普通内联、hidden 外置隐藏、host-status 共享宿主与 danger 危险确认四种模式，覆盖无权剪枝。",
		SummaryEN:  "Compiles real Jet x-action templates covering inline, hidden external, shared host status, danger confirm, and unauthorized pruning.",
		Template:   "demos/x_action_patterns.jet",
		Minimal:    `<form x-action method="post" id="row-del-1" action="/api/delete" hidden confirm="Delete?" danger><input type="hidden" name="id" value="1"></form>`,
		ComposedZH: "hidden 要求 id 并省略内部状态区；host-status 复用外层 [data-write-host]；danger 必须配 confirm。",
		ComposedEN: "hidden requires id and omits internal status; host-status reuses enclosing [data-write-host]; danger requires confirm.",
		States:     []string{"inline", "hidden-external", "shared-host", "danger-confirm", "denied-pruned"},
		Attrs:      []string{"x-action", "hidden", "host-status", "danger", "dirty-guard", "feedback"},
		KeyboardZH: "按钮 Tab 聚焦 Enter/Space 触发；危险确认框支持 Esc 取消且零请求。",
		KeyboardEN: "Enter/Space activates buttons; Esc cancels the danger confirm dialog with zero requests.",
		Assets:     []string{"ui.min.css", "request.js", "native-form.js", "confirm.js"},
		TestRef:    "internal/templates/x_action_a0_browser_test.go",
	},
}
