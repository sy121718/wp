package core

import (
	"fmt"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/l10n"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"
)

type TranslatableProvider interface {
	Translatable() []string
}

var translatableFieldRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func ValidateTranslatable(spec any, fields []string) (err error) {
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		if !translatableFieldRe.MatchString(f) {
			return fmt.Errorf("字段名 %q 非法（仅允许字母/数字/下划线，不含 . 与 [ ]）", f)
		}
		if seen[f] {
			return fmt.Errorf("字段名 %q 重复声明", f)
		}
		seen[f] = true
	}
	if spec == nil || len(fields) == 0 {
		return nil
	}
	names := jsonFieldNames(spec)
	for _, f := range fields {
		if !names[f] {
			return fmt.Errorf("字段 %q 不在组件 Props 中（白名单拼错即拒绝，docs/06-D §7.5 规则 2）", f)
		}
	}
	return nil
}

func ContentContextFor(entityType, field string) string {
	return source.ContentContextFor(entityType, field)
}

// TranslatableOf 从 Props 的 l10n 标签派生出可译字段（json 名），是唯一元数据来源。
func TranslatableOf(props any) []string {
	t := reflect.TypeOf(props)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	translatableTagCacheMu.RLock()
	cached, hit := translatableTagCache[t]
	translatableTagCacheMu.RUnlock()
	if hit {
		return append([]string(nil), cached...)
	}
	out := make([]string, 0, 8)
	seen := map[reflect.Type]bool{}
	names := map[string]bool{}
	var walk func(rt reflect.Type) bool
	walk = func(rt reflect.Type) bool {
		for rt != nil && (rt.Kind() == reflect.Pointer || rt.Kind() == reflect.Slice || rt.Kind() == reflect.Array) {
			rt = rt.Elem()
		}
		if rt == nil || rt.Kind() != reflect.Struct || seen[rt] {
			return false
		}
		seen[rt] = true
		found := false
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if !f.IsExported() {
				continue
			}
			// 纯文本列表（[]string 或 [][]string）：标注非 "-" 即表示整列内容可译。
			if f.Type.Kind() == reflect.Slice && isStringList(f.Type.Elem()) {
				raw, has := f.Tag.Lookup(l10n.TagName)
				if !has {
					continue
				}
				spec, err := l10n.ParseTag(raw)
				if err != nil || !spec.Declared() {
					continue
				}
				name := jsonNameOf(f)
				found = true
				if name != "" && !names[name] {
					names[name] = true
					out = append(out, name)
				}
				continue
			}
			if f.Type.Kind() == reflect.String {
				raw, has := f.Tag.Lookup(l10n.TagName)
				if !has {
					continue
				}
				spec, err := l10n.ParseTag(raw)
				if err != nil || !spec.Declared() {
					continue
				}
				name := jsonNameOf(f)
				found = true
				if name == "" || names[name] {
					continue
				}
				names[name] = true
				out = append(out, name)
				continue
			}
			// Repeater 元素含可译字段时，列表名本身也进白名单（旧语义：内容收集会递归元素）。
			has := walk(f.Type)
			if has {
				found = true
				if f.Type.Kind() == reflect.Slice || f.Type.Kind() == reflect.Array {
					name := jsonNameOf(f)
					if name != "" && !names[name] {
						names[name] = true
						out = append(out, name)
					}
				}
			}
		}
		return found
	}
	walk(t)
	_ = names
	translatableTagCacheMu.Lock()
	translatableTagCache[t] = out
	translatableTagCacheMu.Unlock()
	return append([]string(nil), out...)
}

func isStringList(t reflect.Type) bool {
	for t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind() == reflect.String
}

var (
	translatableTagCacheMu sync.RWMutex
	translatableTagCache   = map[reflect.Type][]string{}
)

func jsonFieldNames(spec any) map[string]bool {
	out := map[string]bool{}
	collectJSONFieldNames(reflect.TypeOf(spec), out, map[reflect.Type]bool{})
	return out
}

func collectJSONFieldNames(t reflect.Type, out map[string]bool, seen map[reflect.Type]bool) {
	for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice ||
		t.Kind() == reflect.Array || t.Kind() == reflect.Map) {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct || seen[t] || t == reflect.TypeOf(time.Time{}) {
		return
	}
	seen[t] = true
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := translatableJSONFieldName(f)
		if name == "" {
			continue
		}
		out[name] = true
		collectJSONFieldNames(f.Type, out, seen)
	}
}

func translatableJSONFieldName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return ""
	}
	if i := strings.Index(tag, ","); i >= 0 {
		tag = tag[:i]
	}
	if tag == "-" {
		return ""
	}
	if tag != "" {
		return tag
	}
	return f.Name
}

// ComponentTranslatable 从组件 PropsSpec 的 l10n 标签自动派生可译字段；
// 显式实现 TranslatableProvider 的组件（如泛型 Atom）优先使用其声明。
func ComponentTranslatable(comp Component) []string {
	if comp == nil {
		return nil
	}
	if tp, ok := comp.(TranslatableProvider); ok {
		return tp.Translatable()
	}
	if sp, ok := comp.(SpecProvider); ok {
		return TranslatableOf(sp.PropsSpec())
	}
	return nil
}

func TranslatableFields(typeName string) map[string]bool {
	translatableCacheMu.RLock()
	cached, ok := translatableCache[typeName]
	translatableCacheMu.RUnlock()
	if ok {
		return cached
	}
	comp, err := Lookup(typeName)
	if err != nil {
		return nil
	}
	fields := ComponentTranslatable(comp)
	if len(fields) == 0 {
		return nil
	}
	out := make(map[string]bool, len(fields))
	for _, f := range fields {
		out[f] = true
	}
	translatableCacheMu.Lock()
	translatableCache[typeName] = out
	translatableCacheMu.Unlock()
	return out
}

var (
	translatableCacheMu sync.RWMutex
	translatableCache   = map[string]map[string]bool{}
)

func resetTranslatableFields(typeName string) {
	translatableCacheMu.Lock()
	delete(translatableCache, typeName)
	translatableCacheMu.Unlock()
}
