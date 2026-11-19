package presentationservice

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/components/form"
)

// filterSiteFormFields 的白名单判据：声明内键校验后收下、声明外键丢弃、
// required 缺值/选项值不在白名单内/超长拒绝。
func TestFilterSiteFormFields(t *testing.T) {
	decl := map[string]form.FormField{
		"name":    {Type: form.FieldText, Name: "name", Label: "姓名", Required: true, MaxLength: 10},
		"topic":   {Type: form.FieldSelect, Name: "topic", Label: "主题", Options: []form.FormOption{{Value: "a", Label: "甲"}}},
		"note":    {Type: form.FieldTextarea, Name: "note", Label: "备注"},
		"heading": {Type: form.FieldHeading, Name: "heading", Label: "分组"},
	}

	t.Run("声明内键收下，声明外键丢弃", func(t *testing.T) {
		payload, err := filterSiteFormFields(decl, map[string]string{
			"name": "张三", "topic": "a", "note": "hi", "evil": "<script>", "heading": "x",
		})
		if err != nil {
			t.Fatalf("合法提交不应拒绝: %v", err)
		}
		got := string(payload)
		for _, want := range []string{`"name":"张三"`, `"topic":"a"`, `"note":"hi"`} {
			if !strings.Contains(got, want) {
				t.Fatalf("白名单键 %q 应入库: %s", want, got)
			}
		}
		if strings.Contains(got, "evil") || strings.Contains(got, "heading") {
			t.Fatalf("声明外键与 heading 不应入库: %s", got)
		}
	})

	t.Run("required 缺值拒绝", func(t *testing.T) {
		if _, err := filterSiteFormFields(decl, map[string]string{"name": "", "note": "x"}); err == nil {
			t.Fatal("required 缺值应拒绝")
		}
	})

	t.Run("select 值不在选项内拒绝", func(t *testing.T) {
		if _, err := filterSiteFormFields(decl, map[string]string{"name": "张", "topic": "b"}); err == nil {
			t.Fatal("选项外的提交值应拒绝")
		}
	})

	t.Run("超过声明 maxLength 拒绝", func(t *testing.T) {
		if _, err := filterSiteFormFields(decl, map[string]string{"name": "张三李四王五赵六钱七周吴郑"}); err == nil {
			t.Fatal("超过声明 maxLength 的值应拒绝")
		}
	})

	t.Run("空可选值不入库，全空拒绝", func(t *testing.T) {
		if _, err := filterSiteFormFields(decl, map[string]string{"name": "张", "note": ""}); err != nil {
			t.Fatalf("空可选值应静默丢弃: %v", err)
		}
		if _, err := filterSiteFormFields(decl, map[string]string{"note": ""}); err == nil {
			t.Fatal("全部为空时 payload 为空应拒绝")
		}
	})
}

func TestCollectFormFields(t *testing.T) {
	doc := []byte(`{"root":[
        {"id":"s1","type":"core.section","children":[
            {"id":"f1","type":"core.form","props":{"fields":[
                {"type":"text","label":"姓名","name":"name","required":true},
                {"type":"select","label":"主题","name":"topic","options":[{"value":"a","label":"甲"}]}
            ]},"children":[]}
        ]},
        {"id":"f2","type":"core.form","props":{"fields":[{"type":"tel","label":"电话","name":"tel"}]}}
    ]}`)
	decl := map[string]form.FormField{}
	collectFormFields(doc, decl)
	if len(decl) != 3 {
		t.Fatalf("嵌套与多根表单的字段都应收集，got %d: %v", len(decl), decl)
	}
	if _, ok := decl["name"]; !ok {
		t.Fatal("嵌套 form 字段未收集")
	}
	if _, ok := decl["tel"]; !ok {
		t.Fatal("第二根 form 字段未收集")
	}
}
