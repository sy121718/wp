package form

import (
	_ "embed"
	"fmt"
	"regexp"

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
	FieldRadio    = "radio"
	FieldNumber   = "number"
	FieldDate     = "date"
	FieldTel      = "tel"
	FieldURL      = "url"
	FieldRange    = "range"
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
	FieldRadio:    true,
	FieldNumber:   true,
	FieldDate:     true,
	FieldTel:      true,
	FieldURL:      true,
	FieldRange:    true,
	FieldHidden:   true,
	FieldHeading:  true,
}

// inputTypes 需要渲染 <input> 的类型（heading/textarea/select/checkbox/radio 除外）。
var inputTypes = map[string]string{
	FieldText:   "text",
	FieldEmail:  "email",
	FieldNumber: "number",
	FieldDate:   "date",
	FieldTel:    "tel",
	FieldURL:    "url",
	FieldRange:  "range",
	FieldHidden: "hidden",
}

// FormOption select/radio 的选项：提交值与显示文案分离。
// 旧文档的 options 是纯字符串数组（值=文案），NormalizeLegacy 统一转为该结构。
type FormOption struct {
	Value string `json:"value"`

	Label string `json:"label"`
}

type FormField struct {
	Type string `json:"type"`

	Label string `json:"label"`

	Name string `json:"name"`

	Required bool `json:"required,omitempty"`

	Placeholder string `json:"placeholder,omitempty"`

	Options []FormOption `json:"options,omitempty"`

	// Value 默认值；hidden 字段必须显式给值。
	Value string `json:"value,omitempty"`

	// HTML5 原生校验属性：number/range 用 Min/Max，text 族用 MinLength/MaxLength，Pattern 适用于 text/email/tel/url/password。
	Min string `json:"min,omitempty"`

	Max string `json:"max,omitempty"`

	MinLength int `json:"minLength,omitempty"`

	MaxLength int `json:"maxLength,omitempty"`

	Pattern string `json:"pattern,omitempty"`

	// 条件显示：ShowIfField 的值等于 ShowIfValue 时本字段才显示与提交。
	ShowIfField string `json:"showIfField,omitempty"`

	ShowIfValue string `json:"showIfValue,omitempty"`
}

type Props struct {
	Fields []FormField `json:"fields,omitempty"`

	SubmitLabel string `json:"submitLabel,omitempty" ct:"text,maxlen=50,sec=content,label=提交按钮文字"`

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

		Translatable: []string{"submitLabel", "label", "placeholder", "options"},
	},
}

// validNameField 校验字段 name 合法性；heading 作为分组标题也占用 name 以保持顺序锚点。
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
			return fmt.Errorf("第 %d 个字段类型非法: %q（仅 text/email/textarea/select/checkbox/radio/number/date/tel/url/range/hidden/heading）", i+1, f.Type)
		}
		if f.Label == "" {
			return fmt.Errorf("第 %d 个字段缺少标签", i+1)
		}
		if len([]rune(f.Label)) > maxLabelLen {
			return fmt.Errorf("第 %d 个字段标签过长（上限 %d 字符）", i+1, maxLabelLen)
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
	if f.Type == FieldNumber || f.Type == FieldRange || f.Type == FieldDate {
		if f.Min != "" && f.Max != "" && f.Min > f.Max {
			return fmt.Errorf("第 %d 个字段 min 不能大于 max", i+1)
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
		byName[p.Fields[i].Name] = &p.Fields[i]
	}
	for i := range p.Fields {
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

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	if err := core.ApplyComponentCSS(b, sel, formCSS); err != nil {

		panic(fmt.Sprintf("form 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("form", formTemplate)
}
