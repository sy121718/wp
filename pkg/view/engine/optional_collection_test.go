package engine

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestOptionalCollections(t *testing.T) {
	type Section struct{ Rows []string }
	type key string
	set := NewSet(NewInMemLoader())
	for _, tc := range []struct {
		name, expr string
		data       any
		want       string
	}{
		{"缺键", ".Rows", map[string]any{}, "0|空|"},
		{"缺中间键", ".Section.Rows", map[string]any{}, "0|空|"},
		{"空指针", ".Section.Rows", map[string]any{"Section": (*Section)(nil)}, "0|空|"},
		{"空接口", ".Rows", map[string]any{"Rows": nil}, "0|空|"},
		{"空切片", ".Rows", Section{}, "0|空|"},
		{"空通道", ".Rows", map[string]any{"Rows": (chan int)(nil)}, "0|空|"},
		{"命名键", ".Rows", map[key][]string{"Rows": {"a"}}, "1|a|<i>a</i>"},
		{"显式空值", "nil", nil, "0|空|"},
		{"缺动态键", ".Groups[.Key]", map[string]any{"Groups": map[string][]int{}, "Key": "x"}, "0|空|"},
		{"有数据", ".Rows", Section{[]string{"a", "b"}}, "2|ab|<i>a</i><i>b</i>"},
		{"保留零值", ".Rows", map[string]any{"Rows": []int{0, 1}}, "2|01|<i>0</i><i>1</i>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.ReplaceAll(`{{len(LIST)}}|{{range LIST}}{{.}}{{else}}空{{end}}|<i x-for="row in LIST">{{row}}</i>`, "LIST", tc.expr)
			tpl, err := set.Parse("collection.html", src)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err = tpl.Execute(&out, nil, tc.data); err != nil || out.String() != tc.want {
				t.Errorf("实际 %q，期望 %q，错误 %v", out.String(), tc.want, err)
			}
		})
	}
}

func TestOptionalCollectionErrors(t *testing.T) {
	set := NewSet(NewInMemLoader())
	data := struct{ Rows, Empty []int }{Rows: []int{42}}
	for _, expr := range []string{".Typo", ".Rows[9]", ".Empty[0]", "unknown", "missingFunc()", "false", "0"} {
		for _, src := range []string{"{{len(" + expr + ")}}", "{{range " + expr + "}}x{{end}}"} {
			tpl, err := set.Parse("collection.html", src)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err = tpl.Execute(&out, nil, data); err == nil || !strings.Contains(err.Error(), "collection.html") {
				t.Errorf("%s 缺少带位置的错误，得到 %q %v", src, out.String(), err)
			}
		}
	}
}

type collectionMap map[string][]int

func (c collectionMap) Items() []int { return c["rows"] }

