package engine

import (
	"reflect"
	"strings"
	"sync"
	"testing"
)

type indexFields struct{ Label string }
type indexMethods struct{ *indexFields }

func (*indexMethods) Label() string { return "method" }

type indexNamedMap map[string]any

func (indexNamedMap) Label() string { return "map-method" }

func TestResolveIndexSelection(t *testing.T) {
	type inner struct{ Label string }
	type promoted struct{ *indexFields }
	type ambiguous struct {
		inner
		indexFields
	}
	type local struct {
		Label string
		indexMethods
	}
	type nested struct{ indexMethods }
	type key string

	set := NewSet(NewInMemLoader())
	for _, tc := range []struct {
		name, source     string
		value            any
		want, diagnostic string
	}{
		{"指针方法遮蔽空嵌入字段", `{{ .Label() }}`, &indexMethods{}, "method", ""},
		{"提升的方法遮蔽深层字段", `{{ .Label() }}`, &nested{}, "method", ""},
		{"字段遮蔽提升的方法", `{{ .Label }}`, &local{Label: "outer"}, "outer", ""},
		{"方法优先于具名映射键", `{{ .Label() }}`, indexNamedMap{"Label": "field"}, "map-method", ""},
		{"嵌入字段", `{{ .Label }}`, promoted{&indexFields{"nested"}}, "nested", ""},
		{"同层歧义", `{{ .Label }}`, ambiguous{}, "", "Label"},
		{"空嵌入指针", `{{ .Label }}`, promoted{}, "", "nil pointer"},
		{"空接收者", `{{ .Label }}`, (*indexFields)(nil), "", "nil pointer"},
		{"具名键转换", `{{ .Label }}`, map[key]string{"Label": "yes"}, "yes", ""},
		{"转义和动态键", `{{ .Label }}/{{ .["Label"] }}`, map[string]any{"Label": "<ok>"}, "&lt;ok&gt;/&lt;ok&gt;", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl, err := set.Parse("index.jet", tc.source)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			err = tpl.Execute(&out, nil, tc.value)
			if tc.diagnostic != "" {
				if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
					t.Fatalf("应报告 %q，实际为 %v", tc.diagnostic, err)
				}
			} else if err != nil || out.String() != tc.want {
				t.Fatalf("期望 %q，实际为 %q，错误 %v", tc.want, out.String(), err)
			}
		})
	}
}

func TestResolveIndexMapValue(t *testing.T) {
	hidden := struct {
		data map[string]any
		name string
	}{map[string]any{"Label": "secret"}, "Label"}
	m := reflect.ValueOf(map[string]any{"Label": "public", "nil": nil, "pointer": (*int)(nil)})
	for _, tc := range []struct {
		value, index reflect.Value
		name         string
	}{
		{m, reflect.Value{}, "nil"}, {m, reflect.Value{}, "missing"}, {m, reflect.Value{}, "pointer"},
		{reflect.ValueOf(map[string]any(nil)), reflect.Value{}, "Label"},
		{reflect.ValueOf(map[string]string{"Label": ""}), reflect.Value{}, "missing"},
		{reflect.ValueOf(map[string]string{"Label": ""}), reflect.Value{}, "Label"},
		{reflect.ValueOf(map[string]string{"Label": "value"}), reflect.ValueOf("Label"), ""},
		{reflect.ValueOf(map[int]string{1: "number"}), reflect.ValueOf(1), ""},
		{reflect.ValueOf(hidden).Field(0), reflect.Value{}, "Label"},
		{m, reflect.ValueOf(hidden).Field(1), ""},
	} {
		key := tc.index
		if tc.name != "" {
			key = reflect.ValueOf(tc.name)
		}
		want := indirectEface(tc.value.MapIndex(key))
		got, err := resolveIndex(tc.value, tc.index, tc.name)
		if err != nil || got.Kind() != want.Kind() || !got.Equal(want) ||
			got.IsValid() && (got.Type() != want.Type() || got.CanInterface() != want.CanInterface()) {
			t.Fatalf("键 %q 的缺失、空值或可见性有误：实际 %v，期望 %v，错误 %v", key, got, want, err)
		}
	}
}

func TestResolveIndexConcurrent(t *testing.T) {
	type row struct{ Data map[string]any }
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("parallel.jet", `{{ .Data.Label }}`)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, label := range []string{"one", "two", "three", "four"} {
		wg.Go(func() {
			data := &row{Data: map[string]any{"Label": label}}
			for range 64 {
				var out strings.Builder
				if err := tpl.Execute(&out, nil, data); err != nil || out.String() != label {
					t.Errorf("并发字段读取错误：%q %v", out.String(), err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkResolveIndexAccess(b *testing.B) {
	for _, tc := range []struct {
		name  string
		input any
	}{
		{"struct", indexFields{"name"}},
		{"ptr", &indexFields{"name"}},
		{"promoted", struct{ indexFields }{indexFields{"name"}}},
		{"mapAny", map[string]any{"Label": "name"}},
		{"mapString", map[string]string{"Label": "name"}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			v := reflect.ValueOf(tc.input)
			b.ReportAllocs()
			for b.Loop() {
				got, err := resolveIndex(v, reflect.Value{}, "Label")
				if err != nil || got.String() != "name" {
					b.Fatal(got, err)
				}
			}
		})
	}
}
