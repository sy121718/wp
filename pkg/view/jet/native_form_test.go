package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/engine"
)

func TestNativeWriteDefaults(t *testing.T) {
	for _, src := range []string{
		`<form data-write method="post" action="/save"></form>`,
		`<form x-if=".Allowed" method="post" :action=".URL" data-write data-write-reload></form>`,
		`<form data-write data-write-target="#out" data-write-swap="outerHTML"></form>`,
		`<form data-write :data-write-target=".Target" data-write-swap="morph"></form>`,
		`<form method="post" action="/preview"></form>`,
		`<div data-write></div>`,
	} {
		out, err := engine.ExpandSugar("test.html", src, AdminSugarRegistry())
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		if strings.Contains(src, "<form") && strings.Contains(src, "data-write") {
			count = 1
		}
		for _, attr := range []string{"data-write-target", "data-write-swap"} {
			if strings.Count(out, attr) != count {
				t.Errorf("表单默认属性丢失或重复 %s", out)
			}
		}
		if count == 1 && !strings.Contains(src, "data-write-target") && !strings.Contains(out, `data-write-target="result" data-write-swap="innerHTML"`) {
			t.Errorf("未补齐默认目标 %s", out)
		}
		if strings.Contains(src, "outerHTML") && out != src {
			t.Errorf("显式目标发生变化 %s", out)
		}
	}
}

func TestNativeWriteRejectsIncompleteOverrides(t *testing.T) {
	for _, attr := range []string{`data-write-target="#out"`, `data-write-swap="delete"`, `:data-write-target=".Out"`, `data-write-target="" data-write-swap="innerHTML"`} {
		if _, err := ExpandAdminSugar("one.html", "<div></div>\n<form data-write method=\"post\" action=\"/save\" "+attr+"></form>"); err == nil || !strings.Contains(err.Error(), "data-write-") {
			t.Errorf("未诊断不完整的覆盖 %s，实际 %v", attr, err)
		}
	}
}
