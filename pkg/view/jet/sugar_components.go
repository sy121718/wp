package jet

import (
	"fmt"
	"sync"

	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
)

var (
	adminSugarOnce sync.Once
	adminSugarReg  *engine.SugarRegistry
)

// AdminSugarRegistry 返回后台与公共 UI 内置声明式标签组件的不可变注册表。
//
// 具体组件名、属性契约、插槽与模板路径归 pkg/view/jet 装配层持有，
// 通用引擎 pkg/view/engine 只按 SugarComponent 规则执行展开与校验。
func AdminSugarRegistry() *engine.SugarRegistry {
	adminSugarOnce.Do(func() {
		defs, err := engine.DiscoverComponents(ui.TemplatesFS())
		if err != nil {
			panic(err)
		}
		reg, err := engine.NewSugarRegistry(append(adminSugarComponents(), defs...), engine.ElementDirective{Name: "x-can", Compile: compileAccess}, engine.ElementDirective{Name: "x-resource", Compile: compileAccess})
		if err != nil {
			panic(fmt.Errorf("初始化内置组件标签注册表失败: %w", err))
		}
		adminSugarReg = reg
	})
	return adminSugarReg
}

// ExpandAdminSugar 使用后台内置组件注册表展开模板语法糖。
func ExpandAdminSugar(templateName, src string) (string, error) {
	return engine.ExpandSugar(templateName, src, AdminSugarRegistry())
}

// WithAdminSugar 返回挂载后台内置组件注册表的引擎 Option（供测试或独立 Set 使用）。
func WithAdminSugar() engine.Option {
	return engine.WithSugarRegistry(AdminSugarRegistry())
}

// 复用开块实际提交的地址。显式 allowed 可声明复合动作资格。
func defaultWriteAccess(props map[string]string) {
	if _, ok := props["allowed"]; !ok {
		props["allowed"] = `canAccess(` + props["action"] + `, "POST")`
	}
}

