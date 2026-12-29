package engine

import (
	"fmt"
	"slices"
	"strings"
)

// SugarKind 描述声明式标签组件的展开形态。
type SugarKind uint8

const (
	// SugarLeaf 表示叶子组件：展开为单个 {{yield Block(...)}}，默认拒绝非空标签体。
	SugarLeaf SugarKind = iota
	// SugarPair 表示容器组件：展开为 {{yield Block(...)}} ... {{yield CloseBlock()}}。
	SugarPair
)

// SugarSlotPlacement 指定具名插槽在展开产物中的落位。
type SugarSlotPlacement uint8

const (
	// SlotBeforeOpen 将插槽捕获动作放在 Open yield 之前（供 Open 块内 hasSlot/yieldSlot 读取）。
	SlotBeforeOpen SugarSlotPlacement = iota
	// SlotAfterOpen 将插槽内容放在 Open yield 之后（OpenSuffix 之前）。
	SlotAfterOpen
	// SlotBeforeClose 将插槽捕获动作放在 Close yield 之前。
	SlotBeforeClose
)

// SugarSlotSpec 描述组件支持的一个具名插槽 <template x-slot="Name">。
type SugarSlotSpec struct {
	Required  bool
	Name      string
	Placement SugarSlotPlacement
}

// WrappedAttr 根据容器参数与原生属性的原值表达式生成可选的属性值表达式。
// 返回空表达式或求值为空串时省略该属性。
type WrappedAttr struct {
	Name  string
	Value func(props map[string]string, current string) string
}

