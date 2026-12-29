package builder

import (
	json "go_wp/pkg/jsonx"
	"math"
	"testing"
)

func TestEditorMetadataValidationAndClone(t *testing.T) {
	valid := &EditorMetadata{SourceThemeID: "01e93ec9-d766-40fd-93ad-a5b373930795", ThemeTemplateIDs: []string{"7f1a11ee-ac86-485e-8b67-b33e747f7eea"}, Guides: map[string][]EditorGuide{"desktop": {{ID: "line", Axis: "x", Position: 120}}}}
	p := &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Editor: valid}
	for name, metadata := range map[string]*EditorMetadata{
		"template":  {ThemeTemplateIDs: []string{"invalid"}},
		"device":    {Guides: map[string][]EditorGuide{"watch": {{ID: "line", Axis: "x"}}}},
		"duplicate": {Guides: map[string][]EditorGuide{"desktop": {{ID: "a", Axis: "x"}, {ID: "a", Axis: "y"}}}},
		"axis":      {Guides: map[string][]EditorGuide{"mobile": {{ID: "a", Axis: "z"}}}},
		"range":     {Guides: map[string][]EditorGuide{"mobile": {{ID: "a", Axis: "x", Position: 1000001}}}},
		"finite":    {Guides: map[string][]EditorGuide{"mobile": {{ID: "a", Axis: "x", Position: math.Inf(1)}}}},
		"count":     {Guides: map[string][]EditorGuide{"desktop": make([]EditorGuide, 101)}},
	} {
		t.Run(name, func(t *testing.T) {
			bad := &Page{Settings: p.Settings, Editor: metadata}
			if ValidatePage(bad) == nil {
				t.Fatal("严格校验漏过非法参考线")
			}
			if _, err := ValidatePageTolerant(bad); err == nil {
				t.Fatal("宽容校验漏过非法参考线")
			}
		})
	}
	for name, copy := range map[string]*Page{"newIDs": ClonePageWithNewIDs(p), "defaults": func() *Page {
		n, e := ClonePageWithDefaults(p)
		if e != nil {
			t.Fatal(e)
		}
		return n
	}()} {
		t.Run(name, func(t *testing.T) {
			if copy.Editor.SourceThemeID != valid.SourceThemeID || len(copy.Editor.ThemeTemplateIDs) != 1 || copy.Editor.ThemeTemplateIDs[0] != valid.ThemeTemplateIDs[0] {
				t.Fatal("随主题导入的模板标识丢失")
			}
			copy.Editor.ThemeTemplateIDs[0] = "invalid"
			if valid.ThemeTemplateIDs[0] == "invalid" {
				t.Fatal("克隆不能复用已导入的模板切片")
			}
			copy.Editor.Guides["desktop"][0].Position = 321
			copy.Editor.Guides["mobile"] = []EditorGuide{{ID: "m", Axis: "y"}}
			if p.Editor.Guides["desktop"][0].Position != 120 || len(p.Editor.Guides) != 1 {
				t.Fatal("参考线克隆共享可变成员")
			}
		})
	}
	raw, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	parsed, e := ParsePage(raw)
	if e != nil {
		t.Fatal(e)
	}
	if parsed.Editor.Guides["desktop"][0].Position != 120 {
		t.Fatal("保存重编码丢失参考线")
	}

}
