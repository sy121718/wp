package projectservice

import (
	"bytes"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/builder/designreset"
	json "go_wp/pkg/jsonx"
)

func TestSiteThemeDesignOptions(t *testing.T) {
	for _, bad := range []struct {
		mode   string
		groups []string
	}{
		{"invalid", nil}, {"", []string{"colors"}}, {"source", []string{"css"}},
		{"custom", nil}, {"custom", []string{"products"}}, {"theme", []string{"layout"}},
	} {
		if _, err := importDesignOptions(bad.mode, bad.groups); err == nil {
			t.Errorf("接受无效设计策略 %q %v", bad.mode, bad.groups)
		}
	}
}

func TestSiteThemeDesignModes(t *testing.T) {
	const source = `{"settings":{"layout":{"mode":"full"}},"editor":{"designOrigins":{"fake":"ai:fake"}},"root":[{"id":"body","type":"core.text","props":{"text":"保留内容","advanced":{"backgroundColor":{"desktop":"#654321","mobile":"#432100"},"width":{"desktop":"12px"},"interaction":{"entrance":"fade-in-up"}}}}]}`
	for _, c := range []struct {
		name                  string
		groups                []string
		color, motion, sizing bool
	}{
		{"", nil, true, true, true},
		{"source", nil, true, true, true},
		{"motion", nil, true, false, true},
		{"theme", nil, false, false, true},
		{"structure", nil, false, false, false},
		{"custom", []string{"colors"}, false, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := &projectdto.SiteThemeInstallReq{
				DesignMode: c.name, DesignGroups: c.groups,
				Settings:  json.RawMessage(`{"headerTemplateId":"header","colors":{"primary":"#123456"},"motion":{"scrollProgress":"top-bar"}}`),
				Templates: []projectdto.ThemeTemplateDraft{{Key: "header", DraftDocument: json.RawMessage(source)}},
				Pages:     []projectdto.ThemePageDraft{{Key: "home", DraftDocument: json.RawMessage(source)}},
			}
			plan, err := prepareSiteTheme(req)
			if err != nil {
				t.Fatal(err)
			}
			page := plan.pages[0].DraftDocument
			has := func(raw []byte, key string, want bool) {
				t.Helper()
				if bytes.Contains(raw, []byte(key)) != want {
					t.Fatalf("期望 %q 存在=%v，实际 %s", key, want, raw)
				}
			}
			has(plan.settings, "#123456", true)
			has(plan.settings, "top-bar", true)
			has(page, "#123456", c.color)
			has(page, "top-bar", c.motion)
			has(page, plan.ids.Templates["header"], true)
			for _, doc := range []json.RawMessage{page, plan.templates[0].DraftDocument} {
				has(doc, "保留内容", true)
				has(doc, "#654321", c.color)
				has(doc, "fade-in-up", c.motion)
				has(doc, "#432100", c.sizing)
				has(doc, "12px", c.sizing)
				has(doc, "ai:fake", false)
				has(doc, "import:", c.sizing)
				if c.name == "source" {
					_, report, err := designreset.Apply(doc, designreset.Options{Mode: "smart", ImportedOnly: true})
					if err != nil || report.Changed == 0 || report.Unknown != 0 {
						t.Fatalf("清洗来源错误 %+v %v", report, err)
					}
				}
			}
			if string(req.Pages[0].DraftDocument) != source || string(req.Templates[0].DraftDocument) != source {
				t.Fatal("导入改写了原始文件")
			}
		})
	}
}