// SugarComponent 定义原生元素增强指令或独立组件标签的展开契约。
//
// 通用引擎只按本结构做属性校验、别名归一化、插槽提取与 import 注入，
// 不包含具体业务/UI 组件名或模板路径。
type SugarComponent struct {
	// BindScope 为配对组件在前置插槽捕获后创建局部变量，开闭块及正文共享该值。
	BindScope func(props map[string]string) (name, expr string)
	// InScope 按最近的局部容器校验、绑定参数并返回可选的求值守卫。
	InScope      func(parent string, props map[string]string) (guard string, err error)
	ForwardAttrs bool
	// Content 将子元素作为 Jet 的 content 传入块。
	Content bool
	// Element 非空时，Tag 只作为此原生元素上的布尔指令，不能再作为独立标签。
	Element string
	// WrapElements 指定保留原生元素的容器指令。仅 BindProps 与元素共用，
	// 其余块参数只传给容器，未声明的属性仍由原生元素处理。
	WrapElements []string
	WrappedAttrs []WrappedAttr
	// FixedAttr 和 FixedValue 声明增强器固定输出的原生属性，例如 method="post"。
	FixedAttr, FixedValue string
	// ImplicitFixed 允许省略固定属性，守卫仍按组件实际输出的值编译。
	ImplicitFixed bool
	// Tag 为组件标签名（必须以 "x-" 开头，同名组件仅可有一个默认形态）。
	Tag string
	// VariantAttr 在同名默认组件之后注册。按固定原生属性值或无值标记选择形态，
	// 默认形态须为原生容器。原生增强形态以 FixedAttr 作为选择属性名并匹配 FixedValue，
	// 容器形态仅消费无值标记。每种选择属性在同名组件内只能声明一次。
	VariantAttr string
	// Import 为展开后自动补齐的模板路径（按加载器路径语义去重）。
	Import string
	// Kind 指定叶子还是配对容器。
	Kind SugarKind
	// Block 为叶子块名或容器 Open 块名。
	Block string
	// CloseBlock 为容器 Close 块名（SugarPair 或 DualMode 必填）。
	CloseBlock string
	// OpenBlock 仅在 DualMode 为 true 时使用（非空正文容器态的 Open 块名）。
	OpenBlock string
	// OpenSuffix 追加在 Open yield（及 SlotAfterOpen 插槽）之后的固定动作串。
	OpenSuffix string
	// Props 为叶子块或 Open 块允许的规范属性名列表（按输出顺序）。
	Props []string
	// CloseProps 为 Close 块允许的规范属性名列表（按输出顺序）。
	CloseProps []string
	// SharedProps 为同时传递给开闭块的属性列表。
	SharedProps []string
	// BindProps 中的动态属性在开块前求值一次，可供结束块派生缺省参数。
	BindProps     []string
	CloseDefaults func(props map[string]string, guardedAttr string)
	// Required 为必填的规范属性名列表（缺失或静态空白字符串字面量均报错）。
	Required []string
	// Aliases 将受支持的属性别名（归一化为 camelCase 后）映射到规范属性名；
	// 别名与规范名同时出现或同一别名重复出现时在编译期报错。
	Aliases map[string]string
	// Defaults 为规范属性未传入时的默认 Jet 表达式。
	Defaults map[string]string
	// Forbidden 列出已禁用属性及其编译期报错提示。
	Forbidden map[string]string
	// ForbiddenBodyAttrs 禁止在组件正文直属作用范围内手写指定原生属性（含动态分支）。
	// 遇到同名宿主元素（Element）或 BodyBoundaryAttr 边界容器时停止检查其内部子树。
	ForbiddenBodyAttrs map[string]string
	// BodyBoundaryAttrs 声明在正文中开启独立作用域边界的属性名列表（例如 data-write-host、data-widget）。
	BodyBoundaryAttrs []string
	// Slots 为允许的具名插槽声明列表。
	Slots []SugarSlotSpec
	// AllowBodyT 允许叶子组件用 t="key" 将正文取词写入 label。
	AllowBodyT bool
	// RequireLabel 为 true 时要求 label 通过 label / :label / t:label / t=... 之一提供。
	RequireLabel bool
	// IntProps 列出需将静态十进制字符串字面量转成整数字面量的属性（如 lines="4" -> lines=4）。
	IntProps  []string
	BoolProps []string
	// AutoIDPrefix 非空时，若未传入 id 属性，则自动补 id="<AutoIDPrefix>" + name。
	AutoIDPrefix string
	// OptionKind 绑定筛选选项。links 绑定 <a>，其余绑定 <option> 并可通过 :options 生成选项。
	OptionKind string
	// OptionNilEmpty 当 OptionKind == "multiselect" 时空选中态用 nil，其余用 ""。
	OptionNilEmpty bool
	// OptionChildAfter 为 true 时先展开子 <option> 再展开 :options（如 select x-select）。
	OptionChildAfter bool
	// OptionProps 列出 OptionKind 组件允许的额外属性（如 name / value / options）。
	OptionProps []string
	// DualMode 为 true 时：自闭合/空白正文/带 t= 走 Block（叶子），否则走 OpenBlock + 正文 + CloseBlock。
	DualMode bool
	// LeafOnlyProps 只能在空白正文或正文取词时设置，防止容器态吞掉简写参数。
	LeafOnlyProps []string
	// RequireLabelIfLeaf 为 true 时，DualMode 处于叶子态必须提供 label（含 t:label 或标签体 t=）。
	RequireLabelIfLeaf bool
	// DefaultEmptyLabel 为 true 时，DualMode 或 SugarPair 未传 label 时默认补 ""。
	DefaultEmptyLabel bool
}

// SugarRegistry 是不可变的组件定义表，构造后并发安全、可被多个 Set 共享。
type SugarRegistry struct {
	defaults   []attributeDefaults
	directives map[string]ElementDirective
	byTag      map[string]*compiledSugarComponent
}

type compiledSugarComponent struct {
	variants   map[string]*compiledSugarComponent
	bindProps  []string
	spec       SugarComponent
	allowed    map[string]struct{}
	aliasMap   map[string]string // camelCase alias -> canonical prop
	slotMap    map[string]SugarSlotSpec
	slotOrder  []string
	intPropSet map[string]struct{}
	closeProps map[string]struct{}
	openProps  map[string]struct{}
	required   []string
}

