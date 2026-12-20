package jet

import (
	"strings"
	"testing"
)

func TestAdminSugarRegistryBuiltins(t *testing.T) {
	reg := AdminSugarRegistry()
	if reg == nil {
		t.Fatal("AdminSugarRegistry returned nil")
	}
	tags := reg.Tags()
	if len(tags) < 30 {
		t.Fatalf("expected built-in admin/ui sugar components, got %d: %v", len(tags), tags)
	}
	got, err := ExpandAdminSugar("/admin/product/products.html", `<x-widget src="/admin/seo/widget" class="span-2" lines="3" />`)
	if err != nil {
		t.Fatalf("ExpandAdminSugar: %v", err)
	}
	for _, want := range []string{
		`{{import "/admin/partials/widget_shell.html"}}`,
		`className="span-2"`,
		`lines=3`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if _, err := ExpandAdminSugar("/admin/product/products.html", `<x-search placehoder="oops" />`); err == nil {
		t.Fatal("expected typo placehoder to fail strict validation")
	}
}
