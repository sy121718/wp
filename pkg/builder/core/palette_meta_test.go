package core

import "testing"

func TestPaletteCategoriesAndMetadata(t *testing.T) {
	for _, cat := range []string{
		PaletteCategoryBasic, PaletteCategoryLayout, PaletteCategoryTypography, PaletteCategoryMedia,
		PaletteCategoryNavigation, PaletteCategoryForm, PaletteCategoryCommerce, PaletteCategoryContent,
		PaletteCategoryMarketing,
	} {
		if err := ValidatePaletteMeta("core.probe", struct {
			Text string `json:"text"`
		}{},
			PaletteMeta{Type: "core.probe", DisplayName: "探针", Category: cat, Icon: "layout", Keywords: []string{"probe", "探针"}}); err != nil {
			t.Errorf("分类 %q 应被接受: %v", cat, err)
		}
	}
	if err := ValidatePaletteMeta("core.probe", struct{}{}, PaletteMeta{Type: "core.probe", DisplayName: "探针", Category: "unknown"}); err == nil {
		t.Fatal("未知分类应拒绝")
	}
}