// NewSugarRegistry 校验组件定义并构造不可变注册表。
// 重复形态、空字段、非法插槽或别名目标不在允许列表内均直接返回错误。
func NewSugarRegistry(defs []SugarComponent, directives ...ElementDirective) (*SugarRegistry, error) {
	byTag := make(map[string]*compiledSugarComponent, len(defs))
	for i := range defs {
		d := defs[i]
		if builtInDirective(d.Tag) {
			return nil, fmt.Errorf("组件 %s 与内置指令重名", d.Tag)
		}
		if !strings.HasPrefix(d.Tag, "x-") || len(d.Tag) <= 2 || strings.HasPrefix(d.Tag, "x-slot:") {
			return nil, fmt.Errorf("sugar: 第 %d 项标签名 %q 非法（必须以 x- 开头且不能为 x-slot:*）", i, d.Tag)
		}
		if len(d.WrapElements) > 0 && (d.Kind != SugarPair || d.Element != "" || d.ForwardAttrs || d.DualMode || d.OptionKind != "" || len(d.Slots) > 0) {
			return nil, fmt.Errorf("无效的原生容器声明 %s", d.Tag)
		}
		if d.AllowBodyT && d.Kind != SugarLeaf {
			return nil, fmt.Errorf("组件 %s 的正文取词仅适用于叶子组件", d.Tag)
		}
		if d.Content && (d.ForwardAttrs || d.Kind != SugarLeaf || d.DualMode) {
			return nil, fmt.Errorf("组件 %s 的正文插槽有冲突", d.Tag)
		}
		if (d.ImplicitFixed && d.FixedAttr == "") || (d.FixedAttr == "") != (d.FixedValue == "") || (d.Element == "" && d.FixedAttr != "") || (htmlVoidElements[d.Element] && d.Kind == SugarPair) {
			return nil, fmt.Errorf("无效的原生增强声明 %s", d.Tag)
		}
		base := byTag[d.Tag]
		if d.VariantAttr != "" {
			if base == nil || len(base.spec.WrapElements) == 0 {
				return nil, fmt.Errorf("组件 %s 必须先注册默认原生容器", d.Tag)
			}
			if d.VariantAttr != strings.ToLower(d.VariantAttr) || strings.ContainsAny(d.VariantAttr, " :\t\n") ||
				(len(d.WrapElements) == 0 && d.FixedAttr != d.VariantAttr) || d.ImplicitFixed {
				return nil, fmt.Errorf("组件 %s 的形态选择属性 %q 无效", d.Tag, d.VariantAttr)
			}
			if base.variants[d.VariantAttr] != nil {
				return nil, fmt.Errorf("组件 %s 重复注册形态选择属性 %q", d.Tag, d.VariantAttr)
			}
		} else if base != nil {
			return nil, fmt.Errorf("sugar: 重复注册组件标签 <%s>", d.Tag)
		}
		if strings.TrimSpace(d.Import) == "" {
			return nil, fmt.Errorf("sugar: 组件 <%s> 缺少 Import 路径", d.Tag)
		}
		if strings.TrimSpace(d.Block) == "" {
			return nil, fmt.Errorf("sugar: 组件 <%s> 缺少 Block 名称", d.Tag)
		}
		if d.Kind == SugarPair && strings.TrimSpace(d.CloseBlock) == "" {
			return nil, fmt.Errorf("sugar: 容器组件 <%s> 缺少 CloseBlock 名称", d.Tag)
		}
		if d.DualMode && (strings.TrimSpace(d.OpenBlock) == "" || strings.TrimSpace(d.CloseBlock) == "") {
			return nil, fmt.Errorf("sugar: 双态组件 <%s> 必须同时提供 OpenBlock 与 CloseBlock", d.Tag)
		}
		if d.OptionKind != "" && d.OptionKind != "segmented" && d.OptionKind != "multiselect" && d.OptionKind != "select" && d.OptionKind != "links" {
			return nil, fmt.Errorf("sugar: 组件 <%s> 的 OptionKind %q 不受支持", d.Tag, d.OptionKind)
		}

		cc := &compiledSugarComponent{
			spec:       cloneSugarComponent(d),
			allowed:    make(map[string]struct{}, len(d.Props)+len(d.CloseProps)+len(d.OptionProps)),
			aliasMap:   make(map[string]string, len(d.Aliases)),
			slotMap:    make(map[string]SugarSlotSpec, len(d.Slots)),
			slotOrder:  make([]string, 0, len(d.Slots)),
			intPropSet: make(map[string]struct{}, len(d.IntProps)),
			closeProps: make(map[string]struct{}, len(d.CloseProps)),
			openProps:  make(map[string]struct{}, len(d.Props)),
			required:   append([]string(nil), d.Required...),
		}

		for _, p := range d.Props {
			if p == "" {
				return nil, fmt.Errorf("sugar: 组件 <%s> Props 包含空名称", d.Tag)
			}
			if _, dup := cc.openProps[p]; dup {
				return nil, fmt.Errorf("sugar: 组件 <%s> Props 重复定义属性 %q", d.Tag, p)
			}
			cc.openProps[p] = struct{}{}
			cc.allowed[p] = struct{}{}
		}
		for _, p := range d.CloseProps {
			if p == "" {
				return nil, fmt.Errorf("sugar: 组件 <%s> CloseProps 包含空名称", d.Tag)
			}
			if _, dup := cc.closeProps[p]; dup {
				return nil, fmt.Errorf("sugar: 组件 <%s> CloseProps 重复定义属性 %q", d.Tag, p)
			}
			if _, dup := cc.openProps[p]; dup {
				return nil, fmt.Errorf("sugar: 组件 <%s> 属性 %q 同时出现在 Props 与 CloseProps 中", d.Tag, p)
			}
			cc.closeProps[p] = struct{}{}
			cc.allowed[p] = struct{}{}
		}
		for _, p := range d.SharedProps {
			if p == "" {
				return nil, fmt.Errorf("sugar: 组件 <%s> SharedProps 包含空名称", d.Tag)
			}
			cc.openProps[p] = struct{}{}
			cc.closeProps[p] = struct{}{}
			cc.allowed[p] = struct{}{}
		}
		for _, a := range d.WrappedAttrs {
			key := kebabToCamel(a.Name)
			if _, conflict := cc.allowed[key]; conflict || len(d.WrapElements) == 0 || a.Value == nil || !forwardedName.MatchString(a.Name) {
				return nil, fmt.Errorf("组件 %s 的容器属性 %q 无效或重复", d.Tag, a.Name)
			}
			cc.allowed[key] = struct{}{}
		}
		for _, p := range d.OptionProps {
			if p == "" {
				return nil, fmt.Errorf("sugar: 组件 <%s> OptionProps 包含空名称", d.Tag)
			}
			cc.allowed[p] = struct{}{}
		}
		for alias, target := range d.Aliases {
			normAlias := kebabToCamel(alias)
			if normAlias == "" || target == "" {
				return nil, fmt.Errorf("sugar: 组件 <%s> 存在空别名映射 %q -> %q", d.Tag, alias, target)
			}
			if normAlias == target {
				return nil, fmt.Errorf("sugar: 组件 <%s> 别名 %q 与规范属性同名", d.Tag, alias)
			}
			if _, ok := cc.allowed[target]; !ok {
				return nil, fmt.Errorf("sugar: 组件 <%s> 别名 %q 指向未声明属性 %q", d.Tag, alias, target)
			}
			if _, exists := cc.allowed[normAlias]; exists {
				return nil, fmt.Errorf("sugar: 组件 <%s> 别名 %q 与已有属性冲突", d.Tag, alias)
			}
			if _, dup := cc.aliasMap[normAlias]; dup {
				return nil, fmt.Errorf("sugar: 组件 <%s> 别名 %q 重复", d.Tag, alias)
			}
			cc.aliasMap[normAlias] = target
		}
		for _, p := range d.IntProps {
			if _, ok := cc.allowed[p]; !ok {
				return nil, fmt.Errorf("sugar: 组件 <%s> IntProps 包含未声明属性 %q", d.Tag, p)
			}
			cc.intPropSet[p] = struct{}{}
		}
		for _, key := range d.LeafOnlyProps {
			if _, ok := cc.openProps[key]; !ok || !d.DualMode {
				return nil, fmt.Errorf("组件 %s 的叶子专用属性 %s 未声明或组件非双态", d.Tag, key)
			}
		}
		for _, req := range d.Required {
			if _, ok := cc.allowed[req]; !ok {
				return nil, fmt.Errorf("sugar: 组件 <%s> Required 包含未声明属性 %q", d.Tag, req)
			}
		}
		for defKey := range d.Defaults {
			if _, ok := cc.allowed[defKey]; !ok {
				return nil, fmt.Errorf("sugar: 组件 <%s> Defaults 包含未声明属性 %q", d.Tag, defKey)
			}
		}
		for _, sl := range d.Slots {
			if strings.TrimSpace(sl.Name) == "" {
				return nil, fmt.Errorf("sugar: 组件 <%s> 存在空插槽名", d.Tag)
			}
			if _, dup := cc.slotMap[sl.Name]; dup {
				return nil, fmt.Errorf("sugar: 组件 <%s> 插槽 %q 重复定义", d.Tag, sl.Name)
			}
			cc.slotMap[sl.Name] = sl
			cc.slotOrder = append(cc.slotOrder, sl.Name)
		}
		cc.bindProps = append([]string(nil), d.SharedProps...)
		// 父级参数在子项循环外绑定，避免重复求值或受子项局部变量遮蔽。
		for _, key := range d.OptionProps {
			if key != "options" {
				cc.bindProps = append(cc.bindProps, key)
			}
		}
		for _, key := range d.BindProps {
			if _, ok := cc.openProps[key]; !ok {
				return nil, fmt.Errorf("%s 绑定的属性 %s 未声明", d.Tag, key)
			}
			if !slices.Contains(cc.bindProps, key) {
				cc.bindProps = append(cc.bindProps, key)
			}
		}
		if len(d.WrappedAttrs) != 0 {
			// 闭块与元素可能共用动态值，避免重复执行表达式。
			cc.bindProps = append(cc.bindProps, d.CloseProps...)
		}
		if base == nil {
			byTag[d.Tag] = cc
		} else {
			if base.variants == nil {
				base.variants = make(map[string]*compiledSugarComponent)
			}
			base.variants[d.VariantAttr] = cc
		}
	}
	ds, err := compileDirectives(directives)
	if err != nil {
		return nil, err
	}
	for _, d := range directives {
		if byTag[d.Name] != nil {
			return nil, fmt.Errorf("组件 %s 与扩展指令重名", d.Name)
		}
	}
	return &SugarRegistry{byTag: byTag, directives: ds}, nil
}

