package presentationservice

import (
	"strings"
	"testing"

	"go_wp/pkg/publish"
)

func TestFilterSiteFormFields(t *testing.T) {
	decl := []publish.FormField{
		{Name: "name", Required: true, MaxLength: 10},
		{Name: "topic", Options: []string{"call", "mail"}},
		{Name: "note", Required: true, ShowIfField: "topic", ShowIfValue: "mail"},
	}
	for _, tc := range []struct {
		name   string
		values map[string]string
		want   string
	}{
		{"只收已启用的本表单键", map[string]string{"name": "张三", "topic": "call", "note": "额外说明", "other": "相邻表单"}, `{"name":"张三","topic":"call"}`},
		{"合法条件字段", map[string]string{"name": " 张三 ", "topic": "mail", "note": "消息"}, `{"name":"张三","note":"消息","topic":"mail"}`},
		{"空可选键不保存", map[string]string{"name": "张三", "topic": ""}, `{"name":"张三"}`},
		{"缺失必填", map[string]string{"topic": "call"}, ""},
		{"空必填", map[string]string{"name": " ", "topic": "call"}, ""},
		{"缺失启用的条件必填", map[string]string{"name": "张三", "topic": "mail"}, ""},
		{"选项不匹配", map[string]string{"name": "张三", "topic": "meeting"}, ""},
		{"超声明长度", map[string]string{"name": strings.Repeat("张", 11)}, ""},
		{"超全局长度", map[string]string{"name": "张", "topic": "mail", "note": strings.Repeat("字", 2001)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := filterSiteFormFields(decl, tc.values)
			if string(got) != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("payload=%s err=%v want=%s", got, err, tc.want)
			}
		})
	}
}
