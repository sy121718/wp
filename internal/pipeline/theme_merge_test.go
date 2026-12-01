package pipeline

import (
	"context"
	json "go_wp/pkg/jsonx"
	"testing"

	"go_wp/pkg/builder"
)

func TestMergeActiveThemeIntoDocument_NoProject(t *testing.T) {
	doc := json.RawMessage(`{"settings":{"structure":{"headerTemplateId":"h1"}},"root":{}}`)
	out, err := MergeActiveThemeIntoDocument(context.Background(), nil, "p1", doc)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Settings struct {
			Theme     json.RawMessage `json:"theme"`
			Structure struct {
				Header string `json:"headerTemplateId"`
			} `json:"structure"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Settings.Structure.Header != "h1" {
		t.Fatalf("应保留页面 structure，实际 %q", parsed.Settings.Structure.Header)
	}
}

func TestParseStructureBindings(t *testing.T) {
	b, err := ParseStructureBindings(json.RawMessage(`{"settings":{"structure":{"headerTemplateId":"a","footerTemplateId":"b"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if b.HeaderTemplateID != "a" || b.FooterTemplateID != "b" {
		t.Fatalf("unexpected %+v", b)
	}
}

func TestMergeStructureBindingsPageOverridePreserved(t *testing.T) {
	page := builder.StructureBindings{
		HeaderTemplateID: "page-header",
		FooterTemplateID: "page-footer",
	}
	theme := builder.StructureBindings{
		HeaderTemplateID: "theme-header",
		FooterTemplateID: "theme-footer",
	}
	got := MergeStructureBindings(page, theme)
	if got.HeaderTemplateID != "page-header" {
		t.Fatalf("页眉应保留页面绑定，实际 %q", got.HeaderTemplateID)
	}
	if got.FooterTemplateID != "page-footer" {
		t.Fatalf("页脚应保留页面绑定，实际 %q", got.FooterTemplateID)
	}

	partial := builder.StructureBindings{HeaderTemplateID: "page-only-header"}
	got = MergeStructureBindings(partial, theme)
	if got.HeaderTemplateID != "page-only-header" || got.FooterTemplateID != "theme-footer" {
		t.Fatalf("空字段应回落主题默认，实际 %+v", got)
	}
}
