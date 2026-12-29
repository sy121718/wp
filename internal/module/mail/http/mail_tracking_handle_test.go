package mailhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/web"
)

type trackingRouteStub struct {
}

func (trackingRouteStub) ParseTrackToken(string) (maildto.TrackPayload, error) {
	return maildto.TrackPayload{Purpose: maildto.TrackPurposeClick, URL: "https://example.com/shop"}, nil
}

func (trackingRouteStub) RecordClickEvent(context.Context, maildto.TrackPayload, string, string) {}

func TestMailTrackingCachePolicy(t *testing.T) {
	r := web.New(nil)
	track := trackingRouteStub{}
	setupMailTrackingRoutes(r, &trackingHandle{parseTrackToken: track.ParseTrackToken, recordClickEvent: track.RecordClickEvent, unsubscribeByToken: track.UnsubscribeByToken})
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

func TestMailUnsubscribePreferenceAndExportCachePolicy(t *testing.T) {
	r := web.New(nil)
	track := trackingRouteStub{}
	setupMailTrackingRoutes(r, &trackingHandle{parseTrackToken: track.ParseTrackToken, recordClickEvent: track.RecordClickEvent, unsubscribeByToken: track.UnsubscribeByToken})
	pref := preferenceRouteStub{}
	setupMailPreferenceRoutes(r, &preferenceHandle{preferenceCenter: pref.PreferenceCenter, updatePreferences: pref.UpdatePreferences, confirmDoubleOptIn: pref.ConfirmDoubleOptIn})
	api := r.Group("/api")
	setupMailRoutes(api, nil)
	// 验证退订、偏好与确认路由在限流/处理之前已声明 no-store。
	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodGet, "/_t/u/tok"},
		{http.MethodPost, "/_t/u/tok"},
		{http.MethodGet, "/_t/p/tok"},
		{http.MethodPost, "/_t/p/tok"},
		{http.MethodPost, "/_t/p"},
		{http.MethodGet, "/_t/v/tok"},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if got := rec.Result().Header.Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s %s Cache-Control = %q，期望 no-store（status=%d）", tc.method, tc.path, got, rec.Code)
		}
	}

	// 验证 GDPR 联系人导出路由声明 private, no-store（走真实路由注册）。
	exportRouter := web.New(nil)
	setupMailRoutes(exportRouter.Group("/api"), &mailservice.Service{})
	rec := httptest.NewRecorder()
	exportRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mail/contact/export", nil))
	if got := rec.Result().Header.Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("GET /api/mail/contact/export Cache-Control = %q，期望 private, no-store（status=%d）", got, rec.Code)
	}
}

type preferenceRouteStub struct {
}

func (preferenceRouteStub) PreferenceCenter(context.Context, string) (*maildto.PreferenceCenterView, error) {
	return &maildto.PreferenceCenterView{}, nil
}

func (preferenceRouteStub) UpdatePreferences(context.Context, string, []uint64, string) error {
	return nil
}

func (preferenceRouteStub) ConfirmDoubleOptIn(context.Context, string) (string, error) {
	return "user@example.com", nil
}

func (trackingRouteStub) UnsubscribeByToken(context.Context, string, string, string) (string, error) {
	return "user@example.com", nil
}
