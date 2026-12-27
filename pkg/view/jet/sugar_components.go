package jet

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
)

var (
	adminSugarOnce sync.Once
	adminSugarReg  *engine.SugarRegistry
)

// AdminSugarRegistry 返回后台与公共 UI 内置原生元素增强组件的不可变注册表。
//
// 具体组件名、属性契约、插槽与模板路径归 pkg/view/jet 装配层持有，
// 通用引擎 pkg/view/engine 只按 SugarComponent 规则执行展开与校验。
func AdminSugarRegistry() *engine.SugarRegistry {
	adminSugarOnce.Do(func() {
		defs, err := engine.DiscoverComponents(ui.TemplatesFS())
		if err != nil {
			panic(err)
		}
		for i := range defs {
			switch defs[i].Tag {
			case "x-action":
				bindResourceControl(&defs[i], "action", "POST", "label", "iconName", "params", "className")
				defs[i].Props = slices.DeleteFunc(defs[i].Props, func(s string) bool { return s == "hostStatus" })
				defs[i].SharedProps = []string{"target", "hidden"}
				defs[i].CloseProps = []string{"hostStatus"}
				defs[i].BoolProps = []string{"reload", "hidden", "hostStatus", "danger", "dirtyGuard"}
				for attr, reason := range map[string]string{
					"data-write-target":   "请使用 target 声明交换目标",
					"data-write-swap":     "请使用 swap 声明交换方式",
					"data-write-reload":   "请使用 reload 布尔属性",
					"data-write-feedback": "请使用 feedback 声明反馈模式",
					"data-confirm-danger": "请使用 danger 配合 confirm 声明危险确认",
					"data-dirty-guard":    "请使用 dirty-guard 布尔属性",
					"data-write-status":   "状态区由 x-action 或宿主 [data-write-host] 统一管理",
					"data-write-result":   "结果区由 x-action 或外部 target 统一管理",
				} {
					defs[i].Forbidden[attr] = reason
				}
				defs[i].ForbiddenBodyAttrs = map[string]string{
					"data-write-result": "结果区由 x-action 自动生成，外部目标请用 target=\"#id\"",
					"data-write-status": "状态区由 x-action 或独立宿主 [data-write-host] 统一管理",
				}
				defs[i].BodyBoundaryAttrs = []string{"data-write-host", "data-widget"}
			case "x-drawer-trigger":
				bindResourceControl(&defs[i], "src", "GET", "label", "iconName")
				for _, name := range []string{"data-drawer-open", "data-drawer-title", "data-drawer-size", "data-drawer-src"} {
					defs[i].Forbidden[name] = "抽屉属性由组件统一生成"
				}
			case "x-badge":
				defs[i].AllowBodyT = true
			case "x-tabs":
				defs[i].Props = append(defs[i].Props, "active")
				defs[i].BindScope = bindTabs
			case "x-tab":
				defs[i].ImplicitFixed = true
				defs[i].DualMode = true
				defs[i].RequireLabelIfLeaf = true
				defs[i].OpenBlock = "tabButtonOpen"
				defs[i].CloseBlock = "tabButtonClose"
			case "x-empty-cell", "x-empty-row":
				defs[i].InScope = bindEmptySpan
			case "x-row-check", "x-row-check-for":
				defs[i].InScope = bindRowCheck
			case "x-row-actions":
				defs[i].InScope = bindRowActions
			}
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
func defaultWriteAccess(props map[string]string, guardedAttr string) {
	if _, ok := props["allowed"]; !ok {
		if guardedAttr == "action" {
			props["allowed"] = "true"
			return
		}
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
		{
			Tag: "x-filter-links", Element: "div",
			Import: "/admin/partials/filter_controls.html",
			Kind:   engine.SugarPair,
			Block:  "filterLinksOpen", CloseBlock: "filterLinksClose",
			Props:       []string{"ariaLabel", "role"},
			OptionKind:  "links",
			OptionProps: []string{"name", "url", "value"},
			Required:    []string{"name", "url", "ariaLabel"},
			Defaults:    map[string]string{"value": `""`, "role": `"group"`},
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
		// 表头只渲染一次，空态行按已捕获的内容计算列宽。
		{
			Tag: "x-table", Element: "table", ForwardAttrs: true, Aliases: map[string]string{"class": "cls"},
			Import:     "/admin/partials/table_shell.html",
			Kind:       engine.SugarPair,
			Block:      "tableOpen",
			CloseBlock: "tableClose",
			OpenSuffix: "{{yield tableHeadClose()}}",
			Props:      []string{"cls", "wrapCls", "selectable", "actions", "actionsLabel", "key", "ariaLabel", "pinCheck", "pinActions", "checkForm"},
			BoolProps:  []string{"selectable", "actions", "pinCheck", "pinActions"},
			Defaults:   map[string]string{"selectable": "false", "actions": "false", "actionsLabel": `t("uiColActions","操作")`},
			BindScope:  bindTableLayout,
			InScope:    validateCheckForm,
			Slots: []engine.SugarSlotSpec{
				{Name: "head", Placement: engine.SlotBeforeOpen, Required: true},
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
			Tag: "x-bulk-btn", Element: "button", FixedAttr: "type", FixedValue: "submit",
			Aliases:            map[string]string{"class": "cls", "data-confirm": "confirm", "data-confirm-danger": "danger"},
			Import:             "/admin/partials/bulk_bar.html",
			Kind:               engine.SugarLeaf,
			DualMode:           true,
			RequireLabelIfLeaf: true,
			AllowBodyT:         true,
			ForwardAttrs:       true,
			Block:              "bulkBtn",
			OpenBlock:          "bulkBtnOpen",
			CloseBlock:         "bulkBtnClose",
			Props:              []string{"label", "confirm", "cls", "danger"},
			BoolProps:          []string{"danger"},
		},
		{
			Tag: "x-write", Element: "form", FixedAttr: "method", FixedValue: "post", ImplicitFixed: true, ForwardAttrs: true,
			Import:      "/admin/partials/form_shell.html",
			Kind:        engine.SugarPair,
			Block:       "formOpen",
			CloseBlock:  "formClose",
			Props:       []string{"id", "action", "next", "reload", "close", "target", "swap", "nav", "builder", "className"},
			Aliases:     map[string]string{"class": "className"},
			CloseProps:  []string{"cancelHref", "cancelLabel", "saveLabel", "allowed"},
			BoolProps:   []string{"allowed", "reload", "bare"},
			SharedProps: []string{"bare"},
			BindProps:   []string{"action"}, CloseDefaults: defaultWriteAccess,
			Required: []string{"id", "action"},
			Defaults: map[string]string{
				"cancelLabel": `t("uiActionCancel", "取消")`,
				"saveLabel":   `t("uiActionSave", "保存")`,
			},
		},
		{
			Tag: "x-drawer", Element: "form", FixedAttr: "method", FixedValue: "post", ImplicitFixed: true, ForwardAttrs: true,
			Import:     "/admin/partials/drawer_shell.html",
			Kind:       engine.SugarPair,
			Block:      "drawerOpen",
			CloseBlock: "drawerClose",
			BindProps:  []string{"action"}, CloseDefaults: defaultWriteAccess,
			Props:      []string{"id", "action", "next", "reload", "close", "target", "swap", "nav", "builder", "dirtyGuard", "className"},
			Aliases:    map[string]string{"class": "className"},
			CloseProps: []string{"saveLabel", "cancelLabel", "allowed"},
			BoolProps:  []string{"allowed", "reload", "dirtyGuard"},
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
			Tag:          "x-filter-field",
			WrapElements: []string{"input", "select", "textarea"},
			Import:       "/admin/partials/filter_controls.html",
			Kind:         engine.SugarPair,
			Block:        "filterFieldOpen",
			CloseBlock:   "filterFieldClose",
			Props:        []string{"id", "label"},
			SharedProps:  []string{"srOnly"},
			BoolProps:    []string{"srOnly"},
			BindProps:    []string{"id"},
			Required:     []string{"id", "label"},
		},
		{
			Tag: "x-checkbox-field", Element: "input", FixedAttr: "type", FixedValue: "checkbox", ForwardAttrs: true,
			Import:    "/admin/partials/form_field.html",
			Kind:      engine.SugarLeaf,
			Block:     "checkboxField",
			Props:     []string{"label", "help", "wide", "dataShowIfField", "dataShowIfValue", "fieldHidden"},
			Required:  []string{"label"},
			BoolProps: []string{"wide", "fieldHidden"},
			InScope:   validateFieldCondition,
		},
		{
			Tag:          "x-field",
			WrapElements: []string{"input", "textarea", "select"},
			WrappedAttrs: []engine.WrappedAttr{
				{Name: "aria-describedby", Value: fieldDescriptionExpr},
				{Name: "aria-invalid", Value: fieldInvalidExpr},
			},
			BindProps:   []string{"id", "required"},
			BoolProps:   []string{"wide", "fieldHidden"},
			InScope:     validateFieldCondition,
			Import:      "/admin/partials/form_field.html",
			Kind:        engine.SugarPair,
			Block:       "fieldOpen",
			CloseBlock:  "fieldClose",
			Props:       []string{"label", "required", "wide", "dataShowIfField", "dataShowIfValue", "fieldHidden"},
			CloseProps:  []string{"help", "error"},
			SharedProps: []string{"id"},
			Required:    []string{"id", "label"},
		},
		// 特殊语义组件：foot 插槽需解包并前置 {{yield modalFoot()}}
		{
			Tag: "x-modal", Element: "dialog",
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
		// ---- 通用微交互控件 (/ui/*.html) ----
		// 特殊语义组件：双态按钮（空正文或 t= 走 holdButton，自定义正文走 holdButtonOpen/Close）
		{
			Tag: "x-hold-btn", Element: "button",
			Import:             "/ui/hold_button.html",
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
			Tag: "x-stepper", Element: "div",
			Import: "/ui/stepper.html",
			Kind:   engine.SugarLeaf,
			Block:  "numberStepper",
			Props:  []string{"name", "id", "value", "min", "max", "step", "className", "inputClass", "placeholder", "ariaLabel", "decLabel", "incLabel", "disabled", "required"},
		},
		{
			Tag: "x-vernier", Element: "input", FixedAttr: "type", FixedValue: "range",
			Import: "/ui/vernier_range.html",
			Kind:   engine.SugarLeaf,
			Block:  "vernierRange",
			Props:  []string{"name", "id", "value", "min", "max", "step", "unit", "className", "ariaLabel", "disabled"},
		},
		{
			Tag: "x-reset-dot", Element: "button", FixedAttr: "type", FixedValue: "button",
			Import:     "/ui/reset_dot.html",
			Kind:       engine.SugarLeaf,
			Block:      "resetDot",
			AllowBodyT: true,
			Props:      []string{"label", "dirty", "className", "ariaLabel"},
		},
		{
			Tag: "x-guarded-switch", Element: "div",
			Import:     "/ui/guarded_switch.html",
			Kind:       engine.SugarLeaf,
			Block:      "guardedSwitch",
			AllowBodyT: true,
			Props:      []string{"name", "id", "label", "checked", "value", "lidLabel", "className", "disabled"},
		},
		{
			Tag: "x-count-ring", Element: "span",
			Import: "/ui/count_ring.html",
			Kind:   engine.SugarLeaf,
			Block:  "countRing",
			Props:  []string{"forId", "max", "className", "ariaLabel"},
		},
		{
			Tag: "x-inline-edit", Element: "span",
			Import: "/ui/inline_edit.html",
			Kind:   engine.SugarLeaf,
			Block:  "inlineEdit",
			Props:  []string{"name", "value", "placeholder", "type", "className", "ariaLabel"},
		},
		{
			Tag: "x-dismiss-chip", Element: "span",
			Import:       "/ui/dismiss_chip.html",
			Kind:         engine.SugarLeaf,
			Block:        "dismissChip",
			AllowBodyT:   true,
			RequireLabel: true,
			Props:        []string{"label", "value", "undoLabel", "removeLabel", "className"},
		},
		{
			Tag: "x-split-btn", Element: "div",
			Import:            "/ui/split_button.html",
			Kind:              engine.SugarPair,
			Block:             "splitButtonOpen",
			CloseBlock:        "splitButtonClose",
			DefaultEmptyLabel: true,
			Props:             []string{"label", "type", "className", "name", "value", "disabled", "toggleLabel"},
		},
		{
			Tag: "x-push-range", Element: "div",
			Import: "/ui/push_range.html",
			Kind:   engine.SugarLeaf,
			Block:  "pushRange",
			Props:  []string{"nameLow", "nameHigh", "min", "max", "step", "gap", "low", "high", "unit", "className"},
		},
		{
			Tag: "x-aspect-lock", Element: "div",
			Import: "/ui/aspect_lock.html",
			Kind:   engine.SugarLeaf,
			Block:  "aspectLock",
			Props:  []string{"nameW", "nameH", "width", "height", "locked", "presets", "className"},
		},
		{
			Tag: "x-token-search", Element: "div",
			Import: "/ui/token_search.html",
			Kind:   engine.SugarLeaf,
			Block:  "tokenSearch",
			Props:  []string{"name", "value", "placeholder", "suggestions", "className"},
		},
		{
			Tag: "x-private-val", Element: "span",
			Import: "/ui/private_value.html",
			Kind:   engine.SugarLeaf,
			Block:  "privateValue",
			Props:  []string{"value", "timeout", "toggleLabel", "className"},
		},
		{
			Tag: "x-budget-gauge", Element: "div",
			Import: "/ui/budget_gauge.html",
			Kind:   engine.SugarLeaf,
			Block:  "budgetGauge",
			Props:  []string{"value", "warn", "danger", "segments", "label", "sub", "className"},
		},
		{
			Tag: "x-spending-donut", Element: "div",
			Import:     "/ui/spending_donut.html",
			Kind:       engine.SugarPair,
			Block:      "spendingDonutOpen",
			CloseBlock: "spendingDonutClose",
			Props:      []string{"title", "total", "className"},
		},
		{
			Tag: "x-dot-bars", Element: "div",
			Import:     "/ui/dot_bars.html",
			Kind:       engine.SugarPair,
			Block:      "dotBarsOpen",
			CloseBlock: "dotBarsClose",
			Props:      []string{"title", "unit", "className"},
		},
		{
			Tag: "x-forecast-band", Element: "div",
			Import: "/ui/forecast_band.html",
			Kind:   engine.SugarLeaf,
			Block:  "forecastBand",
			Props:  []string{"actual", "forecast", "low", "high", "label", "unit", "className"},
		},
		{
			Tag: "x-scan-ring", Element: "div",
			Import: "/ui/scan_ring.html",
			Kind:   engine.SugarLeaf,
			Block:  "scanRing",
			Props:  []string{"progress", "state", "label", "className"},
		},
		// ---- 按需业务区块外壳 ----
		{
			Tag: "x-widget", Element: "div",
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

// 空值是有效的匹配条件，调用方需要显式声明，以免漏写条件值后误匹配。
func validateFieldCondition(_ string, props map[string]string) (string, error) {
	field, hasField := props["dataShowIfField"]
	_, hasValue := props["dataShowIfValue"]
	if hasField != hasValue {
		return "", fmt.Errorf("data-show-if-field 与 data-show-if-value 必须同时声明")
	}
	if hasField {
		if name, err := strconv.Unquote(field); err == nil && strings.TrimSpace(name) == "" {
			return "", fmt.Errorf("data-show-if-field 不能为空")
		}
	}
	return "", nil
}

func fieldDescriptionExpr(props map[string]string, current string) string {
	help, message := props["help"], props["error"]
	if help == "" && message == "" && current == `""` {
		return ""
	}
	if help == "" {
		help = `""`
	}
	if message == "" {
		message = `""`
	}
	return fmt.Sprintf("fieldDescription(%s,%s,%s,%s)", props["id"], help, message, current)
}

func fieldInvalidExpr(props map[string]string, current string) string {
	if message := props["error"]; message != "" {
		return fmt.Sprintf(`(%s != "" ? "true" : %s)`, message, current)
	}
	if current == `""` {
		return ""
	}
	return current
}
