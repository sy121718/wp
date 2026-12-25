package templates

import (
	"strings"
	"testing"
)

func TestAdminEmptyActionI18nKeysSeeded(t *testing.T) {

	wantKeys := map[string]string{
		"rolePermNilAct":  "grant_menu_tree.html",
		"trfGoOverview":   "seo.html",
		"trfGoPages":      "traffic/overview.html",
		"mlRunTimeTry":    "mail_automation_run.html",
		"mlCampEmptyAct":  "mail_campaign.html",
		"redirNilAction":  "page_redirects.html",
		"redirPickPrjTtl": "page_redirects.html",
		"redirPickPrjAct": "page_redirects.html",
		"mlCtsEmptyClear": "mail_contacts.html",
	}

	langs := seedLangPairs(t)

	for key, tpl := range wantKeys {
		got := langs[key]
		if got == nil {
			t.Errorf("词条 %q 不在 public/schema 里：英文界面上会一直显示中文", key)
			continue
		}
		if !got["zh-CN"] || !got["en-US"] {
			t.Errorf("词条 %q 语言不成对：zh-CN=%v en-US=%v", key, got["zh-CN"], got["en-US"])
		}

		body := adminTemplateSource(t, tpl)
		if !strings.Contains(body, `"`+key+`"`) {
			t.Errorf("词条 %q 在 %s 里没有取词点（词条与模板失去同步）", key, tpl)
		}
	}
}
