package mailhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/web"
)

type trackingRouteStub struct {
	mailcontract.TrackingService
}

func (trackingRouteStub) ParseTrackToken(string) (maildto.TrackPayload, error) {
	return maildto.TrackPayload{Purpose: maildto.TrackPurposeClick, URL: "https://example.com/shop"}, nil
}

func (trackingRouteStub) RecordClickEvent(context.Context, maildto.TrackPayload, string, string) {}

func TestMailTrackingCachePolicy(t *testing.T) {
	r := web.New(nil)
	setupMailTrackingRoutes(r, trackingRouteStub{})
	for _, tc := range []struct {
		path  string
		code  int
		cache string
	}{
		{"/_t/o/click.gif", http.StatusOK, "no-store, no-cache, must-revalidate, private"},
		{"/_t/c/click", http.StatusFound, ""},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.code || rec.Result().Header.Get("Cache-Control") != tc.cache {
			t.Fatalf("%s 实际响应 %d %v", tc.path, rec.Code, rec.Result().Header)
		}
	}
}
