package form

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.form"

const (
	FieldText     = "text"
	FieldEmail    = "email"
	FieldTextarea = "textarea"
	FieldSelect   = "select"
	FieldCheckbox = "checkbox"
	FieldSwitch   = "switch"
	FieldRadio    = "radio"
	FieldNumber   = "number"
	FieldDate     = "date"
	FieldTel      = "tel"
	FieldURL      = "url"
	FieldRange    = "range"
	FieldTags     = "tags"
	FieldHidden   = "hidden"
	FieldHeading  = "heading"
)

const (
	maxFields      = 20
	maxLabelLen    = 100
	maxPlaceholder = 200
	maxOptions     = 20
	maxOptionLen   = 100
	maxPatternLen  = 200
	maxShowIfLen   = 50
)

var fieldNameRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,49}$`)

// fieldTypes 输入控件白名单；heading 是分组标题，不是输入控件，单独走分支。
var fieldTypes = map[string]bool{
	FieldText:     true,
	FieldEmail:    true,
	FieldTextarea: true,
	FieldSelect:   true,
	FieldCheckbox: true,
	FieldSwitch:   true,
	FieldRadio:    true,
	FieldNumber:   true,
	FieldDate:     true,
	FieldTel:      true,
	FieldURL:      true,
	FieldRange:    true,
	FieldTags:     true,
	FieldHidden:   true,
	FieldHeading:  true,
}

// FormOption select/radio 的选项：提交值与显示文案分离。
// 旧文档的 options 是纯字符串数组（值=文案），PreDecodeLegacy 统一转为该结构。
type FormOption struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Value string `json:"value" l10n:"-"`

	Label string `json:"label" l10n:"plain"`
}

type FormField struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Type string `json:"type" l10n:"-"`

	Label string `json:"label" l10n:"plain"`

	Name string `json:"name" l10n:"-"`

	Required bool `json:"required,omitempty"`

	Placeholder string `json:"placeholder,omitempty" l10n:"plain"`

	Options []FormOption `json:"options,omitempty" l10n:"plain"`

	// Value 默认值；hidden 字段必须显式给值。
	Value string `json:"value,omitempty" l10n:"-"`

	// HTML5 原生校验属性：number/range 用 Min/Max，text 族用 MinLength/MaxLength，Pattern 适用于 text/email/tel/url。
	Min string `json:"min,omitempty" l10n:"-"`

	Max string `json:"max,omitempty" l10n:"-"`

	MinLength int `json:"minLength,omitempty"`

	MaxLength int `json:"maxLength,omitempty"`

	Pattern string `json:"pattern,omitempty" l10n:"-"`

	// Width 字段栅格宽度：100=整行（默认），50=半宽两列并排，33=三分之一宽三列并排。
	Width string `json:"width,omitempty" l10n:"-"`

	// Stepper 为 true 时，number 字段渲染为带 +/- 按钮的步进器样式。
	Stepper bool `json:"stepper,omitempty"`

	// RadioStyle 单选组样式：dot=常规圆点（默认），pill=胶囊分段单选。
	RadioStyle string `json:"radioStyle,omitempty" l10n:"-"`

	// 条件显示：ShowIfField 的值等于 ShowIfValue 时本字段才显示与提交。
	ShowIfField string `json:"showIfField,omitempty" l10n:"-"`

	ShowIfValue string `json:"showIfValue,omitempty" l10n:"-"`
}

// WidthClass 返回栅格列宽修饰类；整行默认不加多余类名以保持产物精简。
func (f FormField) WidthClass() string {
	switch f.Width {
	case "50":
		return " sky-form-w-50"
	case "33":
		return " sky-form-w-33"
	default:
		return ""
	}
}

// IsFloatingCapable 判断字段是否支持纯 CSS :placeholder-shown 浮动标签动效。
func (f FormField) IsFloatingCapable() bool {
	switch f.Type {
	case FieldText, FieldEmail, FieldTel, FieldURL, FieldDate, FieldTextarea:
		return true
	case FieldNumber:
		return !f.Stepper
	default:
		return false
	}
}

// FloatingPlaceholder 为浮动标签提供非空占位符（空时退化为单个空格以触发 :placeholder-shown）。
func (f FormField) FloatingPlaceholder() string {
	if f.Placeholder != "" {
		return f.Placeholder
	}
	return " "
}

// EffectivePlaceholder 在隐藏标签模式下将标签名兜底为占位提示，保留可读输入引导。
func (f FormField) EffectivePlaceholder(labelHidden bool) string {
	if f.Placeholder != "" {
		return f.Placeholder
	}
	if labelHidden {
		return f.Label
	}
	return ""
}

// RangeDisplayValue 返回滑块初始回显值。
func (f FormField) RangeDisplayValue() string {
	if f.Value != "" {
		return f.Value
	}
	if f.Min != "" {
		return f.Min
	}
	return "50"
}

type Props struct {
	Fields []FormField `json:"fields,omitempty"`

	SubmitLabel string `json:"submitLabel,omitempty" ct:"text,maxlen=50,sec=content,label=提交按钮文字" l10n:"text"`

	// 布局形态配置
	InlineSubmit bool   `json:"inlineSubmit,omitempty" ct:"bool,sec=layout,label=单行内联订阅模式(输入框与按钮同行)"`
	FieldGap     string `json:"fieldGap,omitempty" ct:"dimension,maxlen=20,sec=style,label=字段间距" l10n:"-"`

	// 标签风格配置
	LabelStyle string `json:"labelStyle,omitempty" ct:"select,=上方常规,top=上方常规,floating=浮动标签,hidden=隐藏标签,sec=style,label=标签风格" l10n:"-"`

	// 输入框外观配置
	InputHeight      string `json:"inputHeight,omitempty" ct:"dimension,maxlen=20,sec=style,label=输入框高度" l10n:"-"`
	InputBg          string `json:"inputBg,omitempty" ct:"color,maxlen=200,sec=style,label=输入框背景色" l10n:"-"`
	InputTextColor   string `json:"inputTextColor,omitempty" ct:"color,maxlen=200,sec=style,label=输入框文字色" l10n:"-"`
	InputBorderColor string `json:"inputBorderColor,omitempty" ct:"color,maxlen=200,sec=style,label=输入框边框色" l10n:"-"`
	InputFocusColor  string `json:"inputFocusColor,omitempty" ct:"color,maxlen=200,sec=style,label=聚焦高亮色" l10n:"-"`
	InputRadius      string `json:"inputRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=输入框圆角" l10n:"-"`

	// 提交按钮外观配置
	BtnBg        string `json:"btnBg,omitempty" ct:"color,maxlen=200,sec=style,label=按钮背景色" l10n:"-"`
	BtnTextColor string `json:"btnTextColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮文字色" l10n:"-"`
	BtnRadius    string `json:"btnRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=按钮圆角" l10n:"-"`
	BtnAlign     string `json:"btnAlign,omitempty" ct:"select,=靠左,left=靠左,center=居中,right=靠右,full=通栏全宽,sec=style,label=按钮对齐" l10n:"-"`

	// 提交归宿是内建访客端点，组件不再声明 action/method（旧键静默忽略）。

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

// PreDecodeLegacy 把旧文档的纯字符串 options 归一为 {value,label} 对象数组。
// 归一发生在 Unmarshal 之前（core.LegacyPreDecoder）：字符串数组与 FormOption 结构
// 类型不兼容，解码后修正来不及 —— Unmarshal 本身就会失败。
func (p *Props) PreDecodeLegacy(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return raw, nil // 顶层形状异常由正式解码报错，这里不重复报。
	}
	fieldsRaw, has := doc["fields"]
	if !has {
		return raw, nil
	}
	var fields []map[string]json.RawMessage
	if err := json.Unmarshal(fieldsRaw, &fields); err != nil {
		return raw, nil // fields 不是对象数组：留给正式解码报错。
	}
	changed := false
	for i, f := range fields {
		optsRaw, has := f["options"]
		if !has {
			continue
		}
		var strs []string
		if err := json.Unmarshal(optsRaw, &strs); err != nil {
			continue // 已是 {value,label} 结构或混合形态，不动。
		}
		converted := make([]FormOption, 0, len(strs))
		for _, s := range strs {
			converted = append(converted, FormOption{Value: s, Label: s})
		}
		b, err := json.Marshal(converted)
		if err != nil {
			return raw, fmt.Errorf("旧 options 归一失败: %w", err)
		}
		fields[i]["options"] = b
		changed = true
	}
	if !changed {
		return raw, nil
	}
	fieldsOut, err := json.Marshal(fields)
	if err != nil {
		return raw, fmt.Errorf("旧字段归一失败: %w", err)
	}
	doc["fields"] = fieldsOut
	out, err := json.Marshal(doc)
	if err != nil {
		return raw, fmt.Errorf("旧字段归一后序列化失败: %w", err)
	}
	return out, nil
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "表单",
		Hint:            "联系/订阅表单，提交进入站点表单记录",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"fields": []any{
				map[string]any{
					"type":      "text",
					"label":     "姓名",
					"name":      "name",
					"required":  true,
					"maxLength": 50,
				},
				map[string]any{
					"type":     "email",
					"label":    "邮箱",
					"name":     "email",
					"required": true,
				},
				map[string]any{
					"type":  "textarea",
					"label": "留言",
					"name":  "message",
				},
			},
			"submitLabel": "提交",
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

// validateExtra 校验字段列表、约束与条件依赖链。
func validateExtra(p *Props, nodeID string) (err error) {
	if len(p.Fields) == 0 {
		return fmt.Errorf("表单至少需要一个字段")
	}
	if len(p.Fields) > maxFields {
		return fmt.Errorf("表单字段数量超出上限 %d", maxFields)
	}
	names := map[string]bool{}
	for i, f := range p.Fields {
		if !fieldTypes[f.Type] {
			return fmt.Errorf("第 %d 个字段类型非法: %q（仅 text/email/textarea/select/checkbox/switch/radio/number/date/tel/url/range/tags/hidden/heading）", i+1, f.Type)
		}
		if f.Label == "" {
			return fmt.Errorf("第 %d 个字段缺少标签", i+1)
		}
		if len([]rune(f.Label)) > maxLabelLen {
			return fmt.Errorf("第 %d 个字段标签过长（上限 %d 字符）", i+1, maxLabelLen)
		}
		if f.Width != "" && f.Width != "100" && f.Width != "50" && f.Width != "33" {
			return fmt.Errorf("第 %d 个字段栅格宽度非法: %q（仅 100/50/33）", i+1, f.Width)
		}
		if f.RadioStyle != "" && f.RadioStyle != "dot" && f.RadioStyle != "pill" {
			return fmt.Errorf("第 %d 个字段单选样式非法: %q（仅 dot/pill）", i+1, f.RadioStyle)
		}
		if f.Type == FieldHeading {
			// heading 是分组标题：不占提交键、不参与白名单，name 可选。
			if len([]rune(f.Placeholder)) > maxPlaceholder {
				return fmt.Errorf("第 %d 个字段占位提示过长（上限 %d 字符）", i+1, maxPlaceholder)
			}
			continue
		}
		if f.Name == "" {
			return fmt.Errorf("第 %d 个字段缺少 name", i+1)
		}
		if !fieldNameRe.MatchString(f.Name) {
			return fmt.Errorf("第 %d 个字段 name 非法: %q（需字母开头，仅字母/数字/下划线，长度 1~50）", i+1, f.Name)
		}
		// 发布定位字段与用户输入同走原生表单编码，不能共享提交键。
		if f.Name == "project" || f.Name == "page_path" {
			return fmt.Errorf("第 %d 个字段 name %q 已用于表单发布信息", i+1, f.Name)
		}
		if names[f.Name] {
			return fmt.Errorf("第 %d 个字段 name 重复: %q", i+1, f.Name)
		}
		names[f.Name] = true
		if len([]rune(f.Placeholder)) > maxPlaceholder {
			return fmt.Errorf("第 %d 个字段占位提示过长（上限 %d 字符）", i+1, maxPlaceholder)
		}
		if err := validateFieldConstraints(i, f); err != nil {
			return err
		}
		if f.Type == FieldSelect || f.Type == FieldRadio {
			if len(f.Options) == 0 {
				return fmt.Errorf("第 %d 个 %s 字段必须提供选项", i+1, f.Type)
			}
			if len(f.Options) > maxOptions {
				return fmt.Errorf("第 %d 个 %s 字段选项数量超出上限 %d", i+1, f.Type, maxOptions)
			}
			for j, opt := range f.Options {
				if opt.Value == "" {
					return fmt.Errorf("第 %d 个字段第 %d 个选项缺少提交值", i+1, j+1)
				}
				if len([]rune(opt.Value)) > maxOptionLen || len([]rune(opt.Label)) > maxOptionLen {
					return fmt.Errorf("第 %d 个字段第 %d 个选项过长（上限 %d 字符）", i+1, j+1, maxOptionLen)
				}
			}
		}
		if f.Type == FieldHidden && f.Value == "" {
			return fmt.Errorf("第 %d 个 hidden 字段必须提供默认值", i+1)
		}
		if f.ShowIfField != "" && !fieldNameRe.MatchString(f.ShowIfField) {
			return fmt.Errorf("第 %d 个字段显示条件字段名非法: %q", i+1, f.ShowIfField)
		}
		if len([]rune(f.ShowIfValue)) > maxShowIfLen {
			return fmt.Errorf("第 %d 个字段显示条件值过长（上限 %d 字符）", i+1, maxShowIfLen)
		}
		if f.ShowIfField == f.Name {
			return fmt.Errorf("第 %d 个字段显示条件不能引用自身", i+1)
		}
	}
	return validateShowIfChain(p)
}

// validateFieldConstraints 校验数值与长度约束的形状：min<=max、minLength<=maxLength、pattern 可编译。
func validateFieldConstraints(i int, f FormField) error {
	if f.Min != "" && f.Max != "" {
		switch f.Type {
		case FieldNumber, FieldRange:
			minVal, errMin := strconv.ParseFloat(strings.TrimSpace(f.Min), 64)
			maxVal, errMax := strconv.ParseFloat(strings.TrimSpace(f.Max), 64)
			if errMin == nil && errMax == nil {
				if minVal > maxVal {
					return fmt.Errorf("第 %d 个字段 min 不能大于 max", i+1)
				}
			} else if f.Min > f.Max {
				return fmt.Errorf("第 %d 个字段 min 不能大于 max", i+1)
			}
		case FieldDate:
			if f.Min > f.Max {
				return fmt.Errorf("第 %d 个字段 min 不能大于 max", i+1)
			}
		}
	}
	if f.MinLength < 0 || f.MaxLength < 0 {
		return fmt.Errorf("第 %d 个字段长度约束不能为负", i+1)
	}
	if f.MinLength > 0 && f.MaxLength > 0 && f.MinLength > f.MaxLength {
		return fmt.Errorf("第 %d 个字段 minLength 不能大于 maxLength", i+1)
	}
	if f.MaxLength > 2000 {
		return fmt.Errorf("第 %d 个字段 maxLength 超出上限 2000", i+1)
	}
	if f.Pattern != "" {
		if len([]rune(f.Pattern)) > maxPatternLen {
			return fmt.Errorf("第 %d 个字段 pattern 过长（上限 %d 字符）", i+1, maxPatternLen)
		}
		if _, err := regexp.Compile(f.Pattern); err != nil {
			return fmt.Errorf("第 %d 个字段 pattern 非法: %w", i+1, err)
		}
	}
	return nil
}

// validateShowIfChain 显示条件不得成环（A 依赖 B、B 又依赖 A）；
// 链式引用（多级依赖）沿字段名追一步即可判环。
func validateShowIfChain(p *Props) error {
	byName := map[string]*FormField{}
	for i := range p.Fields {
		if p.Fields[i].Type != FieldHeading && p.Fields[i].Name != "" {
			byName[p.Fields[i].Name] = &p.Fields[i]
		}
	}
	for i := range p.Fields {
		if p.Fields[i].Type == FieldHeading {
			continue
		}
		seen := map[string]bool{p.Fields[i].Name: true}
		cur := &p.Fields[i]
		for cur.ShowIfField != "" {
			if seen[cur.ShowIfField] {
				return fmt.Errorf("字段 %q 的显示条件成环", p.Fields[i].Name)
			}
			seen[cur.ShowIfField] = true
			next, ok := byName[cur.ShowIfField]
			if !ok {
				return fmt.Errorf("字段 %q 的显示条件引用了不存在的字段 %q", p.Fields[i].Name, cur.ShowIfField)
			}
			cur = next
		}
	}
	return nil
}

//go:embed form.css
var formCSS string

//go:embed form.jet
var formTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	hasGrid := false
	for _, f := range p.Fields {
		if f.Width == "50" || f.Width == "33" {
			hasGrid = true
			break
		}
	}
	btnSelf := ""
	btnWidth := ""
	btnJustify := ""
	switch p.BtnAlign {
	case "center":
		btnSelf = "center"
		btnJustify = "center"
	case "right":
		btnSelf = "flex-end"
		btnJustify = "end"
	case "full":
		btnSelf = "stretch"
		btnWidth = "100%"
		btnJustify = "stretch"
	}

	vars := map[string]string{
		"field_gap":        orDefault(p.FieldGap, "var(--sky-space-7, 16px)"),
		"has_grid":         core.BoolVar(hasGrid && !p.InlineSubmit),
		"inline_submit":    core.BoolVar(p.InlineSubmit),
		"label_floating":   core.BoolVar(p.LabelStyle == "floating"),
		"input_height":     strings.TrimSpace(p.InputHeight),
		"input_bg":         orDefault(p.InputBg, "var(--sky-c-surface, #fff)"),
		"input_text":       orDefault(p.InputTextColor, "var(--sky-c-text, #111827)"),
		"input_border":     orDefault(p.InputBorderColor, "var(--sky-c-border-strong, #d1d5db)"),
		"input_focus":      strings.TrimSpace(p.InputFocusColor),
		"active_color":     orDefault(p.InputFocusColor, "var(--sky-c-primary, #2563eb)"),
		"input_radius":     orDefault(p.InputRadius, "var(--sky-radius-md, 6px)"),
		"btn_bg":           orDefault(p.BtnBg, "var(--sky-btn-bg, var(--sky-c-primary, #2563eb))"),
		"btn_text":         orDefault(p.BtnTextColor, "var(--sky-btn-color, #fff)"),
		"btn_radius":       orDefault(p.BtnRadius, "var(--sky-radius-md, 6px)"),
		"btn_custom_hover": core.BoolVar(strings.TrimSpace(p.BtnBg) != ""),
		"btn_self":         btnSelf,
		"btn_width":        btnWidth,
		"btn_justify":      btnJustify,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, formCSS, vars); err != nil {
		panic(fmt.Sprintf("form 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("form", formTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initFormControls"},
		Feats:  []string{"data-form-stepper", "data-form-tags", "data-form-range"},
		Source: enhanceJS,
	})
}
