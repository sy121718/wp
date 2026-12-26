package engine

import (
	"strings"
	"testing"
)

func TestVisibleStructFields(t *testing.T) {
	type Inner struct{ Name string }
	type Other struct{ Name string }
	type Outer struct {
		Name string
		Inner
	}
	type Hidden struct{ hidden string }
	type Nested struct{ Inner }
	type Ambiguous struct {
		Inner
		Other
	}
	type Linked struct {
		*Linked
		Label string
	}
	type Optional struct{ *Inner }
	set := NewSet(NewInMemLoader())
	for _, tc := range []struct {
		name, src        string
		data             any
		want, diagnostic string
	}{
		{"外层声明在前", `{{.Name}}/{{.Inner.Name}}/{{.["Name"]}}`, Outer{"outer", Inner{"inner"}}, "outer/inner/outer", ""},
		{"浅层优先", `{{.Name}}`, struct {
			Other
			Nested
		}{Other{"winner"}, Nested{Inner{"shadow"}}}, "winner", ""},
		{"同层歧义", `{{.Name}}`, Ambiguous{}, "", "Name"},
		{"显式路径", `{{.Inner.Name}}/{{.Other.Name}}`, Ambiguous{Inner{"left"}, Other{"right"}}, "left/right", ""},
		{"未导出", `{{.hidden}}`, Hidden{"private"}, "", "hidden"},
		{"匿名指针", `{{.Name}}`, Optional{&Inner{"found"}}, "found", ""},
		{"匿名空指针", `{{.Name}}`, Optional{}, "", "nil pointer"},
		{"可选检测", `{{isset(.Name)}}`, Optional{}, "false", ""},
		{"递归嵌入", `{{.Label}}`, Linked{Label: "top"}, "top", ""},
		{"写入外层", `{{.Name = "new"}}{{.Name}}/{{.Inner.Name}}`, &Outer{"outer", Inner{"inner"}}, "new/inner", ""},
		{"写入空指针", `{{.Name = "new"}}`, &Optional{}, "", "nil pointer"},
		{"筛选选项空指针", `{{filterOpts(.)}}`, []Optional{{}}, "", "nil pointer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl, err := set.Parse("fields.html", tc.src)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			err = tpl.Execute(&out, nil, tc.data)
			if tc.diagnostic != "" {
				if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
					t.Errorf("期望诊断 %q，得到 %q %v", tc.diagnostic, out.String(), err)
				}
				return
			}
			if err != nil || out.String() != tc.want {
				t.Errorf("期望 %q，得到 %q %v", tc.want, out.String(), err)
			}
		})
	}
}
