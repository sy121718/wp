package mailservice

import "testing"

func TestExtractTemplateVariables(t *testing.T) {
	got := ExtractTemplateVariables("你好 {{.name}}", `<p>{{.email}}</p><a href="{{.unsubscribe_url}}">退订</a>`, "{{.name}}")
	want := []string{"email", "name", "unsubscribe_url"}
	if len(got) != len(want) {
		t.Fatalf("变量数量不符: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("变量不符: want %v got %v", want, got)
		}
	}
}
