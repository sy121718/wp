package pipeline

import (
	"context"
	"errors"
	"testing"

	"go_wp/internal/builder/commerceport"
)

type stubCollectionResolver struct {
	calls int
	items []map[string]any
	err   error
}

func (s *stubCollectionResolver) ResolveCollection(_ context.Context, _ string, _ map[string]string) ([]map[string]any, error) {
	s.calls++
	return s.items, s.err
}

func TestCollectionMuxDoesNotFallbackAcrossSources(t *testing.T) {
	wantProductErr := errors.New("product store down")
	wantPrimaryErr := errors.New("content store down")

	primary := &stubCollectionResolver{items: []map[string]any{{"id": "a1"}}, err: wantPrimaryErr}
	product := &stubCollectionResolver{items: []map[string]any{{"id": "p1"}}, err: wantProductErr}
	mux := NewCollectionMux(primary, product)

	if _, err := mux.ResolveCollection(context.Background(), commerceport.CollectionSourceProduct, nil); !errors.Is(err, wantProductErr) {
		t.Fatalf("商品集合错误应原样返回，实际 %v", err)
	}
	if primary.calls != 0 || product.calls != 1 {
		t.Fatalf("商品集合报错不应回退到 primary：primary=%d product=%d", primary.calls, product.calls)
	}

	primary.calls, product.calls = 0, 0
	if _, err := mux.ResolveCollection(context.Background(), "content:article", nil); !errors.Is(err, wantPrimaryErr) {
		t.Fatalf("内容集合错误应原样返回，实际 %v", err)
	}
	if primary.calls != 1 || product.calls != 0 {
		t.Fatalf("内容集合报错不应回退到 product：primary=%d product=%d", primary.calls, product.calls)
	}
}
