package l10nservice

import (
	"context"
	"errors"
	"testing"
)

func TestLocalesErrorPropagatesThroughLocalesOfAndEditFacts(t *testing.T) {
	sentinel := errors.New("locales boom")
	svc := New(Deps{
		Locales: func(context.Context, string) ([]string, string, error) {
			return nil, "", sentinel
		},
	})

	if _, _, err := svc.LocalesOf(context.Background(), "proj-1"); !errors.Is(err, sentinel) {
		t.Fatalf("LocalesOf 应透传错误，实际 %v", err)
	}
	if _, err := svc.EditFacts(context.Background(), "proj-1", "page", "1", "en-US"); !errors.Is(err, sentinel) {
		t.Fatalf("EditFacts 应透传 Locales 错误，实际 %v", err)
	}
	if _, err := svc.translationLangs(context.Background(), "proj-1"); !errors.Is(err, sentinel) {
		t.Fatalf("translationLangs 应透传 Locales 错误，实际 %v", err)
	}
}
