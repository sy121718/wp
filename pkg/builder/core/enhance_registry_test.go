package core

import "testing"

func TestEnhanceBlockOwnership(t *testing.T) {
	b := EnhanceBlock{Fns: []string{"initExample"}, Feats: []string{"data-example"}, Source: "function initExample(){}"}
	blocks := appendEnhanceBlock(nil, b)
	b.Fns[0], b.Feats[0] = "modified", "data-other"
	if blocks[0].Fns[0] != "initExample" || blocks[0].Feats[0] != "data-example" {
		t.Fatal("调用方能改写已登记的增强")
	}
	for _, tc := range []struct {
		name       string
		fns, feats []string
	}{
		{"跨块重复", []string{"initExample"}, b.Feats},
		{"块内重复", []string{"one", "one"}, b.Feats},
		{"非法函数", []string{"one()"}, b.Feats},
		{"非法选择器", b.Fns, []string{"data-x],div["}},
		{"重复特征", b.Fns, []string{"data-x", "data-x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("登记未拒绝非法输入")
				}
			}()
			appendEnhanceBlock(blocks, EnhanceBlock{Fns: tc.fns, Feats: tc.feats, Source: b.Source})
		})
	}
}
