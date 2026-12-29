package pipeline

import (
	json "go_wp/pkg/jsonx"
	"testing"

	"go_wp/pkg/builder"
)

func TestMergeAppearanceIntoDocument_NoAppearance(t *testing.T) {
	doc := json.RawMessage(`{"settings":{"structure":{"headerTemplateId":"h1"}},"root":{}}`)
	out, err := MergeAppearanceIntoDocument(doc, nil)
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

func TestMergeStructureWithOverrideSemantics(t *testing.T) {
	theme := builder.StructureBindings{
		HeaderTemplateID: "theme-h",
		FooterTemplateID: "theme-f",
		SlotTemplates:    map[string]string{"announcement": "theme-a", "popup": "theme-p"},
	}
	stalePage := builder.StructureBindings{
		HeaderTemplateID: "custom-h-old",
		FooterTemplateID: "custom-f-old",
		SlotTemplates:    map[string]string{"announcement": "custom-a-old"},
	}
	ov := &builder.StructureOverride{
		HeaderTemplateID:       builder.StructureSlotHidden,
		FooterTemplateID:       "",
		AnnouncementTemplateID: "page-a-new",
		PopupTemplateID:        builder.StructureSlotHidden,
	}
	got := MergeStructureWithOverride(stalePage, theme, ov)
	if got.HeaderTemplateID != "" {
		t.Fatalf("页眉设为 none 时应清空生效绑定，实际 %q", got.HeaderTemplateID)
	}
	if got.FooterTemplateID != "theme-f" {
		t.Fatalf("页脚覆盖改回空串时应恢复跟随主题 默认，实际 %q", got.FooterTemplateID)
	}
	if got.SlotTemplates["announcement"] != "page-a-new" {
		t.Fatalf("公告条应切为单页指定模板，实际 %+v", got.SlotTemplates)
	}
	if _, exists := got.SlotTemplates["popup"]; exists {
		t.Fatalf("弹窗设为 none 时应从 SlotTemplates 移除，实际 %+v", got.SlotTemplates)
	}
}

func TestMergeAppearanceIntoDocumentPreservesEditorMetadata(t *testing.T) {
	doc := json.RawMessage(`{"editor":{"guides":{"desktop":[{"id":"g1","axis":"y","position":120},{"id":"g2","axis":"x","position":64}]}},"settings":{"layout":{"mode":"full"}},"root":[]}`)
	out, err := MergeAppearanceIntoDocument(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(out, &obj); err != nil {
		t.Fatal(err)
	}
	raw, ok := obj["editor"]
	if !ok {
		t.Fatalf("合并主题后顶层 editor 字段丢失: %s", out)
	}
	var editor struct {
		Guides map[string][]struct {
			ID       string  `json:"id"`
			Position float64 `json:"position"`
			Axis     string  `json:"axis"`
		} `json:"guides"`
	}
	if err := json.Unmarshal(raw, &editor); err != nil {
		t.Fatal(err)
	}
	guides := editor.Guides["desktop"]
	if len(guides) != 2 || guides[0].Position != 120 || guides[0].Axis != "y" || guides[1].Axis != "x" {
		t.Fatalf("画布参考线元数据被改写: %+v", editor)
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(obj["settings"], &settings); err != nil {
		t.Fatal(err)
	}
	if _, ok := settings["theme"]; !ok {
		t.Fatalf("settings.theme 未写入: %s", obj["settings"])
	}
}

func TestThemeOverrideWithoutSiteAppearance(t *testing.T) {
	doc := json.RawMessage(`{"settings":{"theme":{"colors":{"primary":"#112233"}},"themeOverride":{"colors":{"primary":"#665544"}}},"root":[]}`)
	for _, base := range []json.RawMessage{nil, json.RawMessage("null"), json.RawMessage("{}")} {
		out, err := MergeAppearanceIntoDocument(doc, base)
		if err != nil {
			t.Fatal(err)
		}
		var page struct {
			Settings struct{ Theme builder.ThemeSettings }
		}
		if err = json.Unmarshal(out, &page); err != nil || page.Settings.Theme.Colors.Primary != "#665544" {
			t.Fatalf("缺省外观丢失页面覆盖：%s %v", out, err)
		}
	}
	if _, err := MergeAppearanceIntoDocument(doc, json.RawMessage(`{"slotTemplates":42}`)); err == nil {
		t.Fatal("损坏的外观不可静默发布")
	}
}
