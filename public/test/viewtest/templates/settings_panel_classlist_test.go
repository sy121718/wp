package templates

import (
	jet "go_wp/pkg/view/engine"
	"strings"
	"testing"
)

type t61SegOption struct {
	ID   string
	Name string
}

type t61ThemeOverride struct {
	Label    string
	LabelKey string
	Path     string
	Value    string
}

// t61Settings 镜像 projectdto.SettingsViewResp 的字段与类型（测试夹具不复用业务包）。
type t61Settings struct {
	LayoutMode        string
	MainLandmark      bool
	SEOTitle          string
	SEODescription    string
	FocusKeyword      string
	Canonical         string
	OGImage           string
	SchemaType        string
	RobotsIndex       string
	RobotsFollow      string
	SecondaryKeywords string
	Intent            string

	AccessType        string
	AccessPasswordSet bool
	AccessHash        string
	AccessError       string

	ShowStructureOverrides bool
	HeaderOverride         string
	FooterOverride         string
	AnnouncementOverride   string
	PopupOverride          string
	HeaderOverlapOverride  string
	HeaderStickyOverride   string

	ThemeHeaderName       string
	ThemeFooterName       string
	ThemeAnnouncementName string
	ThemePopupName        string

	HeaderOptions       []t61SegOption
	FooterOptions       []t61SegOption
	AnnouncementOptions []t61SegOption
	PopupOptions        []t61SegOption

	IsHeaderTemplate      bool
	HeaderOverlap         bool
	HeaderStickyMode      string
	HeaderStickyBg        string
	HeaderStickyTextColor string
	HeaderStickyBlur      bool
	HeaderStickyShadow    bool
	HeaderScrollThreshold int

	ThemeOverrides []t61ThemeOverride
}

// settingsPanelVariantOff 走每组第一项（默认值）分支。
func settingsPanelVariantOff() t61Settings {
	return t61Settings{ShowStructureOverrides: true, IsHeaderTemplate: true}
}

// settingsPanelVariantOn 走每组非默认项分支，覆盖「is-active 出现」的那一侧。
func settingsPanelVariantOn() t61Settings {
	return t61Settings{
		LayoutMode:             "boxed",
		MainLandmark:           true,
		SEOTitle:               "标题",
		SEODescription:         "描述",
		FocusKeyword:           "kw",
		Canonical:              "https://x.test/",
		OGImage:                "/og.png",
		SchemaType:             "article",
		RobotsIndex:            "noindex",
		RobotsFollow:           "nofollow",
		SecondaryKeywords:      "a b",
		Intent:                 "local",
		AccessType:             "password",
		AccessPasswordSet:      true,
		ShowStructureOverrides: true,
		HeaderOverride:         "none",
		FooterOverride:         "none",
		AnnouncementOverride:   "none",
		PopupOverride:          "none",
		HeaderOverlapOverride:  "on",
		HeaderStickyOverride:   "smart",
		ThemeHeaderName:        "默认页眉",
		ThemeFooterName:        "默认页脚",
		ThemeAnnouncementName:  "默认公告",
		ThemePopupName:         "默认弹窗",
		HeaderOptions:          []t61SegOption{{ID: "h1", Name: "页眉一"}},
		FooterOptions:          []t61SegOption{{ID: "f1", Name: "页脚一"}},
		AnnouncementOptions:    []t61SegOption{{ID: "a1", Name: "公告一"}},
		PopupOptions:           []t61SegOption{{ID: "p1", Name: "弹窗一"}},
		IsHeaderTemplate:       true,
		HeaderOverlap:          true,
		HeaderStickyMode:       "stick",
		HeaderStickyBg:         "#ffffff",
		HeaderStickyTextColor:  "#111827",
		HeaderStickyBlur:       true,
		HeaderStickyShadow:     true,
		HeaderScrollThreshold:  120,
		ThemeOverrides:         []t61ThemeOverride{{Label: "主色", Path: "theme.color.primary", Value: "#000000"}},
	}
}

func renderSettingsPanel(t *testing.T, s t61Settings) string {
	t.Helper()
	out, err := render(t, newAdminTestSet(), "workbench/settings_panel", map[string]any{"Settings": s})
	if err != nil {
		t.Fatalf("渲染设置面板失败：%v", err)
	}
	return out
}

func TestSettingsPanelStructureSelections(t *testing.T) {
	s := settingsPanelVariantOn()
	s.HeaderOverride = ""
	s.FooterOverride = "f1"
	s.AnnouncementOverride = "a1"
	out := renderSettingsPanel(t, s)
	for id, value := range map[string]string{"header": "", "footer": "f1", "ann": "a1", "popup": "none"} {
		_, tail, found := strings.Cut(out, `id="wb-ov-`+id+`"`)
		group, _, closed := strings.Cut(tail, "</select>")
		if !found || !closed || strings.Count(group, " selected") != 1 || !strings.Contains(group, `value="`+value+`" selected`) {
			t.Errorf("结构模板 %s 应仅选中 %q，实际为 %s", id, value, group)
		}
	}
}

// settingsSegBtnClasses 按出现顺序抽出具名 seg-btn 按钮的 class 属性值。
func settingsSegBtnClasses(html string) []string {
	var out []string
	const prefix = `class="wb-seg-btn`
	for i := 0; ; {
		j := strings.Index(html[i:], prefix)
		if j < 0 {
			return out
		}
		start := i + j + len(`class="`)
		end := strings.Index(html[start:], `"`)
		if end < 0 {
			return out
		}
		out = append(out, html[start:start+end])
		i = start + end + 1
	}
}

