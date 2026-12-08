package jet

import "testing"

// TestSlotKeyMapsPageSlots：页面实体的 SEO 元数据与本地化路径使用
// settings/seo/* 与 route/slug 路径，必须命中已有词条，不能退回显示原始路径。
func TestSlotKeyMapsPageSlots(t *testing.T) {
	cases := map[string]string{
		"settings/seo/title":       "slotSeoTitle",
		"settings/seo/description": "slotSeoDesc",
		"settings/seo/ogImage":     "slotSeoImg",
		"route/slug":               "slotSlug",
		"seo/title":                "slotSeoTitle",
		"slug":                     "slotSlug",
		"route":                    "slotRoute",
	}
	for path, want := range cases {
		if got := slotKey(path); got != want {
			t.Errorf("slotKey(%q) = %q，期望 %q", path, got, want)
		}
	}
}
