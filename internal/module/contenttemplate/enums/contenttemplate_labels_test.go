package contenttemplateenums

import "testing"

func TestEntityTypeLabelPairs(t *testing.T) {
	cases := []struct {
		entityType, key, fallback string
	}{
		{"header", "tplEntityHeader", "页眉（结构模板）"},
		{"footer", "tplEntityFooter", "页脚（结构模板）"},
		{"product", "tplEntityProd", "商品详情"},
		{"article", "tplEntityArt", "文章详情"},
		{"category", "tplEntityCat", "分类归档"},
		{"tag", "tplEntityTag", "标签归档"},
		{"brand", "tplEntityBrand", "品牌归档"},

		{"carousel", "", "carousel"},
	}
	for _, tc := range cases {
		got := EntityTypeLabel(tc.entityType)
		if got.Key != tc.key || got.Fallback != tc.fallback {
			t.Errorf("EntityTypeLabel(%q) = (%q, %q)，期望 (%q, %q)",
				tc.entityType, got.Key, got.Fallback, tc.key, tc.fallback)
		}
	}
}

func TestTemplateRoleLabelPairs(t *testing.T) {
	cases := []struct {
		role, key, fallback string
	}{
		{"archive", "tplRoleArchive", "归档页"},
		{"detail", "tplRoleDetail", "详情页"},

		{"", "tplRoleDetail", "详情页"},
		{"zzbogus", "", "zzbogus"},
	}
	for _, tc := range cases {
		got := TemplateRoleLabel(tc.role)
		if got.Key != tc.key || got.Fallback != tc.fallback {
			t.Errorf("TemplateRoleLabel(%q) = (%q, %q)，期望 (%q, %q)",
				tc.role, got.Key, got.Fallback, tc.key, tc.fallback)
		}
	}
}

func TestSlotLabelPairs(t *testing.T) {
	for _, tc := range []struct {
		got           LabelPair
		key, fallback string
	}{
		{LabelSlotHeader, "tplSlotHeader", "页眉"},
		{LabelSlotFooter, "tplSlotFooter", "页脚"},
	} {
		if tc.got.Key != tc.key || tc.got.Fallback != tc.fallback {
			t.Errorf("槽位标签 = (%q, %q)，期望 (%q, %q)",
				tc.got.Key, tc.got.Fallback, tc.key, tc.fallback)
		}
	}
}
