package feature

import (
	"net/http/httptest"
	"strings"
	"testing"

	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	presentationservice "go_wp/internal/module/presentation/service"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestPublishTargetDatabaseFailureKeeps500(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if err := db.Exec("ALTER TABLE site_publish_targets RENAME TO missing_targets").Error; err != nil {
		t.Fatal(err)
	}
	handler := presentationhttp.NewPublishTargetHandle(presentationservice.NewPublishTargetService(db))
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	group := router.Group("/api/presentation/targets").Scene("presentation").JSON()
	group.POST("/set", handler.Set)
	group.POST("/replace", handler.Replace)
	group.GET("/list", handler.ListByEntity)
	const project = "4313d655-fbb2-43c8-857f-edbeb8e9384e"
	const entity = "b200a83e-75ec-4cb0-91ea-e1aa2192a402"
	const base = `{"projectId":"` + project + `","entityType":"page","entityId":"` + entity + `"`
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "set", base + `,"siteId":"5b3510de-092e-4903-a224-690a82b1dcdd","enabled":true}`, 500},
		{"POST", "replace", base + `,"targetSiteIds":[]}`, 500},
		{"GET", "list?projectId=" + project + "&entityType=page&entityId=" + entity, "", 500},
		{"GET", "list?projectId=invalid&entityType=page&entityId=" + entity, "", 400},
	} {
		req := httptest.NewRequest(tc.method, "/api/presentation/targets/"+tc.path, strings.NewReader(tc.body))
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != tc.status || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "site_publish_targets") {
			t.Errorf("%s 应返回受控 %d，实际 %d %s", tc.path, tc.status, rec.Code, body)
		}
	}
}
