package middleware

import (
	"go_wp/pkg/web"
	"net/http/httptest"
	"testing"
)

func TestHTTPIdempotencyCapturesReturnedJSON(t *testing.T) {
	store := newMemIdemStore()
	r := web.New(nil)
	calls := 0
	r.Group("/api/v1", withUserID(7), HTTPIdempotencyMiddleware(store, true)).JSON().POST("/items", func(c *web.Ctx) (any, error) {
		calls++
		return "saved", nil
	})
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/api/v1/items", nil)
		req.Header.Set(IdempotencyKeyHeader, "key")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != 200 || (rec.Header().Get(HeaderIdempotencyReplayed) == "true") != (i == 1) || calls != 1 {
			t.Fatalf("第 %d 次请求未按预期回放，执行 %d 次，响应 %d %s", i+1, calls, rec.Code, rec.Body.String())
		}
	}
}
