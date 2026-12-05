package engine

import (
	"fmt"
	"html"
	"reflect"
	"strings"
)

// 本文件补齐模板侧常用的三个声明式能力：once（只渲染一次）、
// push/stack（具名片段收集）与 attrs（属性透传包）。
//
// 它们都注册为默认全局函数，所以在任何 Set 里直接可用；返回 Renderer
// 的实现直接把内容写进 writer，避免被 HTML 转义吃掉。

// once 返回 true 只在本次执行中第一次调用该键时成立。
// 用于「同一个片段在一页里只出现一次」的场景（脚本块、隐藏模板）。
func newOnceFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("once", 1, 1)
		key := fmt.Sprint(a.Get(0).Interface())
		ex := a.runtime.ensureExtra()
		if ex.onceSeen == nil {
			ex.onceSeen = make(map[string]struct{}, 4)
		}
		if _, seen := ex.onceSeen[key]; seen {
			return valueBoolFALSE
		}
		ex.onceSeen[key] = struct{}{}
		return valueBoolTRUE
	})
}

// push 把一段内容追加到具名栈上，返回空串（不产生输出）。
func newPushFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("push", 1, 2)
		name := fmt.Sprint(a.Get(0).Interface())
		value := ""
		if a.NumOfArguments() > 1 {
			value = valueString(a.Get(1))
		}
		ex := a.runtime.ensureExtra()
		if ex.stacks == nil {
			ex.stacks = make(map[string][]string, 4)
		}
		ex.stacks[name] = append(ex.stacks[name], value)
		return reflect.ValueOf("")
	})
}

// stack 输出具名栈上累积的全部内容（按 push 顺序直接拼接，不插入分隔符）。
func newStackFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("stack", 1, 1)
		name := fmt.Sprint(a.Get(0).Interface())
		return reflect.ValueOf(RendererFunc(func(r *Runtime) {
			if r.extra == nil {
				return
			}
			for _, part := range r.extra.stacks[name] {
				_, _ = r.Writer.Write([]byte(part))
			}
		}))
	})
}

// Attrs 是属性透传包：把若干 `key=value` 或 map 合并成一段可直接写进标签的属性串。
//
// 规则：
//   - class 特殊处理，多个来源按空格合并（去重后保持出现顺序）；
//   - 同名其他属性后者覆盖前者；
//   - 属性名必须是 [A-Za-z][A-Za-z0-9_-]*，值一律 HTML 转义。
type Attrs struct {
	order []string
	vals  map[string]string
}

// compile-time check：Attrs 通过 Renderer 直接写入，避免被二次转义。
var _ Renderer = (*Attrs)(nil)

// NewAttrs 合并属性来源。每个来源可以是 map[string]any、map[string]string
// 或 `key=value` 形式的字符串。
func NewAttrs(sources ...any) *Attrs {
	a := &Attrs{vals: map[string]string{}}
	for _, src := range sources {
		a.merge(src)
	}
	return a
}

// Render 把属性串写进 writer（前导一个空格）。
func (a *Attrs) Render(r *Runtime) {
	_, _ = r.Writer.Write([]byte(a.String()))
}

// String 返回 ` key="value"` 形式的属性串；没有属性时返回空串。
func (a *Attrs) String() string {
	if a == nil || len(a.order) == 0 {
		return ""
	}
	var b strings.Builder
	for _, k := range a.order {
		b.WriteByte(' ')
		b.WriteString(k)
		b.WriteString(`="`)
		b.WriteString(html.EscapeString(a.vals[k]))
		b.WriteString(`"`)
	}
	return b.String()
}

func (a *Attrs) merge(src any) {
	switch v := src.(type) {
	case nil:
		return
	case string:
		key, val, ok := strings.Cut(v, "=")
		if !ok {
			return
		}
		a.set(strings.TrimSpace(key), val)
	case map[string]any:
		for k, val := range v {
			a.set(k, fmt.Sprint(val))
		}
	case map[string]string:
		for k, val := range v {
			a.set(k, val)
		}
	default:
		// 反射兜底：任意 map[string]T。
		rv := reflect.ValueOf(src)
		if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
			iter := rv.MapRange()
			for iter.Next() {
				a.set(iter.Key().String(), fmt.Sprint(iter.Value().Interface()))
			}
		}
	}
}

func (a *Attrs) set(key, val string) {
	key = strings.TrimSpace(key)
	if key == "" || !validAttrName(key) {
		return
	}
	if key == "class" {
		existing := strings.Fields(a.vals[key])
		seen := make(map[string]struct{}, len(existing))
		for _, c := range existing {
			seen[c] = struct{}{}
		}
		for _, c := range strings.Fields(val) {
			if _, ok := seen[c]; ok {
				continue
			}
			seen[c] = struct{}{}
			existing = append(existing, c)
		}
		val = strings.Join(existing, " ")
	}
	if _, ok := a.vals[key]; !ok {
		a.order = append(a.order, key)
	}
	a.vals[key] = val
}

// validAttrName 限制属性名，避免模板里拼出 `onclick=` 之外的任意注入面
// （事件属性本身仍可由模板显式书写，这里只约束「透传」通道）。
func validAttrName(name string) bool {
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '-' || r == '_'):
		default:
			return false
		}
	}
	return true
}

// newAttrsFunc 是模板侧入口：{{ attrs("class=card", "id=main", m) }}
func newAttrsFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("attrs", 0, -1)
		sources := make([]any, 0, a.NumOfArguments())
		for i := 0; i < a.NumOfArguments(); i++ {
			v := a.Get(i)
			if !v.IsValid() {
				continue
			}
			sources = append(sources, v.Interface())
		}
		return reflect.ValueOf(NewAttrs(sources...))
	})
}

// valueString 把模板值转成字符串，nil 与无效值给空串。
func valueString(v reflect.Value) string {
	if !v.IsValid() {
		return ""
	}
	if v.Kind() == reflect.Interface && v.IsNil() {
		return ""
	}
	return fmt.Sprint(v.Interface())
}
