package templates

import (
	viewjet "go_wp/pkg/view/jet"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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

// 按生产语法展开正文、属性和控件参数取词，编译失败时不能回退到原始文本。
var groupFCallRe = regexp.MustCompile(`(?:^|[^.\w])t\s*\(\s*"([^"]+)"\s*,\s*("(?:[^"\\]|\\.)*")`)

func collectGroupFKeys(t *testing.T, name, source string, keys map[string]string) {
	t.Helper()
	src, err := viewjet.ExpandAdminSugar(name, source)
	if err != nil {
		t.Fatalf("%s 展开失败 %v", name, err)
	}
	for _, tag := range scanTemplateTags(stripJetComments(src)) {
		for _, m := range groupFCallRe.FindAllStringSubmatch(tag, -1) {
			key := m[1]
			fallback, err := strconv.Unquote(m[2])
			if err != nil {
				t.Fatalf("%s 兜底解析失败 %s %v", name, key, err)
			}
			if prev, ok := keys[key]; ok && prev != fallback {
				t.Errorf("同一 key 出现两种兜底文案：%s = %q / %q", key, prev, fallback)
			}
			keys[key] = fallback
		}
	}
}

func TestGroupFKeysIncludeNativeDirectives(t *testing.T) {
	keys := map[string]string{}
	collectGroupFKeys(t, "admin/probe.html", `{* {{t("ignored", "注释")}} *}
 <span t:title="attrKey|标题" t="textKey">正文</span>
 {{ t( "callKey" , "带普通引号\"的文案" ) }}<p>t("inert", "示例")</p>`, keys)
	if len(keys) != 3 || keys["attrKey"] != "标题" || keys["textKey"] != "正文" || keys["callKey"] != `带普通引号"的文案` {
		t.Fatalf("取词解析异常 %v", keys)
	}
}

func groupFTemplateKeys(t *testing.T) map[string]string {
	t.Helper()
	keys := make(map[string]string)
	for _, name := range groupFTemplates {
		raw, err := os.ReadFile(filepath.FromSlash(name))
		if err != nil {
			t.Fatalf("读取模板 %s 失败: %v", name, err)
		}
		collectGroupFKeys(t, name, string(raw), keys)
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
