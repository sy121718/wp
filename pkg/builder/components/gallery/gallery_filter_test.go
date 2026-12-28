package gallery

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestGalleryFilterAndPolaroidEditorial(t *testing.T) {
	p := &Props{
		Mode:       LayoutGrid,
		ShowFilter: true,
		CardStyle:  "polaroid",
		Items: []Item{
			{URL: "/a.jpg", Alt: "a", Caption: "天台日落", Category: "场景"},
			{URL: "/b.jpg", Alt: "b", Caption: "夏日汽水", Category: "日常"},
			{URL: "/c.jpg", Alt: "c", Caption: "星海列车", Category: "场景"},
		},
	}
	if err := validateExtra(p, "gal-1"); err != nil {
		t.Fatalf("validateExtra failed: %v", err)
	}
	v, err := BuildView("gal-1", p, nil, nil)
	if err != nil {
		t.Fatalf("BuildView failed: %v", err)
	}
	if !v.ShowFilter || len(v.FilterCats) != 2 || v.FilterCats[0].Count != 2 || v.FilterCats[1].Count != 1 {
		t.Fatalf("unexpected filter cats: %+v", v.FilterCats)
	}
	if v.CardStyle != "polaroid" || !v.Items[0].HasFigure {
		t.Fatalf("polaroid should force figure for captioned item: %+v", v.Items[0])
	}
	attrs, _ := v.DeclareFeatures()
	hasFilter := false
	for _, a := range attrs {
		if a == "data-gallery-filter" {
			hasFilter = true
		}
	}
	if !hasFilter {
		t.Fatalf("expected data-gallery-filter feature, got %v", attrs)
	}

	b := core.NewCSSBuckets()
	CompileCSS("gal-1", p, b)
	css := b.LayeredCSS()
	if !strings.Contains(css, "sky-gal-filters") || !strings.Contains(css, "rotate: -1deg") {
		t.Fatalf("expected filter and polaroid CSS, got:\n%s", css)
	}

	// editorial 跨列循环
	pEd := &Props{
		Mode:      LayoutGrid,
		CardStyle: "editorial",
		Items: []Item{
			{URL: "/1.jpg"}, {URL: "/2.jpg"}, {URL: "/3.jpg"}, {URL: "/4.jpg"}, {URL: "/5.jpg"}, {URL: "/6.jpg"},
		},
	}
	vEd, err := BuildView("gal-ed", pEd, nil, nil)
	if err != nil {
		t.Fatalf("BuildView editorial failed: %v", err)
	}
	wantSpans := []string{"7", "5", "5", "7", "4", "8"}
	for i, w := range wantSpans {
		if vEd.Items[i].EditorialSpan != w {
			t.Fatalf("item %d span = %q, want %q", i, vEd.Items[i].EditorialSpan, w)
		}
	}
}
