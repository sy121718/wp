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

// newSlotOpenFunc 开启块级具名插槽捕获（供 `<template x-slot="name">...</template>` 编译展开调用）：
// 压入独立缓冲替换底层 Writer，插槽内部字面 HTML 原样保留、动态表达式仍自动走 escapee 转义。
func newSlotOpenFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("slotOpen", 1, 1)
		name := strings.TrimSpace(valueString(a.Get(0)))
		ex := a.runtime.ensureExtra()
		ex.slotStack = append(ex.slotStack, slotCaptureFrame{
			name: name,
			prev: a.runtime.escapeeWriter.Writer,
		})
		a.runtime.escapeeWriter.Writer = &ex.slotStack[len(ex.slotStack)-1].buf
		return reflect.ValueOf("")
	})
}

// newSlotCloseFunc 结束最近一层块级具名插槽捕获，将捕获到的受控 HTML 存入 pendingSlots。
func newSlotCloseFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("slotClose", 0, 0)
		ex := a.runtime.extra
		if ex == nil || len(ex.slotStack) == 0 {
			a.Panicf("slotClose(): unmatched slot capture frame")
		}
		topIdx := len(ex.slotStack) - 1
		frame := ex.slotStack[topIdx]
		content := frame.buf.String()
		ex.slotStack = ex.slotStack[:topIdx]
		if topIdx > 0 {
			// 若外层仍在捕获另一个插槽，恢复到外层帧的当前切片地址（防止 append 扩容导致旧指针失效）。
			a.runtime.escapeeWriter.Writer = &ex.slotStack[topIdx-1].buf
		} else {
			a.runtime.escapeeWriter.Writer = frame.prev
		}
		if frame.name != "" {
			if ex.pendingSlots == nil {
				ex.pendingSlots = make(map[string]string, 4)
			}
			ex.pendingSlots[frame.name] = content
		}
		return reflect.ValueOf("")
	})
}

// FilterOptionView 是 `<select x-select>` / `<select x-multiselect multiple>` / `<select x-segmented>` 归一化后的选项事实。
type FilterOptionView struct {
	Value   string
	Label   string
	Checked bool
}

// newOptMatchFunc 判断单值或切片 current 是否命中 candidate（自动对齐数字与字符串字面量，如 -1 与 "-1"）。
func newOptMatchFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("optMatch", 2, 2)
		if !a.IsSet(0) || !a.IsSet(1) {
			return valueBoolFALSE
		}
		cand := valueString(a.Get(1))
		cur := indirectValue(a.Get(0))
		if !cur.IsValid() {
			return valueBoolFALSE
		}
		switch cur.Kind() {
		case reflect.Slice, reflect.Array:
			for i := 0; i < cur.Len(); i++ {
				if valueString(cur.Index(i)) == cand {
					return valueBoolTRUE
				}
			}
			return valueBoolFALSE
		default:
			if valueString(cur) == cand {
				return valueBoolTRUE
			}
			return valueBoolFALSE
		}
	})
}

// newFilterOptsFunc 将 `[]string`、`[]int64`/`[]uint64` 或任意含 ID/Value + Name/Label 字段的结构体切片
// 归一化为 `[]FilterOptionView`，并对照 selected（单值或切片）标记 Checked。
func newFilterOptsFunc() Func {
	return Func(func(a Arguments) reflect.Value {
		a.RequireNumOfArguments("filterOpts", 1, 2)
		if !a.IsSet(0) {
			return reflect.ValueOf([]FilterOptionView(nil))
		}
		optsVal := indirectValue(a.Get(0))
		if !optsVal.IsValid() || (optsVal.Kind() != reflect.Slice && optsVal.Kind() != reflect.Array) {
			return reflect.ValueOf([]FilterOptionView(nil))
		}
		selectedSet := make(map[string]struct{})
		if a.NumOfArguments() > 1 && a.IsSet(1) {
			sel := indirectValue(a.Get(1))
			if sel.IsValid() {
				switch sel.Kind() {
				case reflect.Slice, reflect.Array:
					for i := 0; i < sel.Len(); i++ {
						selectedSet[valueString(sel.Index(i))] = struct{}{}
					}
				default:
					selectedSet[valueString(sel)] = struct{}{}
				}
			}
		}

		n := optsVal.Len()
		out := make([]FilterOptionView, 0, n)
		for i := 0; i < n; i++ {
			item := indirectValue(optsVal.Index(i))
			if !item.IsValid() {
				continue
			}
			var val, label string
			if item.Kind() == reflect.Struct {
				val = firstStructFieldString(item, "Value", "ID", "Key", "Code")
				label = firstStructFieldString(item, "Label", "Name", "DisplayName", "Nickname", "Title", "Username")
				if label == "" {
					if val != "" {
						label = "#" + val
					}
				}
			} else {
				val = valueString(item)
				label = val
			}
			_, checked := selectedSet[val]
			out = append(out, FilterOptionView{
				Value:   val,
				Label:   label,
				Checked: checked,
			})
		}
		return reflect.ValueOf(out)
	})
}

func firstStructFieldString(v reflect.Value, names ...string) string {
	for _, name := range names {
		f, err := visibleStructField(v, name)
		if err != nil {
			panic(err)
		}
		if f.IsValid() {
			s := strings.TrimSpace(valueString(f))
			if s != "" {
				return s
			}
		}
	}
	return ""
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
			defer a.runtime.releaseScope(a.runtime.scope)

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

// PendingSlot 读取下一个块待认领的插槽文本，不消费插槽，也不回退到外层块。
func (st *Runtime) PendingSlot(name string) string {
	if st.extra == nil {
		return ""
	}
	return st.extra.pendingSlots[name]
}
