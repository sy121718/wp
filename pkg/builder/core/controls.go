package core

import (
	"cmp"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go_wp/pkg/cache"
	json "go_wp/pkg/jsonx"

	"github.com/google/uuid"
)

type ControlKind string

const (
	ControlString  ControlKind = "string"
	ControlBool    ControlKind = "bool"
	ControlInt     ControlKind = "int"
	ControlSlider  ControlKind = "slider"
	ControlSelect  ControlKind = "select"
	ControlRSelect ControlKind = "rselect"
	ControlSafe    ControlKind = "safe"
	ControlText    ControlKind = "text"
	// ControlDateTime 时间点：值是 "2006-01-02 15:04:05" 这类精确时刻，
	// 前端渲染原生 datetime 选择器而不是多行文本框 —— 多行框里多一个空格就整页预览 422。
	ControlDateTime ControlKind = "datetime"

	// ControlWorkflow 节点级条件工作流：结构编辑由检查器的流程面板负责，
	// 后端只保证类型与校验（白名单、上限、目标解析）在对的位置执行。
	ControlWorkflow ControlKind = "workflow"

	ControlRichText ControlKind = "richtext"
	ControlRegex    ControlKind = "regex"
	ControlURL      ControlKind = "url"

	ControlMedia     ControlKind = "media"
	ControlColor     ControlKind = "color"
	ControlDimension ControlKind = "dimension"
	ControlMargin    ControlKind = "margin"
	ControlSpacing   ControlKind = "spacing"
	ControlCorners   ControlKind = "corners"
	ControlClasses   ControlKind = "classes"
	ControlRText     ControlKind = "rtext"
	ControlRSize     ControlKind = "rsize"
	// ControlRAlign 三端对齐：取值固定为 left/center/right，空表示继承。
	// 与 rtext 分开是因为它的取值域是封闭的 —— 检查器要给出三选一，
	// 而不是一个能填任意 CSS 的文本框（填别的值编译期会被静默丢弃）。
	ControlRAlign ControlKind = "ralign"
	// ControlGridPos 九宫格位置：值是「行-列」（top-left / middle-center / bottom-right）。
	// 与 select 分开是因为它要渲染成 3×3 点选格，而不是九项下拉。
	ControlGridPos  ControlKind = "gridpos"
	ControlNumber   ControlKind = "number"
	ControlCSSDecls ControlKind = "cssdecls"

	ControlEntityRef ControlKind = "entityref"
	ControlKV        ControlKind = "kv"

	ControlBindingField ControlKind = "bindingfield"

	ControlCollectionField ControlKind = "collectionfield"

	ControlMultiEntityRef ControlKind = "multientityref"

	ControlRangeList ControlKind = "rangelist"

	// ControlRatio 自定义宽高比：界面上是「宽 : 高」两个正整数输入，
	// 存储仍是同一个字符串键（归一化为 "w / h"），编译期直接当 CSS aspect-ratio 用。
	ControlRatio ControlKind = "ratio"

	// ControlIcon 图标名：取值来自唯一图标源（pkg/view/ui/icons）。
	// 与 select 分开是因为图标上千个，检查器要渲染成带搜索与分类的弹层点选格，
	// 而不是一个列不完的下拉；校验也按图标源判定，组件不再各写一份白名单。
	ControlIcon ControlKind = "icon"

	// ControlArticlePicker 文章选择器：值是逗号分隔的文章 uuid，顺序即展示顺序。
	// 与 multientityref 分开是因为候选集不是「全部文章」——作者要按标题现搜现挑，
	// 库里几千篇时铺一份全量多选列表既拉不动也挑不出来。
	ControlArticlePicker ControlKind = "articlepicker"
	// ControlProductPicker 按选择顺序保存商品 UUID，候选项由检查器按需搜索。
	ControlProductPicker ControlKind = "productpicker"
)

const (
	ctTagName     = "ct"
	ctRegexTagKey = "ctRegex"
)

type ControlOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// ShowIfCondition 是控件条件显示的一条判据：被引用字段的生效值命中 Values 之一才显示。
// 同一个控件声明多组 showif 时按「且」叠加；组内多个取值是「或」。
type ShowIfCondition struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

// ShowIfVisible 判断控件在该组条件下是否显示。
// effective 是「字段 key → 生效值」，调用方必须把未落库的 ct default 折算进去 ——
// 作者从没碰过的字段在 props 里根本没有这个键，直接用原始 props 会一律判为不显示。
func ShowIfVisible(conds []ShowIfCondition, effective map[string]string) bool {
	for _, cond := range conds {
		got, hit := strings.TrimSpace(effective[cond.Key]), false
		for _, want := range cond.Values {
			if want == "*" {
				if got != "" && got != "0" && got != "false" {
					hit = true
					break
				}
				continue
			}
			if got == want {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// ShowIfExpr 把条件列表还原成 ct tag 的写法（同一语法由浏览器侧解析）。
// 组间用「;」连接（且），组内取值用「|」连接（或）。
func ShowIfExpr(conds []ShowIfCondition) string {
	parts := make([]string, 0, len(conds))
	for _, cond := range conds {
		parts = append(parts, cond.Key+":"+strings.Join(cond.Values, "|"))
	}
	return strings.Join(parts, ";")
}

// ratioMaxSide 是自定义宽高比单边的上限。再大的比例没有排版意义，
// 而作者填错一位就会让页面横向溢出。
const ratioMaxSide = 10000

// ratioRe 接受「两个正整数 + 任意非数字分隔符」：历史数据里有 "10 10"、"16:9"、"16 / 9"
// 三种写法，全都必须能读，否则老文档一保存就编译失败。
var ratioRe = regexp.MustCompile("^\\s*([0-9]{1,5})\\s*[^0-9]+\\s*([0-9]{1,5})\\s*$")

// ParseRatio 解析自定义宽高比，返回宽高两个正整数。
func ParseRatio(s string) (w, h int, ok bool) {
	m := ratioRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	w, errW := strconv.Atoi(m[1])
	h, errH := strconv.Atoi(m[2])
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

// FormatRatio 归一化成 CSS aspect-ratio 的写法。
func FormatRatio(w, h int) string {
	return strconv.Itoa(w) + " / " + strconv.Itoa(h)
}

type Control struct {
	Key     string          `json:"key"`
	Kind    ControlKind     `json:"kind"`
	Label   string          `json:"label,omitempty"`
	Default string          `json:"default,omitempty"`
	Min     int             `json:"min,omitempty"`
	Max     int             `json:"max,omitempty"`
	Step    int             `json:"step,omitempty"`
	MaxLen  int             `json:"maxLen,omitempty"`
	Numeric bool            `json:"numeric,omitzero"`
	Unit    string          `json:"unit,omitempty"`
	Options []ControlOption `json:"options,omitempty"`

	// Placeholder 进输入框占位符，Help 显示在字段下方。
	// 渐变、选择器这类「格式自解释」的取值，只给标签是猜不出来的。
	Placeholder string `json:"placeholder,omitempty"`
	Help        string `json:"help,omitempty"`

	Prefixes []string `json:"prefixes,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
	Hidden   bool     `json:"hidden,omitempty"`

	Section string `json:"section,omitempty"`

	// ShowIf 是条件显示判据（ct tag 的 showif= 段落）：全部命中时字段才在检查器出现。
	// 空表示无条件显示 —— 既有组件不受影响。
	ShowIf []ShowIfCondition `json:"showIf,omitempty"`

	goName    string
	keyPrefix string
}

func ParseControls(props any) (controls []Control, err error) {
	controls, err = parseControls(props, "", "")
	if err != nil {
		return nil, err
	}
	resolveShowIfRefs(controls)
	if err = validateShowIfRefs(controls); err != nil {
		return nil, err
	}
	return controls, nil
}

func parseControls(props any, keyPrefix, goPrefix string) (controls []Control, err error) {
	t := reflect.TypeOf(props)

	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("props 必须是结构体或结构体指针")
	}
	for i := range t.NumField() {
		f := t.Field(i)
		tag, ok := f.Tag.Lookup(ctTagName)

		if ok && strings.HasPrefix(strings.TrimSpace(tag), "group") {

			ft := f.Type
			for ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
			}
			if ft.Kind() != reflect.Struct {
				return nil, fmt.Errorf("字段 %s: ct:\"group\" 仅支持结构体或结构体指针", f.Name)
			}
			sub, serr := parseControls(reflect.New(ft).Interface(), keyPrefix+jsonFieldName(f)+".", goPrefix+f.Name+".")
			if serr != nil {
				return nil, serr
			}
			controls = append(controls, sub...)
			continue
		}

		if !ok || strings.TrimSpace(tag) == "" || strings.TrimSpace(tag) == "-" {
			continue
		}
		c, parseErr := parseControlTag(f, tag)
		if parseErr != nil {
			return nil, fmt.Errorf("字段 %s tag 解析失败: %w", f.Name, parseErr)
		}

		if c.Kind == ControlRegex {
			if pat, ok := f.Tag.Lookup(ctRegexTagKey); ok && pat != "" {
				c.Pattern = pat
			} else {
				return nil, fmt.Errorf("字段 %s: regex 控件必须提供 ctRegex tag", f.Name)
			}
		}
		c.Key = keyPrefix + c.Key
		c.goName = goPrefix + c.goName
		c.keyPrefix = keyPrefix
		controls = append(controls, c)
	}
	return controls, nil
}

// resolveShowIfRefs 解析嵌套组内字段的 showif 引用路径：
// 优先按当前组及父组前缀就近匹配同组字段，若不存在则回退匹配顶层字段，
// 让嵌套组既能写同组相对条件（如 source:builtin），也能引用顶层模式开关（如 mode:grid）。
func resolveShowIfRefs(controls []Control) {
	byKey := make(map[string]bool, len(controls))
	for _, c := range controls {
		byKey[c.Key] = true
	}
	for i := range controls {
		prefix := controls[i].keyPrefix
		if prefix == "" {
			continue
		}
		for j := range controls[i].ShowIf {
			rawKey := controls[i].ShowIf[j].Key
			p := prefix
			resolved := ""
			for p != "" {
				if byKey[p+rawKey] {
					resolved = p + rawKey
					break
				}
				trimmed := strings.TrimSuffix(p, ".")
				if idx := strings.LastIndexByte(trimmed, '.'); idx >= 0 {
					p = trimmed[:idx+1]
				} else {
					p = ""
				}
			}
			if resolved != "" {
				controls[i].ShowIf[j].Key = resolved
			} else if byKey[rawKey] {
				controls[i].ShowIf[j].Key = rawKey
			} else {
				controls[i].ShowIf[j].Key = prefix + rawKey
			}
		}
	}
}

// parseShowIf 解析一条条件显示判据：key:v1|v2。
func parseShowIf(expr string) (ShowIfCondition, error) {
	var cond ShowIfCondition
	key, values, ok := strings.Cut(expr, ":")
	cond.Key = strings.TrimSpace(key)
	if !ok || cond.Key == "" {
		return cond, fmt.Errorf("showif 语法是 showif=<字段key>:<值>[|<值>]: %s", expr)
	}
	for _, v := range strings.Split(values, "|") {
		if v = strings.TrimSpace(v); v != "" {
			cond.Values = append(cond.Values, v)
		}
	}
	if len(cond.Values) == 0 {
		return cond, fmt.Errorf("showif 缺少取值: %s", expr)
	}
	return cond, nil
}

// validateShowIfRefs 校验条件显示引用的字段存在、不引用自身，且 select 的取值在选项内。
// 引错 key 或打错取值会让字段永远不出现，是作者最难自查的一类问题 —— 所以解析期直接报错，
// 不能靠「界面上看不见」去发现。
func validateShowIfRefs(controls []Control) error {
	byKey := make(map[string]Control, len(controls))
	for _, c := range controls {
		byKey[c.Key] = c
	}
	for _, c := range controls {
		for _, cond := range c.ShowIf {
			if cond.Key == c.Key {
				return fmt.Errorf("字段 %s: showif 不能引用自身", c.Key)
			}
			ref, ok := byKey[cond.Key]
			if !ok {
				return fmt.Errorf("字段 %s: showif 引用了不存在的字段 %q", c.Key, cond.Key)
			}
			if ref.Kind != ControlSelect {
				continue
			}
			allowed := make(map[string]bool, len(ref.Options))
			for _, opt := range ref.Options {
				allowed[opt.Value] = true
			}
			for _, v := range cond.Values {
				if !allowed[v] {
					return fmt.Errorf("字段 %s: showif 取值 %q 不在字段 %s 的选项内", c.Key, v, cond.Key)
				}
			}
		}
	}
	return nil
}

func jsonFieldName(f reflect.StructField) string {
	if j := strings.Split(f.Tag.Get("json"), ",")[0]; j != "" && j != "-" {
		return j
	}
	return f.Name
}

func fieldByPath(v reflect.Value, path string) (reflect.Value, bool) {
	// 嵌套路径按 '.'（以及方括号/点分下标）拆段；结构体字段、map 键与切片下标
	// 都能解析，重复项切片里的字段校验（如 items.0.title）因此共享同一条路径规则。
	for _, part := range SplitBindingPath(path) {
		for v.Kind() == reflect.Ptr {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		if !v.IsValid() {
			return reflect.Value{}, false
		}
		switch v.Kind() {
		case reflect.Struct:
			v = v.FieldByName(part)
		case reflect.Slice, reflect.Array:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= v.Len() {
				return reflect.Value{}, false
			}
			v = v.Index(idx)
		case reflect.Map:
			if v.Type().Key().Kind() != reflect.String {
				return reflect.Value{}, false
			}
			v = v.MapIndex(reflect.ValueOf(part).Convert(v.Type().Key()))
		default:
			return reflect.Value{}, false
		}
		if !v.IsValid() {
			return reflect.Value{}, false
		}
	}
	return v, true
}

// splitControlTag 按逗号切 ct tag，括号内的逗号不切。
//
// 渐变这类取值天然带逗号（linear-gradient(90deg,#f43f5e,#3b82f6)）：盲切会把
// placeholder=/default= 拆成几段，残段落进默认分支变成假的 select 选项。
func splitControlTag(tag string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(tag); i++ {
		switch tag[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, tag[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, tag[start:])
}

func parseControlTag(f reflect.StructField, tag string) (c Control, err error) {
	parts := splitControlTag(tag)
	if len(parts) == 0 || parts[0] == "" {
		return c, fmt.Errorf("缺少控件类型")
	}
	c.goName = f.Name
	c.Key = f.Name
	if j := strings.Split(f.Tag.Get("json"), ",")[0]; j != "" && j != "-" {
		c.Key = j
	}
	c.Kind = ControlKind(strings.TrimSpace(parts[0]))
	ft := f.Type
	for ft.Kind() == reflect.Ptr {
		ft = ft.Elem()
	}
	switch ft.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		c.Numeric = true
	}
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		switch {
		case part == "":
		case part == "hidden":
			c.Hidden = true
		case strings.HasPrefix(part, "label="):
			c.Label = strings.TrimPrefix(part, "label=")
		case strings.HasPrefix(part, "placeholder="):
			c.Placeholder = strings.TrimPrefix(part, "placeholder=")
		case strings.HasPrefix(part, "help="):
			c.Help = strings.TrimPrefix(part, "help=")
		case strings.HasPrefix(part, "default="):
			c.Default = strings.TrimPrefix(part, "default=")
		case strings.HasPrefix(part, "min="):
			if c.Min, err = strconv.Atoi(strings.TrimPrefix(part, "min=")); err != nil {
				return c, fmt.Errorf("min 非法: %s", part)
			}
		case strings.HasPrefix(part, "max="):
			if c.Max, err = strconv.Atoi(strings.TrimPrefix(part, "max=")); err != nil {
				return c, fmt.Errorf("max 非法: %s", part)
			}
		case strings.HasPrefix(part, "maxlen="):
			if c.MaxLen, err = strconv.Atoi(strings.TrimPrefix(part, "maxlen=")); err != nil {
				return c, fmt.Errorf("maxlen 非法: %s", part)
			}
		case strings.HasPrefix(part, "step="):
			if c.Step, err = strconv.Atoi(strings.TrimPrefix(part, "step=")); err != nil || c.Step < 1 {
				return c, fmt.Errorf("step 非法: %s", part)
			}
		case strings.HasPrefix(part, "unit="):
			c.Unit = strings.TrimPrefix(part, "unit=")
		case strings.HasPrefix(part, "sec="):
			c.Section = strings.TrimPrefix(part, "sec=")
		case strings.HasPrefix(part, "showif="):
			cond, cerr := parseShowIf(strings.TrimPrefix(part, "showif="))
			if cerr != nil {
				return c, cerr
			}
			c.ShowIf = append(c.ShowIf, cond)
		case strings.HasPrefix(part, "prefixes="):

			for _, p := range strings.Split(strings.TrimPrefix(part, "prefixes="), "|") {
				if p = strings.TrimSpace(p); p != "" {
					c.Prefixes = append(c.Prefixes, p)
				}
			}
		default:

			if kv := strings.SplitN(part, "=", 2); len(kv) == 2 {
				c.Options = append(c.Options, ControlOption{Value: kv[0], Label: kv[1]})
			} else {
				c.Options = append(c.Options, ControlOption{Value: part})
			}
		}
	}
	if c.Section == "" {
		c.Section = "content"
	}
	if c.Kind == ControlSelect && len(c.Options) == 0 {
		return c, fmt.Errorf("select 控件必须提供选项")
	}
	if c.Kind == ControlEntityRef && len(c.Options) == 0 {
		return c, fmt.Errorf("entityref 控件必须指定实体类型（如 category）")
	}
	if c.Kind == ControlMultiEntityRef && len(c.Options) == 0 {
		return c, fmt.Errorf("multientityref 控件必须指定实体类型（如 tag）")
	}
	// 选择器按需搜索，拒绝静态选项混入控件声明。
	if c.Kind == ControlArticlePicker || c.Kind == ControlProductPicker {
		if ft.Kind() != reflect.String {
			return c, fmt.Errorf("%s 控件仅适用于字符串字段", c.Kind)
		}
		if len(c.Options) > 0 {
			return c, fmt.Errorf("%s 控件不接受参数（候选项由检查器搜索）", c.Kind)
		}
	}

	if len(c.Prefixes) > 0 && c.Kind != ControlBindingField && c.Kind != ControlCollectionField {
		return c, fmt.Errorf("prefixes 只适用于 bindingfield / collectionfield 控件（当前 %s）", c.Kind)
	}
	return c, nil
}

// 控件声明只依赖 Go 类型。校验器只读私有副本，公开 ParseControls 仍返回独立切片。
// 不保留节点、输入值或校验结果；动态构造的类型同样受容量限制。
var validationSpecs = cache.NewLocalCache(cache.LocalOptions[reflect.Type, []Control]{Capacity: 512, Shards: 8})

func validationControls(props any) ([]Control, error) {
	t := reflect.TypeOf(props)
	if t == nil {
		return nil, fmt.Errorf("props 必须是结构体或结构体指针")
	}
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if controls, ok := validationSpecs.Get(t); ok {
		return controls, nil
	}
	controls, err := ParseControls(props)
	if err == nil {
		validationSpecs.Set(t, controls)
	}
	return controls, err
}

func ValidateSpec(props any, nodeID string) (err error) {
	controls, err := validationControls(props)
	if err != nil {
		return fmt.Errorf("节点 %s: %w", nodeID, err)
	}
	v := reflect.ValueOf(props)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	for _, c := range controls {
		fv, reachable := fieldByPath(v, c.goName)
		if !reachable {

			continue
		}
		if err = validateControlValue(c, fv, nodeID); err != nil {
			return err
		}
	}
	return validateSliceElements(v, nodeID, 0)
}

// validateSliceSecurityControls 只校验切片元素的安全类 tag（URL/媒体/颜色/CSS 声明），
// 文案长度等业务约束仍归各组件自己的校验文案。
func validateSliceSecurityControls(props any, nodeID string) error {
	controls, err := validationControls(props)
	if err != nil {
		return fmt.Errorf("节点 %s: %w", nodeID, err)
	}
	v := reflect.ValueOf(props)
	for v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	for _, c := range controls {
		switch c.Kind {
		case ControlURL, ControlMedia, ControlColor, ControlSafe, ControlCSSDecls:
		default:
			continue
		}
		fv, reachable := fieldByPath(v, c.goName)
		if !reachable {
			continue
		}
		if verr := validateControlValue(c, fv, nodeID); verr != nil {
			return verr
		}
	}
	return nil
}

// validateSliceElements 对结构体里的切片元素递归执行字段 tag 校验。
// 顶层控件表只遍历 Props 自身字段；AlignedRepeater 的 items[] 运行时元素
// （url / color / media 等 ct tag）必须逐元素校验，不能绕过保存与发布门禁。
func validateSliceElements(v reflect.Value, nodeID string, depth int) error {
	if depth > 4 {
		return nil
	}
	for v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		fv := v.Field(i)
		for fv.Kind() == reflect.Ptr {
			if fv.IsNil() {
				break
			}
			fv = fv.Elem()
		}
		if fv.Kind() != reflect.Slice && fv.Kind() != reflect.Array {
			continue
		}
		elemType := fv.Type().Elem()
		for elemType.Kind() == reflect.Ptr {
			elemType = elemType.Elem()
		}
		if elemType.Kind() != reflect.Struct {
			continue
		}
		for j := 0; j < fv.Len(); j++ {
			elem := fv.Index(j)
			var target any
			switch {
			case elem.Kind() == reflect.Ptr:
				if elem.IsNil() {
					continue
				}
				target = elem.Interface()
			case elem.CanAddr():
				target = elem.Addr().Interface()
			default:
				cp := reflect.New(elem.Type())
				cp.Elem().Set(elem)
				target = cp.Interface()
			}
			if err := validateSliceSecurityControls(target, nodeID); err != nil {
				return fmt.Errorf("%s[%d]: %w", jsonFieldName(f), j, err)
			}
			if err := validateSliceElements(elem, nodeID, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateControlValue(c Control, fv reflect.Value, nodeID string) (err error) {
	msg := func(detail string, args ...any) error {
		return fmt.Errorf("节点 %s: 字段 %s %s", nodeID, c.Key, fmt.Sprintf(detail, args...))
	}

	switch fv.Kind() {
	case reflect.String:
		s := fv.String()
		if s == "" {
			return nil
		}
		if c.MaxLen > 0 && utf8.RuneCountInString(s) > c.MaxLen {
			return msg("超长（上限 %d 字符）", c.MaxLen)
		}
		switch c.Kind {
		case ControlSelect:
			found := false
			values := make([]string, 0, len(c.Options))
			for _, opt := range c.Options {
				values = append(values, opt.Value)
				if opt.Value == s {
					found = true
					break
				}
			}
			if !found {
				return msg("值 %q 不在选项内（有效值: %s）", s, strings.Join(values, "/"))
			}
		case ControlMedia:
			if s != strings.TrimSpace(s) || strings.ContainsAny(s, " \t\r\n\"'<>`;") {
				return msg("媒体值非法: %q", s)
			}
			if !IsSafeMediaURL(s) {
				return msg("媒体值含危险协议: %q", s)
			}
		case "boxspacing":

			if !IsSafeCSSValue(s) {
				return msg("值非法: %q", s)
			}
		case ControlCSSDecls:
			if !IsSafeCSSDecls(s) {
				return msg("CSS 声明非法: %q", s)
			}
		case ControlRatio:
			w, h, ok := ParseRatio(s)
			if !ok {
				return msg("自定义比例必须是「宽 / 高」两个正整数: %q", s)
			}
			if w > ratioMaxSide || h > ratioMaxSide {
				return msg("比例单边上限 %d: %q", ratioMaxSide, s)
			}
		case ControlSafe, ControlColor, ControlDimension, ControlMargin:
			if !IsSafeCSSValue(s) {
				return msg("值非法: %q", s)
			}
		case ControlRegex:
			if c.Pattern != "" && !regexp.MustCompile(c.Pattern).MatchString(s) {
				return msg("值不匹配模式: %q", s)
			}
		case ControlURL:
			if !IsSafeURL(s) {
				return msg("链接协议非法: %q", s)
			}
		case ControlEntityRef:
			if _, parseErr := uuid.Parse(s); parseErr != nil {
				return msg("实体 id 非法: %q", s)
			}
		case ControlIcon:
			// 图标名对唯一图标源校验：组件不再各自维护白名单。
			if _, ok := IconSVG(s); !ok {
				return msg("图标不存在: %q", s)
			}
		}
	case reflect.Bool:

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:

		n := fv.Int()
		if n == 0 {
			return nil
		}
		if c.Min != 0 && n < int64(c.Min) {
			return msg("小于下限 %d: %d", c.Min, n)
		}
		if c.Max != 0 && n > int64(c.Max) {
			return msg("超出上限 %d: %d", c.Max, n)
		}
	case reflect.Float32, reflect.Float64:

		f := fv.Float()
		if f == 0 {
			return nil
		}
		if c.Min != 0 && f < float64(c.Min) {
			return msg("小于下限 %d: %v", c.Min, f)
		}
		if c.Max != 0 && f > float64(c.Max) {
			return msg("超出上限 %d: %v", c.Max, f)
		}
	}
	return nil
}

var urlSafeRe = regexp.MustCompile(`^[A-Za-z0-9./:?=&%~#+_@-]{1,500}$`)

func IsSafeURL(s string) bool {
	if !urlSafeRe.MatchString(s) {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "vbscript:") {
		return false
	}
	if strings.HasPrefix(s, "//") {
		return false
	}
	if strings.HasPrefix(s, "#") || strings.HasPrefix(s, "/") {
		return true
	}
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "tel:")
}

var mediaUnsafeRe = regexp.MustCompile(`(?i)(?:\b(?:javascript|vbscript|livescript|data|blob|file|filesystem)\s*:|expression\s*\(|-moz-binding|\bbehavior\s*:)`)

// IsSafeMediaURL 校验媒体地址（ct:"media" 字段与渲染期兜底共用）：
// 拒绝协议相对外链 //、脚本类协议与空白/引号/分号等危险字符。
func IsSafeMediaURL(s string) bool {
	if s == "" || s != strings.TrimSpace(s) || strings.ContainsAny(s, " \t\r\n\"'<>`;") {
		return false
	}
	if strings.HasPrefix(s, "//") || strings.HasPrefix(s, "\\") {
		return false
	}
	if mediaUnsafeRe.MatchString(s) {
		return false
	}
	if i := strings.IndexAny(s, ":/?#"); i >= 0 && s[i] == ':' {
		lower := strings.ToLower(s)
		return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
	}
	return true
}

var sectionOrder = map[string]int{"content": 0, "style": 1, "border": 2, "hover": 3, "motion": 4, "advanced": 5, "logic": 6}

// ControlSchema 是 SchemaJSON 实际发给浏览器的控件条目，不包含内部校验字段。
type ControlSchema struct {
	Key     string          `json:"key"`
	Kind    string          `json:"kind"`
	Label   string          `json:"label,omitempty"`
	Section string          `json:"section,omitempty"`
	Default string          `json:"default,omitempty"`
	Min     int             `json:"min,omitempty"`
	Max     int             `json:"max,omitempty"`
	Step    int             `json:"step,omitempty"`
	MaxLen  int             `json:"maxLen,omitempty"`
	Numeric bool            `json:"numeric,omitzero"`
	Unit    string          `json:"unit,omitempty"`
	Options []ControlOption `json:"options,omitempty"`
	Hidden  bool            `json:"hidden,omitempty"`

	// Placeholder / Help 是输入提示：前者进占位符，后者显示在字段下方。
	Placeholder string `json:"placeholder,omitempty"`
	Help        string `json:"help,omitempty"`

	// ShowIf 透传给浏览器：检查器要按当前节点值决定显隐，不能只靠服务端渲染那一刻的状态。
	ShowIf []ShowIfCondition `json:"showIf,omitempty"`

	// DynamicKind 声明该控件支持的节点级动态绑定类别（text/image/url/gallery），空表示不支持。
	DynamicKind string `json:"dynamicKind,omitempty"`
}

func inferDynamicKind(c Control) string {
	if c.Hidden {
		return ""
	}
	if c.Section != "" && c.Section != "content" {
		return ""
	}
	switch c.Key {
	case "anchorId", "id", "customId", "className", "blockId", "mode", "tag",
		"titleTag", "headingTag", "dataMode", "action", "target", "rel",
		"loading", "fetchPriority", "imageSize", "imageRatio", "currency",
		"collectionSource", "layout", "display", "columns", "effect", "align",
		"objectFit", "objectPosition":
		return ""
	}
	switch c.Kind {
	case ControlMedia:
		return "image"
	case ControlKind("mediaList"):
		return "gallery"
	case ControlKV:
		return "kv"
	case ControlURL:
		return "url"
	case ControlString, ControlText, ControlRichText:
		lower := strings.ToLower(c.Key)
		if c.Key == "value" || lower == "link" || lower == "href" || lower == "url" ||
			strings.HasSuffix(lower, "link") || strings.HasSuffix(lower, "url") {
			return "url"
		}
		return "text"
	default:
		return ""
	}
}

func SchemaJSON(props any) (data []byte, err error) {
	controls, err := ParseControls(props)
	if err != nil {
		return nil, err
	}
	buckets := map[string][]ControlSchema{}
	for _, c := range controls {
		sec := c.Section
		if sec == "" {
			sec = "content"
		}
		item := ControlSchema{
			Key: c.Key, Kind: string(c.Kind), Label: c.Label, Section: sec, Default: c.Default,
			Min: c.Min, Max: c.Max, Step: c.Step, MaxLen: c.MaxLen, Numeric: c.Numeric, Unit: c.Unit, Options: c.Options, Hidden: c.Hidden,
			Placeholder: c.Placeholder, Help: c.Help,
			ShowIf: c.ShowIf, DynamicKind: inferDynamicKind(c),
		}
		buckets[sec] = append(buckets[sec], item)
	}
	var items []ControlSchema
	secs := make([]string, 0, len(buckets))
	for sec := range buckets {
		secs = append(secs, sec)
	}
	rank := func(sec string) int {
		if v, ok := sectionOrder[sec]; ok {
			return v
		}
		return len(sectionOrder) + 1
	}
	slices.SortFunc(secs, func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a, b))
	})
	for _, sec := range secs {
		items = append(items, buckets[sec]...)
	}
	return json.Marshal(items)
}
