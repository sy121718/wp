package presets

import (
	"context"
	"go_wp/pkg/builder"
	"reflect"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

func TestBusinessPresetCatalogAndDocumentsShareAuthority(t *testing.T) {
	catalog := BusinessPresets()
	if len(catalog) == 0 {
		t.Fatal("业务预设目录不能为空")
	}
	registry := BusinessPresetRegistry{}
	for _, meta := range catalog {
		document, err := registry.ResolvePreset(context.Background(), meta.PresetKey, meta.PresetVersion)
		if err != nil {
			t.Fatal(err)
		}
		page, err := builder.ParsePage(document)
		if err != nil {
			t.Fatal(err)
		}
		if err := builder.ValidatePage(page); err != nil {
			t.Fatal(err)
		}
		original := append([]byte(nil), document...)
		document[0] = '!'
		again, err := registry.ResolvePreset(context.Background(), meta.PresetKey, meta.PresetVersion)
		if err != nil || !reflect.DeepEqual([]byte(again), original) {
			t.Fatalf("预设读取必须隔离调用者修改: %v", err)
		}
		encoded, _ := json.Marshal(meta)
		var fields map[string]any
		_ = json.Unmarshal(encoded, &fields)
		if _, ok := fields["document"]; ok {
			t.Fatal("目录不得输出权威Document")
		}
	}
	catalog[0].PresetKey = "tampered"
	if BusinessPresets()[0].PresetKey == "tampered" {
		t.Fatal("目录必须是副本")
	}
	for _, test := range []struct {
		key     string
		version int
	}{{"unknown", 1}, {"commerce.cart-checkout", 0}, {"commerce.cart-checkout", 2}} {
		if _, err := registry.ResolvePreset(context.Background(), test.key, test.version); err == nil {
			t.Fatalf("未知预设版本不能回退: %+v", test)
		}
	}
}

func TestLayoutHeaderFooterPresetsCompile(t *testing.T) {
	registry := BusinessPresetRegistry{}
	set := presetComponentSet(t)
	var headers, footers int
	for _, meta := range BusinessPresets() {
		if !strings.HasPrefix(meta.PresetKey, "layout.") {
			continue
		}
		raw, err := registry.ResolvePreset(context.Background(), meta.PresetKey, meta.PresetVersion)
		if err != nil {
			t.Fatalf("%s 解析失败: %v", meta.PresetKey, err)
		}
		page, err := builder.ParsePage(raw)
		if err != nil {
			t.Fatalf("%s ParsePage 失败: %v", meta.PresetKey, err)
		}
		compiled, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithProjectID("p-1"), builder.WithLanguage("zh-CN"))
		if err != nil {
			t.Fatalf("%s Compile 失败: %v", meta.PresetKey, err)
		}
		if strings.TrimSpace(compiled.HTML) == "" {
			t.Fatalf("%s 编译 HTML 为空", meta.PresetKey)
		}
		switch meta.Kind {
		case "header":
			headers++
		case "footer":
			footers++
		}
	}
	if headers != 6 || footers != 6 {
		t.Fatalf("期望工作台精选 6 套页眉 + 6 套页脚全局块预设，实际 %d / %d", headers, footers)
	}
}
