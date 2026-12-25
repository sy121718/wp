package projecthttp

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
)

// themeSettingsFormTags 返回主题设置 DTO 的全部 form tag。
func themeSettingsFormTags(t *testing.T) map[string]bool {
	t.Helper()
	typ := reflect.TypeOf(projectdto.ThemeSettingsFormReq{})
	tags := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		tag := strings.Split(typ.Field(i).Tag.Get("form"), ",")[0]
		if tag == "" || tag == "-" {
			continue
		}
		tags[tag] = true
	}
	return tags
}

// themeSettingsOldPostFormKeys 是改造前处理器逐字读取的 44 个设计令牌键。
// 它们必须逐字出现在 DTO 的 form tag 里，否则该令牌会静默回落到内置默认。
var themeSettingsOldPostFormKeys = []string{
	"images.lazyLoad", "images.skeleton",
	"colors.primary", "colors.secondary", "colors.accent", "colors.success",
	"colors.warning", "colors.danger", "colors.text", "colors.heading",
	"colors.background", "colors.surface", "colors.border",
	"typography.heading.color", "typography.heading.weight", "typography.heading.size",
	"typography.heading.spacing", "typography.heading.font",
	"typography.body.color", "typography.body.size", "typography.body.line", "typography.body.font",
	"typography.link.color", "typography.link.hover", "typography.link.underline",
	"button.background", "button.color", "button.radius", "button.weight",
	"button.py", "button.px", "button.hoverBg", "button.hoverColor",
	"button.borderWidth", "button.borderStyle", "button.borderColor", "button.shadow",
	"surface.radius", "surface.borderWidth", "surface.borderColor", "surface.shadow",
	"motion.duration", "motion.easing", "motion.entrance",
}

func TestThemeSettingsDTOKeepsOriginalKeys(t *testing.T) {
	if len(themeSettingsOldPostFormKeys) != 44 {
		t.Fatalf("改造前的键表应恰好 44 个，实际 %d", len(themeSettingsOldPostFormKeys))
	}
	tags := themeSettingsFormTags(t)
	for _, key := range themeSettingsOldPostFormKeys {
		if !tags[key] {
			t.Errorf("原手工读取键 %q 没有出现在 ThemeSettingsFormReq 的 form tag 里", key)
		}
	}
}

// TestThemeSettingsFieldsMatchSharedJetPartial 证明主题字段定义来自共用 Jet partial，
// 且 partial 中每个静态 name 都在 ThemeSettingsFormReq 的 form tag 里。
func TestThemeSettingsFieldsMatchSharedJetPartial(t *testing.T) {
	raw, err := os.ReadFile("../../../../templates/workbench/theme_fields.html")
	if err != nil {
		t.Fatalf("读取共用主题字段 partial 失败: %v", err)
	}
	tags := themeSettingsFormTags(t)
	re := regexp.MustCompile(`name="([^"]+)"`)
	seen := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
		name := m[1]
		if name == "" || strings.Contains(name, "{{") {
			continue
		}
		seen[name] = true
		if !tags[name] {
			t.Errorf("共用主题字段 partial 的 name=%q 不在 ThemeSettingsFormReq 的 form tag 里", name)
		}
	}
	if len(seen) < 40 {
		t.Fatalf("共用主题字段 partial 字段过少（%d），可能未真正渲染静态字段", len(seen))
	}
}