func adminSugarComponents() []engine.SugarComponent {
	return []engine.SugarComponent{
		// ---- 筛选与列表控件 ----
		{
			Tag: "x-search", Element: "input", FixedAttr: "type", FixedValue: "search", ForwardAttrs: true,
			Import:  "/admin/partials/filter_controls.html",
			Kind:    engine.SugarLeaf,
			Block:   "searchField",
			Props:   []string{"id", "name", "value", "placeholder", "ariaLabel", "label", "btnMode", "debounce", "className"},
			Aliases: map[string]string{"class": "className"},
		},
		{
			Tag: "x-filter-reset", Element: "a",
			Import:   "/admin/partials/filter_controls.html",
			Kind:     engine.SugarLeaf,
			Block:    "filterReset",
			Props:    []string{"href", "active"},
			Required: []string{"href"},
		},
		// 特殊语义组件：直接子 <option> 自动展开为 segmentedOpt / multiFilterOpt / selectFilterOpt
		{
			Tag: "x-segmented", Element: "select",
			Import:      "/admin/partials/filter_controls.html",
			Kind:        engine.SugarPair,
			Block:       "segmentedOpen",
			CloseBlock:  "segmentedClose",
			Props:       []string{"label", "ariaLabel"},
			OptionKind:  "segmented",
			OptionProps: []string{"name", "value", "options"},
		},
		{
			Tag: "x-multiselect", Element: "select", FixedAttr: "multiple", FixedValue: "multiple",
			Import:         "/admin/partials/filter_controls.html",
			Kind:           engine.SugarPair,
			Block:          "multiFilterOpen",
			CloseBlock:     "multiFilterClose",
			Props:          []string{"id", "label", "placeholder", "searchPlaceholder", "searchable", "threshold", "debounce"},
			Required:       []string{"name"},
			AutoIDPrefix:   "flt-",
			OptionKind:     "multiselect",
			OptionNilEmpty: true,
			OptionProps:    []string{"name", "value", "options"},
		},
		{
			Tag: "x-select", Element: "select", ForwardAttrs: true,
			Import:           "/admin/partials/filter_controls.html",
			Kind:             engine.SugarPair,
			Block:            "selectFilterOpen",
			CloseBlock:       "selectFilterClose",
			Props:            []string{"id", "name", "label", "ariaLabel", "searchable", "threshold"},
			Required:         []string{"name"},
			AutoIDPrefix:     "flt-",
			OptionKind:       "select",
			OptionChildAfter: true,
			OptionProps:      []string{"value", "options"},
		},
		// ---- 布局壳与表格 ----
		{
			Tag: "x-list-filter", Element: "section",
			Import:     "/admin/partials/list_shell.html",
			Kind:       engine.SugarPair,
			Block:      "listFilterOpen",
			CloseBlock: "listFilterClose",
		},
		{
			Tag: "x-list-card", Element: "section",
			Import:     "/admin/partials/list_shell.html",
			Kind:       engine.SugarPair,
			Block:      "listCardOpen",
			CloseBlock: "listCardClose",
			OpenSuffix: "{{yield listCardTools()}}{{yield listCardHeadClose()}}",
			Props:      []string{"title"},
			Slots: []engine.SugarSlotSpec{
				{Name: "actions", Placement: engine.SlotBeforeOpen},
				{Name: "toolbar", Placement: engine.SlotAfterOpen},
				{Name: "footer", Placement: engine.SlotBeforeClose},
			},
		},
		// 特殊语义组件：head 插槽需解包直接放入 <table> 内，避免字符串捕获破坏表格结构
		{
			Tag: "x-table", Element: "table", ForwardAttrs: true, Aliases: map[string]string{"class": "cls"},
			Import:     "/admin/partials/table_shell.html",
			Kind:       engine.SugarPair,
			Block:      "tableOpen",
			CloseBlock: "tableClose",
			OpenSuffix: "{{yield tableHeadClose()}}",
			Props:      []string{"cls", "wrapCls", "selectable", "key", "ariaLabel", "pinCheck", "pinActions"},
			Slots: []engine.SugarSlotSpec{
				{Name: "head", Placement: engine.SlotAfterOpen, Unwrap: true},
			},
		},
		{
			Tag: "x-bulk-bar", Element: "div",
			Import:     "/admin/partials/bulk_bar.html",
			Kind:       engine.SugarPair,
			Block:      "bulkBarOpen",
			CloseBlock: "bulkBarClose",
			Props:      []string{"count"},
			Defaults: map[string]string{
				"count": `t("uiBulkSelected", "已选 {n} 项")`,
			},
		},
		{
			Tag: "x-bulk-btn", Element: "button", FixedAttr: "type", FixedValue: "submit", Aliases: map[string]string{"class": "cls"},
			Import:   "/admin/partials/bulk_bar.html",
			Kind:     engine.SugarLeaf,
			Block:    "bulkBtn",
			Props:    []string{"label", "confirm", "cls", "danger"},
			Required: []string{"label"},
		},
		{
			Tag: "x-write", Element: "form", FixedAttr: "method", FixedValue: "post", ForwardAttrs: true,
			Import:      "/admin/partials/form_shell.html",
			Kind:        engine.SugarPair,
			Block:       "formOpen",
			CloseBlock:  "formClose",
			Props:       []string{"id", "action", "next", "reload", "close", "target", "swap", "nav", "builder", "className"},
			Aliases:     map[string]string{"class": "className"},
			CloseProps:  []string{"cancelHref", "cancelLabel", "saveLabel", "allowed"},
			SharedProps: []string{"bare"},
			BindProps:   []string{"action"}, CloseDefaults: defaultWriteAccess,
			Required: []string{"id", "action"},
			Defaults: map[string]string{
				"cancelLabel": `t("uiActionCancel", "取消")`,
				"saveLabel":   `t("uiActionSave", "保存")`,
			},
		},
		{
			Tag: "x-drawer", Element: "form", FixedAttr: "method", FixedValue: "post", ForwardAttrs: true,
			Import:     "/admin/partials/drawer_shell.html",
			Kind:       engine.SugarPair,
			Block:      "drawerOpen",
			CloseBlock: "drawerClose",
			BindProps:  []string{"action"}, CloseDefaults: defaultWriteAccess,
			Props:      []string{"id", "action", "next", "reload", "close", "target", "swap", "nav", "builder", "dirtyGuard", "className"},
			Aliases:    map[string]string{"class": "className"},
			CloseProps: []string{"saveLabel", "cancelLabel", "allowed"},
			Required:   []string{"id", "action"},
			Defaults: map[string]string{
				"cancelLabel": `t("uiActionCancel", "取消")`,
				"saveLabel":   `t("uiActionSave", "保存")`,
			},
			Slots: []engine.SugarSlotSpec{
				{Name: "header", Placement: engine.SlotBeforeOpen},
				{Name: "footer", Placement: engine.SlotBeforeClose},
			},
		},
		{
			Tag:          "x-field",
			WrapElements: []string{"input", "textarea", "select"},
			BindProps:    []string{"required"},
			BoolProps:    []string{"wide"},
			Import:       "/admin/partials/form_field.html",
			Kind:         engine.SugarPair,
			Block:        "fieldOpen",
			CloseBlock:   "fieldClose",
			Props:        []string{"label", "required", "wide"},
			CloseProps:   []string{"help", "error"},
			SharedProps:  []string{"id"},
			Required:     []string{"id", "label"},
		},
		// 特殊语义组件：foot 插槽需解包并前置 {{yield modalFoot()}}
		{
			Tag:        "x-modal",
			Import:     "/admin/partials/modal_shell.html",
			Kind:       engine.SugarPair,
			Block:      "modalOpen",
			CloseBlock: "modalClose",
			Props:      []string{"id", "title", "static", "nokeyboard"},
			Required:   []string{"id"},
			Slots: []engine.SugarSlotSpec{
				{Name: "header", Placement: engine.SlotBeforeOpen},
				{Name: "footer", Placement: engine.SlotBeforeClose},
				{Name: "foot", Placement: engine.SlotBeforeClose, Unwrap: true, Prefix: "{{yield modalFoot()}}"},
			},
		},
		// ---- 通用微交互控件 (/ui/*.jet) ----
		// 特殊语义组件：双态按钮（自闭合/纯 t= 走 holdButton，含内部子节点走 holdButtonOpen/Close）
		{
			Tag:                "x-hold-btn",
			Import:             "/ui/hold_button.jet",
			Kind:               engine.SugarLeaf,
			DualMode:           true,
			RequireLabelIfLeaf: true,
			Block:              "holdButton",
			OpenBlock:          "holdButtonOpen",
			CloseBlock:         "holdButtonClose",
			AllowBodyT:         true,
			Props:              []string{"label", "type", "className", "duration", "name", "value", "disabled", "ariaLabel"},
		},
		{
			Tag:    "x-stepper",
			Import: "/ui/stepper.jet",
			Kind:   engine.SugarLeaf,
			Block:  "numberStepper",
			Props:  []string{"name", "id", "value", "min", "max", "step", "className", "inputClass", "placeholder", "ariaLabel", "decLabel", "incLabel", "disabled", "required"},
		},
		{
			Tag:    "x-vernier",
			Import: "/ui/vernier_range.jet",
			Kind:   engine.SugarLeaf,
			Block:  "vernierRange",
			Props:  []string{"name", "id", "value", "min", "max", "step", "unit", "className", "ariaLabel", "disabled"},
		},
		{
			Tag:        "x-reset-dot",
			Import:     "/ui/reset_dot.jet",
			Kind:       engine.SugarLeaf,
			Block:      "resetDot",
			AllowBodyT: true,
			Props:      []string{"label", "dirty", "className", "ariaLabel"},
		},
		{
			Tag:        "x-guarded-switch",
			Import:     "/ui/guarded_switch.jet",
			Kind:       engine.SugarLeaf,
			Block:      "guardedSwitch",
			AllowBodyT: true,
			Props:      []string{"name", "id", "label", "checked", "value", "lidLabel", "className", "disabled"},
		},
		{
			Tag:    "x-count-ring",
			Import: "/ui/count_ring.jet",
			Kind:   engine.SugarLeaf,
			Block:  "countRing",
			Props:  []string{"forId", "max", "className", "ariaLabel"},
		},
		{
			Tag:    "x-inline-edit",
			Import: "/ui/inline_edit.jet",
			Kind:   engine.SugarLeaf,
			Block:  "inlineEdit",
			Props:  []string{"name", "value", "placeholder", "type", "className", "ariaLabel"},
		},
		{
			Tag:          "x-dismiss-chip",
			Import:       "/ui/dismiss_chip.jet",
			Kind:         engine.SugarLeaf,
			Block:        "dismissChip",
			AllowBodyT:   true,
			RequireLabel: true,
			Props:        []string{"label", "value", "undoLabel", "removeLabel", "className"},
		},
		{
			Tag:               "x-split-btn",
			Import:            "/ui/split_button.jet",
			Kind:              engine.SugarPair,
			Block:             "splitButtonOpen",
			CloseBlock:        "splitButtonClose",
			DefaultEmptyLabel: true,
			Props:             []string{"label", "type", "className", "name", "value", "disabled", "toggleLabel"},
		},
		{
			Tag:    "x-push-range",
			Import: "/ui/push_range.jet",
			Kind:   engine.SugarLeaf,
			Block:  "pushRange",
			Props:  []string{"nameLow", "nameHigh", "min", "max", "step", "gap", "low", "high", "unit", "className"},
		},
		{
			Tag:    "x-aspect-lock",
			Import: "/ui/aspect_lock.jet",
			Kind:   engine.SugarLeaf,
			Block:  "aspectLock",
			Props:  []string{"nameW", "nameH", "width", "height", "locked", "presets", "className"},
		},
		{
			Tag:    "x-token-search",
			Import: "/ui/token_search.jet",
			Kind:   engine.SugarLeaf,
			Block:  "tokenSearch",
			Props:  []string{"name", "value", "placeholder", "suggestions", "className"},
		},
		{
			Tag:    "x-private-val",
			Import: "/ui/private_value.jet",
			Kind:   engine.SugarLeaf,
			Block:  "privateValue",
			Props:  []string{"value", "timeout", "toggleLabel", "className"},
		},
		{
			Tag:    "x-budget-gauge",
			Import: "/ui/budget_gauge.jet",
			Kind:   engine.SugarLeaf,
			Block:  "budgetGauge",
			Props:  []string{"value", "warn", "danger", "segments", "label", "sub", "className"},
		},
		{
			Tag:        "x-spending-donut",
			Import:     "/ui/spending_donut.jet",
			Kind:       engine.SugarPair,
			Block:      "spendingDonutOpen",
			CloseBlock: "spendingDonutClose",
			Props:      []string{"title", "total", "className"},
		},
		{
			Tag:        "x-dot-bars",
			Import:     "/ui/dot_bars.jet",
			Kind:       engine.SugarPair,
			Block:      "dotBarsOpen",
			CloseBlock: "dotBarsClose",
			Props:      []string{"title", "unit", "className"},
		},
		{
			Tag:    "x-forecast-band",
			Import: "/ui/forecast_band.jet",
			Kind:   engine.SugarLeaf,
			Block:  "forecastBand",
			Props:  []string{"actual", "forecast", "low", "high", "label", "unit", "className"},
		},
		{
			Tag:    "x-scan-ring",
			Import: "/ui/scan_ring.jet",
			Kind:   engine.SugarLeaf,
			Block:  "scanRing",
			Props:  []string{"progress", "state", "label", "className"},
		},
		// ---- 按需业务区块外壳 ----
		{
			Tag:      "x-widget",
			Import:   "/admin/partials/widget_shell.html",
			Kind:     engine.SugarLeaf,
			Block:    "widgetSlot",
			Props:    []string{"src", "id", "trigger", "swap", "lines", "includeSel", "className", "retryLabel", "authz"},
			Required: []string{"src"},
			Aliases: map[string]string{
				"class":   "className",
				"include": "includeSel",
			},
			IntProps: []string{"lines"},
			Forbidden: map[string]string{
				"perm": `不按权限码鉴权，请省略（默认校验 src 路径）或使用 authz="/api/..." 指定权限路径`,
			},
			Defaults: map[string]string{
				"retryLabel": `t("wbEditorRetry", "重试")`,
			},
		},
	}
}
