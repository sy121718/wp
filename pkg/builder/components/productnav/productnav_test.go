package productnav

import "testing"

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

func TestBuildViewCurrentProductNav(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCurrent, HomeLabel: "商城", ShowThumbs: true}, stubContent{
		"product.name":         "HiFi 耳机",
		"product.categoryName": "音频",
		"product.prevProduct":  `{"title":"A1","url":"/products/a1","thumb":"/a1.jpg"}`,
		"product.nextProduct":  `{"title":"A2","url":"/products/a2"}`,
	})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if v.HomeLabel != "商城" || v.Category != "音频" || !v.HasPrev || v.Prev.Thumb != "/a1.jpg" || !v.HasNext {
		t.Fatalf("商品面包屑导航解析异常: %+v", v)
	}
}
