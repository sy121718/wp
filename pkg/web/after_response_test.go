package web

import (
	"go_wp/pkg/facing"
	"net/http/httptest"
	"testing"
)

func TestAfterResponseDelayedResult(t *testing.T) {
	r := New(nil)
	var statuses []int
	r.JSON().POST("/write", func(c *Ctx) (any, error) {
		c.AfterResponse(func(status int) { statuses = append(statuses, status) })
		return nil, facing.WithStatus(facing.New("test"), 401)
	})
	r.GET("/other", func(c *Ctx) { c.AbortWithStatus(204) })
	for _, path := range []string{"/write", "/other"} {
		method := "POST"
		if path == "/other" {
			method = "GET"
		}
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, path, nil))
	}
	if len(statuses) != 1 || statuses[0] != 401 {
		t.Fatal(statuses)
	}
}
