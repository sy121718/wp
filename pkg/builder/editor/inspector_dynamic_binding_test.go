package editor_test

import (
	"testing"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestControlSchemaInfersDynamicKinds(t *testing.T) {
	schemas, err := builder.ComponentSchemas()
	if err != nil {
		t.Fatal(err)
	}
	assertDyn := func(typ, key, want string) {
		t.Helper()
		raw, ok := schemas[typ]
		if !ok {
			t.Fatalf("缺少组件 %s schema", typ)
		}
		var ctls []core.ControlSchema
		if err := json.Unmarshal(raw, &ctls); err != nil {
			t.Fatal(err)
		}
		for _, c := range ctls {
			if c.Key == key {
				if c.DynamicKind != want {
					t.Fatalf("%s.%s DynamicKind = %q, want %q", typ, key, c.DynamicKind, want)
				}
				return
			}
		}
		t.Fatalf("%s 中找不到控件 %s", typ, key)
	}

	assertDyn("core.card", "title", "text")
	assertDyn("core.card", "imageSrc", "image")
	assertDyn("core.card", "buttonLink", "url")
	assertDyn("core.card", "layout", "")
	assertDyn("core.button", "text", "text")
	assertDyn("core.button", "value", "url")
	assertDyn("core.image", "src", "image")
	assertDyn("core.table", "rows", "kv")
	assertDyn("core.list", "items", "kv")
}
