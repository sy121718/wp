package engine

import (
	"fmt"
	"html"
	"reflect"
	"strings"
)

// 本文件提供面向纯展示层的四组现代模板辅助能力（不做任何业务计算）：
//   - 多具名插槽：slot / slotRaw / yieldSlot / hasSlot（嵌套与递归隔离）
//   - 动态候选包含：includeFirst（类似 Laravel Blade @includeFirst）
//   - 条件样式拼接：classList（类似 Laravel Blade @class，自动去重）
//   - 迭代尾项判定：isLast（简化面包屑/分隔符判断）

// newSlotFunc 构造 slot()（默认 HTML 转义）或 slotRaw()（透传受信任 HTML）。
//
// 在调用 `{{ yield blockName() content }}` 之前使用，内容写入 pendingSlots，
// 进入目标 block 时自动认领为 activeSlots，不产生直接输出。
func newSlotFunc(raw bool) Func {
	fnName := "slot"
	if raw {
		fnName = "slotRaw"
	}
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments(fnName, 2, 2)
		name := strings.TrimSpace(valueString(a.Get(0)))
		if name == "" {
			return reflect.ValueOf("")
		}
		content := valueString(a.Get(1))
		if !raw {
			content = html.EscapeString(content)
		}
		ex := a.runtime.ensureExtra()
		if ex.pendingSlots == nil {
			ex.pendingSlots = make(map[string]string, 4)
		}
		ex.pendingSlots[name] = content
		return reflect.ValueOf("")
	})
}

// newYieldSlotFunc 在 block 内部输出指定具名插槽内容；支持可选第二参数作为默认兜底文本。
func newYieldSlotFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("yieldSlot", 1, 2)
		name := strings.TrimSpace(valueString(a.Get(0)))
		fallback := ""
		hasFallback := a.NumOfArguments() > 1
		if hasFallback {
			fallback = html.EscapeString(valueString(a.Get(1)))
		}
		return reflect.ValueOf(RendererFunc(func(r *Runtime) {
			if r.extra != nil && r.extra.activeSlots != nil {
				if val, ok := r.extra.activeSlots[name]; ok {
					_, _ = r.Writer.Write([]byte(val))
					return
				}
			}
			if hasFallback && fallback != "" {
				_, _ = r.Writer.Write([]byte(fallback))
			}
		}))
	})
}

// newHasSlotFunc 判断当前 block 是否收到了指定具名插槽。
func newHasSlotFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("hasSlot", 1, 1)
		name := strings.TrimSpace(valueString(a.Get(0)))
		if a.runtime.extra != nil && a.runtime.extra.activeSlots != nil {
			if _, ok := a.runtime.extra.activeSlots[name]; ok {
				return valueBoolTRUE
			}
		}
		return valueBoolFALSE
	})
}

// newIncludeFirstFunc 按候选列表顺序查找第一个存在的模板并渲染，全部不存在时静默返回 false。
//
// 支持两种调用形态：
//   - includeFirst(slice("themes/dark/card.html", "default/card.html"), .Item)
//   - includeFirst("themes/dark/card.html", "default/card.html")
func newIncludeFirstFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("includeFirst", 1, -1)

		var (
			candidates []string
			ctxVal     reflect.Value
			hasCtx     bool
		)
		first := indirectValue(a.Get(0))
		if first.IsValid() && (first.Kind() == reflect.Slice || first.Kind() == reflect.Array) {
			candidates = make([]string, 0, first.Len())
			for i := 0; i < first.Len(); i++ {
				if s := strings.TrimSpace(valueString(first.Index(i))); s != "" {
					candidates = append(candidates, s)
				}
			}
			if a.NumOfArguments() > 1 {
				ctxVal = a.Get(1)
				hasCtx = true
			}
		} else {
			candidates = make([]string, 0, a.NumOfArguments())
			for i := 0; i < a.NumOfArguments(); i++ {
				if s := strings.TrimSpace(valueString(a.Get(i))); s != "" {
					candidates = append(candidates, s)
				}
			}
		}

		for _, name := range candidates {
			t, err := a.runtime.set.GetTemplate(name)
			// 模板存在但本身有语法错：立即暴露，不悄悄跳到下一个候选。
			if t != nil && err != nil {
				panic(fmt.Errorf("includeFirst %s: %w", name, err))
			}
			if err != nil || t == nil {
				continue
			}

			if a.runtime.includeDepth >= 100_000 {
				panic(fmt.Errorf("maximum 'includeFirst' depth (100000) exceeded"))
			}
			a.runtime.includeDepth++
			defer func() { a.runtime.includeDepth-- }()

			a.runtime.newScope()
			defer a.runtime.releaseScope()

			a.runtime.blocks = t.processedBlocks
			for t.extends != nil {
				t = t.extends
			}

			if hasCtx {
				prev := a.runtime.context
				defer func() { a.runtime.context = prev }()
				a.runtime.context = ctxVal
			}

			a.runtime.executeList(t.Root)
			return hiddenTrue
		}
		return hiddenFalse
	})
}

// newClassListFunc 借鉴 Laravel Blade @class，按条件拼接 CSS class 并保序去重。
//
// 支持三种参数写法自由混用：
//   - 无条件类名："btn px-4"
//   - 条件对："btn-primary", .IsPrimary（string 后紧跟 bool 时按 bool 决定是否加入）
//   - 映射：map("is-active", .Active, "is-disabled", .Disabled)
func newClassListFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		n := a.NumOfArguments()
		if n == 0 {
			return reflect.ValueOf("")
		}
		var out []string
		seen := make(map[string]struct{}, n)
		add := func(raw string) {
			for _, cls := range strings.Fields(raw) {
				if _, ok := seen[cls]; ok {
					continue
				}
				seen[cls] = struct{}{}
				out = append(out, cls)
			}
		}

		for i := 0; i < n; i++ {
			cur := indirectValue(a.Get(i))
			if !cur.IsValid() {
				continue
			}
			switch cur.Kind() {
			case reflect.Map:
				// map[string]bool 或 map[string]any：先解包 interface/ptr 再按真值判定。
				iter := cur.MapRange()
				for iter.Next() {
					if isTrue(indirectValue(iter.Value())) {
						add(valueString(iter.Key()))
					}
				}
			default:
				text := valueString(cur)
				// 下一个参数是 bool 时视为条件对 ("cls", cond)。
				if i+1 < n {
					next := indirectValue(a.Get(i + 1))
					if next.IsValid() && next.Kind() == reflect.Bool {
						if next.Bool() {
							add(text)
						}
						i++
						continue
					}
				}
				add(text)
			}
		}
		return reflect.ValueOf(strings.Join(out, " "))
	})
}

// newIsLastFunc 判断下标 index 是否指向集合（slice/array/string）的最后一个元素。
func newIsLastFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("isLast", 2, 2)
		idx := toInt(a.Get(0))
		col := indirectValue(a.Get(1))
		if !col.IsValid() {
			return valueBoolFALSE
		}
		switch col.Kind() {
		case reflect.Slice, reflect.Array, reflect.String:
			length := int64(col.Len())
			if length > 0 && idx == length-1 {
				return valueBoolTRUE
			}
		}
		return valueBoolFALSE
	})
}

func indirectValue(v reflect.Value) reflect.Value {
	for v.IsValid() && (v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	return v
}
