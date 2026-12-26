package engine

import (
	"errors"
	"strings"
	"testing"
)

func TestTemplateSwitch(t *testing.T) {
	src := `<template x-switch="key()">
	{* 分组 *}
	<template x-case="content"><span t="heading">内容</span></template>
	<template x-case="style">
		<template x-switch=".Kind"><template x-case="a&amp;b"><b :title=".Text">{{.Text}}</b></template></template>
	</template>
	<!-- 其他 -->
	<template x-default>{{other()}}</template>
</template>`
	expanded, err := ExpandSugar("switch.html", src, nil)
	if err != nil || strings.Count(src, "\n") != strings.Count(expanded, "\n") || strings.Contains(expanded, "template") {
		t.Fatalf("展开控制标签或源行未对齐 %v %q", err, expanded)
	}
	set := NewSet(NewInMemLoader())
	calls, defaults := 0, 0
	var key string
	set.AddGlobal("key", func() string { calls++; return key })
	set.AddGlobal("other", func() string { defaults++; return "其他" })
	set.AddGlobal("t", func(k, v string) string { return v })
	tpl, err := set.Parse("switch.html", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key, kind, want string
		defaults        int
	}{
		{"content", "", "<span>内容</span>", 0},
		{"style", "a&b", "\n\t\t" + `<b title="&lt;">&lt;</b>` + "\n\t", 0},
		{"style", "none", "\n\t\t\n\t", 0},
		{"unknown", "", "其他", 1},
	} {
		calls, defaults, key = 0, 0, tc.key
		var out strings.Builder
		err := tpl.Execute(&out, nil, struct{ Kind, Text string }{tc.kind, "<"})
		if err != nil || out.String() != tc.want || defaults != tc.defaults || calls != 1 {
			t.Errorf("%s/%s 输出 %q，求值 %d，默认分支 %d，错误 %v", key, tc.kind, out.String(), calls, defaults, err)
		}
	}
}

func TestTemplateSwitchInvalid(t *testing.T) {
	const open = `<template x-switch=".Key">`
	const choice = `<template x-case="a"></template>`
	const other = `<template x-default></template>`
	const closeTag = `</template>`
	for _, src := range []string{
		choice, other, `<div x-switch="x"></div>`, `<template x-switch=""></template>`,
		open + closeTag, open + choice + choice + closeTag, open + choice + other + other + closeTag,
		open + choice + other + choice + closeTag, open + other + closeTag,
		open + `<template x-case="{{.Expr}}"></template>` + closeTag,
		open + `<template :x-case=".Expr"></template>` + closeTag,
		open + `<template x-case></template>` + closeTag,
		open + `<template x-case=""></template>` + closeTag,
		open + `<template x-case="a" class="bad"></template>` + closeTag,
		open + `<span x-case="a" x-default></span>` + closeTag,
		open + `<span x-case="a"><b x-case="b"></b></span>` + closeTag,
		open + `<span x-case="a">` + closeTag,
		open + `<template x-case="a" t="key"><b>词</b></template>` + closeTag,
		open + `<script x-case="a"></script>` + closeTag,
		open + choice + `<template x-default="true"></template>` + closeTag,
		open + choice + "内容" + closeTag, open + choice,
	} {
		_, err := ExpandSugar("switch.html", "\n"+src, nil)
		var te *TemplateError
		if !errors.As(err, &te) || te.Line != 2 || te.Template != "switch.html" || !strings.Contains(err.Error(), "x-") {
			t.Errorf("未定位非法条件 %q: %v", src, err)
		}
	}
	_, err := ExpandSugar("switch.html", open+"\n"+choice+"\n"+choice+closeTag, nil)
	if err == nil || !strings.Contains(err.Error(), "switch.html:3:") {
		t.Errorf("应定位到重复的分支 %v", err)
	}
}

func TestDirectiveRegistrationConflicts(t *testing.T) {
	compile := func(string, ElementAttribute, []ElementAttribute) (ElementGuard, error) { return ElementGuard{}, nil }
	for _, name := range []string{"x-if", "x-for", "x-slot", "x-switch", "x-case", "x-default"} {
		if _, err := NewSugarRegistry([]SugarComponent{{Tag: name, Element: "div", Block: "sample", Import: "sample.jet"}}); err == nil {
			t.Errorf("组件不应覆盖 %s", name)
		}
		if _, err := NewSugarRegistry(nil, ElementDirective{Name: name, Compile: compile}); err == nil {
			t.Errorf("指令不应覆盖 %s", name)
		}
	}
	if _, err := NewSugarRegistry([]SugarComponent{{Tag: "x-sample", Element: "div", Block: "sample", Import: "sample.jet"}}, ElementDirective{Name: "x-sample", Compile: compile}); err == nil {
		t.Error("组件与指令不应重名")
	}
}