// 改造前实测的 class 序列（两套夹具，逐字节）。
var (
	t61SegBtnGoldenOff = []string{
		"wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn", "wb-seg-btn", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
	}
	t61SegBtnGoldenOn = []string{
		"wb-seg-btn", "wb-seg-btn is-active",
		"wb-seg-btn", "wb-seg-btn is-active",
		"wb-seg-btn", "wb-seg-btn", "wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn", "wb-seg-btn is-active",
		"wb-seg-btn", "wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn", "wb-seg-btn is-active", "wb-seg-btn", "wb-seg-btn is-active",
		"wb-seg-btn", "wb-seg-btn", "wb-seg-btn is-active",
		"wb-seg-btn", "wb-seg-btn", "wb-seg-btn", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
		"wb-seg-btn is-active", "wb-seg-btn",
		"wb-seg-btn", "wb-seg-btn is-active",
		"wb-seg-btn", "wb-seg-btn is-active",
	}
)

func TestT61SettingsPanelSegBtnClassListEquivalent(t *testing.T) {
	for _, c := range []struct {
		name string
		s    t61Settings
		want []string
	}{
		{"默认值分支", settingsPanelVariantOff(), t61SegBtnGoldenOff},
		{"非默认值分支", settingsPanelVariantOn(), t61SegBtnGoldenOn},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := settingsSegBtnClasses(renderSettingsPanel(t, c.s))
			if len(got) != len(c.want) {
				t.Fatalf("seg-btn 数量应为 %d（36 个分段按钮一个都不能少），实际 %d", len(c.want), len(got))
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("第 %d 个 seg-btn 的 class 不等价：期望 %q，实际 %q", i+1, c.want[i], got[i])
				}
			}
		})
	}
}

// TestT61SettingsPanelSegBtnKeepsAttributes 比对整段开标签：classList 只该改 class，
// 不该动 data-wb-setting / data-wb-value / data-wb-kind 或元素顺序。
func TestT61SettingsPanelSegBtnKeepsAttributes(t *testing.T) {
	for _, c := range []struct {
		name string
		s    t61Settings
		want []string
	}{
		{"默认值分支", settingsPanelVariantOff(), []string{
			`<button type="button" class="wb-seg-btn" data-wb-setting="settings.layout.mode" data-wb-value="full">`,
			`<button type="button" class="wb-seg-btn" data-wb-setting="settings.headerBehavior.stickyBlur" data-wb-kind="bool" data-wb-value="true">`,
			`<button type="button" class="wb-seg-btn is-active" data-wb-setting="settings.seo.schemaType" data-wb-value="">`,
		}},
		{"非默认值分支", settingsPanelVariantOn(), []string{
			`<button type="button" class="wb-seg-btn is-active" data-wb-setting="settings.layout.mode" data-wb-value="boxed">`,
			`<button type="button" class="wb-seg-btn is-active" data-wb-setting="settings.headerBehavior.stickyBlur" data-wb-kind="bool" data-wb-value="true">`,
			`<button type="button" class="wb-seg-btn" data-wb-setting="settings.seo.schemaType" data-wb-value="">`,
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			html := renderSettingsPanel(t, c.s)
			for _, want := range c.want {
				if !strings.Contains(html, want) {
					t.Errorf("缺少逐字节等价的开标签：%s", want)
				}
			}
			// 条件 class 一个都不许留在片段里（36 处全部走 classList）。
			if n := strings.Count(html, "wb-seg-btn"); n != 36 {
				t.Errorf("seg-btn 应渲染 36 个，实际 %d", n)
			}
		})
	}
}

// TestT61ClassListEquivalentToConditionalAppend 把被改模板的 (骨架类, 追加类) 组合
// 逐个渲染两遍：旧写法 `base{{if C}} extra{{end}}` 与新写法 classList 必须同字节。
func TestT61ClassListEquivalentToConditionalAppend(t *testing.T) {
	pairs := []struct{ base, extra string }{
		{"wb-seg-btn", "is-active"},          // workbench/settings_panel.html（36 处）
		{"btn btn-sm", "btn-primary"},        // admin/order/aftersales.html、admin/order/order_pending.html
		{"gran-btn", "is-active"},            // admin/dashboard.html
		{"trend-bar", "is-zero"},             // admin/dashboard.html
		{"badge badge-success", "is-active"}, // admin/order/orders.html
		{"badge badge-mute", "is-active"},    // admin/order/orders.html
	}
	for _, p := range pairs {
		for _, cond := range []bool{true, false} {
			vars := jet.VarMap{}
			vars.Set("Cond", cond)
			want := `<i class="` + p.base + `"></i>`
			if cond {
				want = `<i class="` + p.base + ` ` + p.extra + `"></i>`
			}
			old := mustRender(t, `<i class="`+p.base+`{{if Cond}} `+p.extra+`{{end}}"></i>`, vars)
			newer := mustRender(t, `<i class="{{ classList("`+p.base+`", "`+p.extra+`", Cond) }}"></i>`, vars)
			if old != want {
				t.Errorf("%s + %s（cond=%v）旧写法已偏离期望 %q，实际 %q", p.base, p.extra, cond, want, old)
			}
			if newer != old {
				t.Errorf("%s + %s（cond=%v）不等价：旧 %q，新 %q", p.base, p.extra, cond, old, newer)
			}
		}
	}
}
