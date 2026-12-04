package builder

import (
	"bytes"
	"reflect"

	"github.com/google/uuid"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

// EnsureRepeaterIDs 为参与翻译的 Repeater 元素补稳定 ID 并返回是否有改动。
//
// 译文槽位按「元素 ID + 字段路径」定位，没有 ID 的元素在复制、排序后就无法对应，
// 所以保存文档时补齐一次，之后随文档一起持久化。已经带 ID 的元素原样保留。
func EnsureRepeaterIDs(p *Page) bool {
	if p == nil {
		return false
	}
	changed := false
	var walk func(n *core.Node)
	walk = func(n *core.Node) {
		if n == nil {
			return
		}
		if ensureNodeRepeaterIDs(n) {
			changed = true
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, n := range p.Root {
		walk(n)
	}
	return changed
}

// NormalizeRepeaterIDs 解析整页文档并补齐 Repeater 元素 ID；无需改动时原样返回。
func NormalizeRepeaterIDs(raw []byte) ([]byte, error) {
	page, err := ParsePage(raw)
	if err != nil {
		return raw, err
	}
	if !EnsureRepeaterIDs(page) {
		return raw, nil
	}
	return json.Marshal(page)
}

func ensureNodeRepeaterIDs(n *core.Node) bool {
	if n == nil || len(n.Props) == 0 {
		return false
	}
	comp, err := core.Lookup(n.Type)
	if err != nil {
		return false
	}
	sp, ok := comp.(core.SpecProvider)
	if !ok {
		return false
	}
	slots := repeaterSlots(reflect.TypeOf(sp.PropsSpec()))
	if len(slots) == 0 {
		return false
	}
	trimmed := bytes.TrimSpace(n.Props)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return false
	}
	changed := false
	for _, key := range slots {
		raw, has := obj[key]
		if !has {
			continue
		}
		next, ok := ensureListIDs(raw)
		if ok {
			obj[key] = next
			changed = true
		}
	}
	if !changed {
		return false
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return false
	}
	n.Props = out
	return true
}

// ResetRepeaterIDs 把参与翻译的 Repeater 元素 ID 全部换新（复制文档时使用），
// 避免副本与来源共享同一组译文槽位。
func ResetRepeaterIDs(p *Page) bool {
	if p == nil {
		return false
	}
	changed := false
	var walk func(n *core.Node)
	walk = func(n *core.Node) {
		if n == nil {
			return
		}
		if resetNodeRepeaterIDs(n) {
			changed = true
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, n := range p.Root {
		walk(n)
	}
	return changed
}

func resetNodeRepeaterIDs(n *core.Node) bool {
	if n == nil || len(n.Props) == 0 {
		return false
	}
	comp, err := core.Lookup(n.Type)
	if err != nil {
		return false
	}
	sp, ok := comp.(core.SpecProvider)
	if !ok {
		return false
	}
	slots := repeaterSlots(reflect.TypeOf(sp.PropsSpec()))
	if len(slots) == 0 {
		return false
	}
	trimmed := bytes.TrimSpace(n.Props)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return false
	}
	changed := false
	for _, key := range slots {
		raw, has := obj[key]
		if !has {
			continue
		}
		t := bytes.TrimSpace(raw)
		if len(t) == 0 || t[0] != '[' {
			continue
		}
		var items []map[string]json.RawMessage
		if err := json.Unmarshal(t, &items); err != nil {
			continue
		}
		for _, item := range items {
			if item == nil {
				continue
			}
			encoded, err := json.Marshal(uuid.NewString())
			if err != nil {
				continue
			}
			item["id"] = encoded
			changed = true
		}
		if changed {
			out, err := json.Marshal(items)
			if err != nil {
				continue
			}
			obj[key] = out
		}
	}
	if !changed {
		return false
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return false
	}
	n.Props = out
	return true
}

// ensureListIDs 给 [{...}] 里缺 id 的元素补 UUID，返回新 JSON 与是否改动。
func ensureListIDs(raw json.RawMessage) (json.RawMessage, bool) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '[' {
		return raw, false
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(t, &items); err != nil {
		return raw, false
	}
	changed := false
	for _, item := range items {
		if item == nil {
			continue
		}
		if id, has := item["id"]; has {
			var s string
			if json.Unmarshal(id, &s) == nil && s != "" {
				continue
			}
		}
		encoded, err := json.Marshal(uuid.NewString())
		if err != nil {
			continue
		}
		item["id"] = encoded
		changed = true
	}
	if !changed {
		return raw, false
	}
	out, err := json.Marshal(items)
	if err != nil {
		return raw, false
	}
	return out, true
}

// repeaterSlots 取 Props 顶层里「带稳定 ID 的元素列表」字段的 json 名。
func repeaterSlots(t reflect.Type) []string {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() || (f.Type.Kind() != reflect.Slice && f.Type.Kind() != reflect.Array) {
			continue
		}
		elem := f.Type.Elem()
		for elem.Kind() == reflect.Pointer {
			elem = elem.Elem()
		}
		if elem.Kind() != reflect.Struct || !hasStringID(elem) {
			continue
		}
		out = append(out, jsonFieldName(f))
	}
	return out
}

func hasStringID(t reflect.Type) bool {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Name == "ID" && f.Type.Kind() == reflect.String {
			return true
		}
	}
	return false
}

func jsonFieldName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	for i := 0; i < len(tag); i++ {
		if tag[i] == ',' {
			return tag[:i]
		}
	}
	if tag == "" || tag == "-" {
		return f.Name
	}
	return tag
}
