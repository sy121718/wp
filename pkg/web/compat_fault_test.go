package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompatJSONMarshalFailureWrites500FallbackAndRecordsError(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	c := NewContext(rec, req)

	c.JSON(http.StatusOK, map[string]any{"bad": make(chan int)})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("序列化失败应返回 500，实际 %d", rec.Code)
	}
	if len(c.Errors()) == 0 {
		t.Fatalf("序列化失败应写入 c.Errors()")
	}
}
