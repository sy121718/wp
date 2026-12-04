package core

import (
	"reflect"
	"strings"
	"sync"

	"go_wp/pkg/l10n"
)

// FieldMeta 描述一个可译字段的声明：类型与长度唯一来源是 l10n Struct Tag。
type FieldMeta struct {
	Type  string
	Field string
	Kind  l10n.FieldKind
	// MaxLen 是字符上限：优先 l10n 的 maxRunes，其次控件声明的 maxlen。
	MaxLen int
	// Control 保留控件类型，供 HTML/富文本判定与旧调用方使用。
	Control ControlKind
}

// Rich 判断该字段是否按富文本处理。
func (m FieldMeta) Rich() bool { return m.Kind == l10n.KindHTML || m.Control == ControlRichText }

// TranslatableFieldMeta 按组件 Props 的 l10n 标签解析字段声明。
func TranslatableFieldMeta(typeName, field string) (m FieldMeta, ok bool) {
	typeName = strings.TrimSpace(typeName)
	field = strings.TrimSpace(field)
	if typeName == "" || field == "" {
		return FieldMeta{}, false
	}
	cacheKey := typeName + "." + field
	fieldMetaCacheMu.RLock()
	cached, hit := fieldMetaCache[cacheKey]
	fieldMetaCacheMu.RUnlock()
	if hit {
		return cached, cached.Field != ""
	}

	comp, err := Lookup(typeName)
	if err != nil {
		return FieldMeta{}, false
	}
	spec, ok := comp.(TranslatableProvider)
	if !ok || !specHasField(spec.Translatable(), field) {
		return FieldMeta{}, false
	}
	sp, ok := comp.(SpecProvider)
	if !ok {
		return FieldMeta{}, false
	}
	props := sp.PropsSpec()
	sf, found := findFieldByJSONName(props, field)
	if !found {
		return FieldMeta{}, false
	}
	raw, has := sf.Tag.Lookup(l10n.TagName)
	if !has {
		return FieldMeta{}, false
	}
	parsed, perr := l10n.ParseTag(raw)
	if perr != nil || !parsed.Declared() {
		return FieldMeta{}, false
	}
	m = FieldMeta{Type: typeName, Field: field, Kind: parsed.Kind, MaxLen: parsed.MaxRunes}
	if controls, cerr := ParseControls(props); cerr == nil {
		for _, c := range controls {
			if c.Key == field || strings.HasSuffix(c.Key, "."+field) {
				m.Control = c.Kind
				if m.MaxLen == 0 {
					m.MaxLen = c.MaxLen
				}
				break
			}
		}
	}

	fieldMetaCacheMu.Lock()
	fieldMetaCache[cacheKey] = m
	fieldMetaCacheMu.Unlock()
	return m, true
}

// PropsType 返回组件 Props 的反射类型，供本地化槽位遍历使用。
func PropsType(typeName string) (reflect.Type, bool) {
	typeName = strings.TrimSpace(typeName)
	if typeName == "" {
		return nil, false
	}
	propsTypeMu.RLock()
	cached, hit := propsTypeCache[typeName]
	propsTypeMu.RUnlock()
	if hit {
		return cached, cached != nil
	}
	comp, err := Lookup(typeName)
	if err != nil {
		return nil, false
	}
	sp, ok := comp.(SpecProvider)
	if !ok {
		return nil, false
	}
	t := reflect.TypeOf(sp.PropsSpec())
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	propsTypeMu.Lock()
	propsTypeCache[typeName] = t
	propsTypeMu.Unlock()
	return t, t != nil
}

func specHasField(fields []string, field string) bool {
	for _, f := range fields {
		if f == field {
			return true
		}
	}
	return false
}

// findFieldByJSONName 在 Props 类型树里按 json 名找字段（含嵌套 struct 与 slice 元素）。
func findFieldByJSONName(spec any, name string) (reflect.StructField, bool) {
	t := reflect.TypeOf(spec)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return searchJSONField(t, name, map[reflect.Type]bool{})
}

func searchJSONField(t reflect.Type, name string, seen map[reflect.Type]bool) (reflect.StructField, bool) {
	if t == nil || seen[t] {
		return reflect.StructField{}, false
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return searchJSONField(t.Elem(), name, seen)
	case reflect.Struct:
	default:
		return reflect.StructField{}, false
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		if jsonNameOf(f) == name {
			return f, true
		}
		if found, ok := searchJSONField(f.Type, name, seen); ok {
			return found, true
		}
	}
	return reflect.StructField{}, false
}

func jsonNameOf(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return ""
	}
	if i := strings.Index(tag, ","); i >= 0 {
		tag = tag[:i]
	}
	if tag != "" {
		return tag
	}
	return f.Name
}

var (
	fieldMetaCacheMu sync.RWMutex
	fieldMetaCache   = map[string]FieldMeta{}

	propsTypeMu    sync.RWMutex
	propsTypeCache = map[string]reflect.Type{}
)

func resetFieldMetaByType(typeName string) {
	prefix := typeName + "."
	fieldMetaCacheMu.Lock()
	for key := range fieldMetaCache {
		if strings.HasPrefix(key, prefix) {
			delete(fieldMetaCache, key)
		}
	}
	fieldMetaCacheMu.Unlock()
	propsTypeMu.Lock()
	delete(propsTypeCache, typeName)
	propsTypeMu.Unlock()
}