// Lookup 返回指定标签默认形态的组件定义。
func (r *SugarRegistry) Lookup(tag string) (SugarComponent, bool) {
	if r == nil {
		return SugarComponent{}, false
	}
	c, ok := r.byTag[tag]
	if !ok {
		return SugarComponent{}, false
	}
	return cloneSugarComponent(c.spec), true
}

func (r *SugarRegistry) lookupCompiled(tag string) (*compiledSugarComponent, bool) {
	if r == nil {
		return nil, false
	}
	c, ok := r.byTag[tag]
	return c, ok
}

// Tags 返回按字典序排列的已注册组件标签名列表。
func (r *SugarRegistry) Tags() []string {
	if r == nil || len(r.byTag) == 0 {
		return nil
	}
	out := make([]string, 0, len(r.byTag))
	for tag := range r.byTag {
		out = append(out, tag)
	}
	sortStrings(out)
	return out
}

func sortStrings(ss []string) {
	for i := 1; i < len(ss); i++ {
		cur := ss[i]
		j := i - 1
		for j >= 0 && ss[j] > cur {
			ss[j+1] = ss[j]
			j--
		}
		ss[j+1] = cur
	}
}

func cloneSugarComponent(d SugarComponent) SugarComponent {
	d.WrapElements = append([]string(nil), d.WrapElements...)
	d.WrappedAttrs = append([]WrappedAttr(nil), d.WrappedAttrs...)
	d.Props = append([]string(nil), d.Props...)
	d.LeafOnlyProps = append([]string(nil), d.LeafOnlyProps...)
	d.CloseProps = append([]string(nil), d.CloseProps...)
	d.BindProps = append([]string(nil), d.BindProps...)
	d.SharedProps = append([]string(nil), d.SharedProps...)
	d.Required = append([]string(nil), d.Required...)
	d.BoolProps = append([]string(nil), d.BoolProps...)
	d.IntProps = append([]string(nil), d.IntProps...)
	d.OptionProps = append([]string(nil), d.OptionProps...)
	d.Slots = append([]SugarSlotSpec(nil), d.Slots...)
	if d.Aliases != nil {
		cp := make(map[string]string, len(d.Aliases))
		for k, v := range d.Aliases {
			cp[k] = v
		}
		d.Aliases = cp
	}
	if d.Defaults != nil {
		cp := make(map[string]string, len(d.Defaults))
		for k, v := range d.Defaults {
			cp[k] = v
		}
		d.Defaults = cp
	}
	if d.Forbidden != nil {
		cp := make(map[string]string, len(d.Forbidden))
		for k, v := range d.Forbidden {
			cp[k] = v
		}
		d.Forbidden = cp
	}
	return d
}