func TestOptionalCollectionMethod(t *testing.T) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("collection.html", `{{len(.Items())}}|{{range .Items()}}{{.}}{{end}}|{{if .Items}}Y{{end}}|{{if .Items ?? false}}Y{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, collectionMap{"rows": {1, 2}}); err != nil || out.String() != "2|12|Y|Y" {
		t.Errorf("方法应优先于 map 键，得到 %q %v", out.String(), err)
	}
}

func TestOptionalConditions(t *testing.T) {
	set := NewSet(NewInMemLoader())
	const src = `{{if .Section.On}}Y{{else}}N{{end}}|<i x-if=".Section.On">Y</i>|{{!.Section.On}}|{{.Section.On ? "Y" : "N"}}|{{true && .Section.On}}|{{false || .Section.On}}`
	tpl, err := set.Parse("condition.html", src)
	if err != nil {
		t.Fatal(err)
	}
	type section struct{ On any }
	const no = "N||true|N|false|false"
	const yes = "Y|<i>Y</i>|false|Y|true|true"
	for _, tc := range []struct {
		data any
		want string
	}{
		{map[string]any{}, no},
		{map[string]any{"Section": map[string]any{}}, no},
		{map[string]any{"Section": (*section)(nil)}, no},
		{map[string]any{"Section": section{false}}, no},
		{map[string]any{"Section": section{0}}, no},
		{map[string]any{"Section": section{""}}, no},
		{map[string]any{"Section": section{true}}, yes},
		{map[string]any{"Section": section{[]int{}}}, yes},
	} {
		var out strings.Builder
		if err := tpl.Execute(&out, nil, tc.data); err != nil || out.String() != tc.want {
			t.Errorf("%#v 得到 %q %v，期望 %q", tc.data, out.String(), err, tc.want)
		}
	}
}

func TestOptionalConditionsKeepErrors(t *testing.T) {
	set := NewSet(NewInMemLoader())
	for _, src := range []string{`{{if .Typo}}x{{end}}`, `{{!.Rows[3]}}`, `{{missing ? 1 : 0}}`, `{{true && .Typo}}`, `{{false || missing()}}`, `{{if .Missing == "x"}}x{{end}}`, `{{.Missing}}`} {
		tpl, err := set.Parse("condition.html", src)
		if err != nil {
			t.Fatal(err)
		}
		var data any = struct{ Rows []int }{[]int{42}}
		if strings.Contains(src, ".Missing") {
			data = map[string]any{}
		}
		var out strings.Builder
		if err := tpl.Execute(&out, nil, data); err == nil || !strings.Contains(err.Error(), "condition.html") {
			t.Errorf("%s 缺少带位置的错误，得到 %q %v", src, out.String(), err)
		}
	}
}

func TestOptionalConditionsShortCircuit(t *testing.T) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("condition.html", `{{.Missing && missing()}}|{{!.Missing || missing()}}|{{.Missing ? missing() : "N"}}`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{}); err != nil || out.String() != "false|true|N" {
		t.Errorf("短路失败，得到 %q %v", out.String(), err)
	}
}

func TestOptionalCollectionEvaluation(t *testing.T) {
	set := NewSet(NewInMemLoader())
	var calls int
	set.AddGlobal("data", func() map[string][]string {
		calls++
		return map[string][]string{"Rows": {"A"}}
	})
	set.AddGlobal("fail", func() ([]string, error) { return nil, errors.New("读取失败") })
	for _, src := range []string{`{{len(data().Rows)}}`, `{{range data().Rows}}{{.}}{{end}}`, `{{if data().Rows}}Y{{end}}`, `{{optMatch(data().Rows, "A")}}`, `{{len(filterOpts(data().Rows))}}`} {
		tpl, err := set.Parse("optional.html", src)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		calls = 0
		if err := tpl.Execute(&out, nil, nil); err != nil || calls != 1 {
			t.Errorf("%s 应只求值一次，实际 %d %v", src, calls, err)
		}
	}
	for _, src := range []string{`{{len(fail())}}`, `{{range fail()}}x{{end}}`, `{{if fail()}}Y{{end}}`, `{{optMatch(fail(), "A")}}`, `{{filterOpts(fail())}}`} {
		tpl, err := set.Parse("optional.html", src)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := tpl.Execute(&out, nil, nil); err == nil || !strings.Contains(err.Error(), "读取失败") {
			t.Errorf("%s 应保留函数错误，实际 %v", src, err)
		}
	}
}

func TestOptionalArgumentsRejectTypedNil(t *testing.T) {
	set := NewSet(NewInMemLoader())
	set.AddGlobal("nilValue", func() any { return (*string)(nil) })
	set.AddGlobal("present", Func(func(a Arguments) reflect.Value {
		return reflect.ValueOf(a.GetOptional(0).IsValid())
	}))
	for _, expr := range []string{
		`present(.Ptr)`, `present(.Rows)`, `present(nilValue())`,
		`.Ptr | present`, `.Rows | present(_)`, `nilValue() | present`,
		`optMatch("", .Ptr)`, `.Ptr | optMatch("", _)`,
	} {
		tpl, err := set.Parse("optional.html", "{{"+expr+"}}")
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		data := struct {
			Ptr  *string
			Rows []string
		}{}
		if err = tpl.Execute(&out, nil, data); err != nil || out.String() != "false" {
			t.Errorf("%s 应将带类型的 nil 当作缺失，实际 %q %v", expr, out.String(), err)
		}
	}
}
