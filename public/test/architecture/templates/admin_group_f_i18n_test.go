package templates

import (
	viewjet "go_wp/pkg/view/jet"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var groupFTemplates = []string{
	"admin/dashboard.html",
	"admin/login.html",
	"admin/system/administrators.html",
	"admin/system/roles.html",
	"admin/system/menus.html",

	"admin/system/i18n.html",
	"admin/system/i18n_form.html",
	"admin/masterdata/masterdata_changes.html",
	"admin/system/datarules.html",
	"admin/system/drawers/datarule_form.html",

	"admin/system/drawers/role_form.html",
	"admin/system/drawers/menu_form.html",
	"admin/system/components/datarule_config_editor.html",
}

// 取词只认执行期 t(...)；旧数据键与 tr/tf/tn 别名已退役。
// 只认后两种会让改用全局 t 的模板被判成「词条与模板失去同步」。
var groupFCallRe = regexp.MustCompile(`(?:\.\["t"\]|\bt(?:r|f|n)?)\("([^"]+)",\s*"((?:[^"\\]|\\.)*)"`)

func groupFTemplateKeys(t *testing.T) map[string]string {
	t.Helper()
	keys := make(map[string]string)
	for _, name := range groupFTemplates {
		raw, err := os.ReadFile(filepath.FromSlash(name))
		if err != nil {
			t.Fatalf("读取模板 %s 失败: %v", name, err)
		}
		src := string(raw)
		if expanded, serr := viewjet.ExpandAdminSugar(name, src); serr == nil {
			src = expanded
		}
		for _, m := range groupFCallRe.FindAllStringSubmatch(src, -1) {
			key, fallback := m[1], m[2]
			if prev, ok := keys[key]; ok && prev != fallback {
				t.Errorf("同一 key 出现两种兜底文案：%s = %q / %q", key, prev, fallback)
			}
			keys[key] = fallback
		}
	}
	if len(keys) == 0 {
		t.Fatal("未从本批模板提取到任何 t() 调用（模板清单或正则过时）")
	}
	return keys
}

func groupFSeedLangs(t *testing.T) map[string]map[string]bool {
	t.Helper()
	return seedLangPairs(t)
}

func TestGroupFI18nTemplateKeysMatchSeed(t *testing.T) {
	keys := groupFTemplateKeys(t)
	seeded := groupFSeedLangs(t)

	for key := range keys {
		langs := seeded[key]
		if langs == nil {
			t.Errorf("模板取词 %q 在出厂词库里没有 seed（英文界面会回落中文）", key)
			continue
		}
		if !langs["zh-CN"] || !langs["en-US"] {
			t.Errorf("词条 %q 语言不成对：zh-CN=%v en-US=%v", key, langs["zh-CN"], langs["en-US"])
		}
	}
}

func TestGroupFI18nFallbacksArePlainText(t *testing.T) {
	for key, fallback := range groupFTemplateKeys(t) {
		if i := strings.IndexAny(fallback, "<>"); i >= 0 {
			t.Errorf("兜底文案含标签字符 %q：%s = %q", string(fallback[i]), key, fallback)
		}
		if strings.Contains(fallback, "|raw") || strings.Contains(fallback, "| raw") {
			t.Errorf("兜底文案出现 raw 过滤器痕迹：%s = %q", key, fallback)
		}
	}
}
