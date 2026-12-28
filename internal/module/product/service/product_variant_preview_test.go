package productservice

import (
	"testing"

	productdto "go_wp/internal/module/product/dto"
)

func TestOptionKeySeparatorsAndOrder(t *testing.T) {
	single := optionKey([]optionPair{{Key: "a", Value: "b&c=d"}})
	pair := optionKey([]optionPair{{Key: "a", Value: "b"}, {Key: "c", Value: "d"}})
	reverse := optionKey([]optionPair{{Key: "c", Value: "d"}, {Key: "a", Value: "b"}})
	if single == pair || pair != reverse {
		t.Fatalf("规格身份冲突或受顺序影响 %q %q %q", single, pair, reverse)
	}
}

func TestVariantPreviewRejectsIncompleteSnapshot(t *testing.T) {
	svc := new(Service)
	for _, req := range []*productdto.PreviewVariantReq{
		{ProductID: "p", Mode: "clear"},
		{ProductID: "p", Mode: "sync", SKUCodes: []string{"A"}},
		{ProductID: "p", Mode: "reset", OptionValues: []string{"{}"}},
	} {
		if _, err := svc.PreviewVariantCombinations(t.Context(), req); err == nil {
			t.Fatalf("未拒绝非法模式或错位的快照 %+v", req)
		}
	}
}