type attributeDefaults struct {
	element, marker string
	attrs           []parsedAttr
}

// WithAttributeDefaults 为带静态标记的原生元素声明一组默认属性，返回独立注册表。
// 一旦模板自行指定组内任一属性，就由模板完整声明，避免改变显式配置的语义。
func (r *SugarRegistry) WithAttributeDefaults(element, marker string, defaults ...[2]string) *SugarRegistry {
	rule := attributeDefaults{element: element, marker: marker}
	for _, pair := range defaults {
		name, value := pair[0], pair[1]
		if !forwardedName.MatchString(name) || strings.ContainsAny(value, `"'<>&{}`) {
			panic("无效的原生默认属性 " + name)
		}
		rule.attrs = append(rule.attrs, parsedAttr{rawName: name, rawValue: value, hasValue: true, quote: '"', rawText: " " + name + `="` + value + `"`})
	}
	copyReg := *r
	copyReg.defaults = append(slices.Clone(r.defaults), rule)
	return &copyReg
}

func (p *sugarParser) applyDefaults(rule attributeDefaults, attrs []parsedAttr) ([]parsedAttr, error) {
	marker := slices.IndexFunc(attrs, func(a parsedAttr) bool { return strings.EqualFold(a.rawName, rule.marker) })
	if marker < 0 {
		return attrs, nil
	}
	missing, provided := "", ""
	for _, field := range rule.attrs {
		i := slices.IndexFunc(attrs, func(a parsedAttr) bool {
			name := strings.TrimPrefix(strings.TrimPrefix(a.rawName, "t:"), ":")
			return strings.EqualFold(name, field.rawName)
		})
		if i < 0 {
			missing = field.rawName
			continue
		}
		provided = field.rawName
		if !attrs[i].hasValue || strings.TrimSpace(attrs[i].rawValue) == "" {
			return nil, p.lineErr(attrs[i].line, "<%s> 的 %s 不能为空", rule.element, field.rawName)
		}
	}
	if missing == "" {
		return attrs, nil
	}
	if provided != "" {
		return nil, p.lineErr(attrs[marker].line, "<%s> 指定 %s 时还需声明 %s", rule.element, provided, missing)
	}
	return append(attrs, rule.attrs...), nil
}
