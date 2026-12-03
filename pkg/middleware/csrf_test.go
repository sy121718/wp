package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type fixedCSRFStore struct{ token string }

func (s *fixedCSRFStore) Get(*gin.Context) string             { return s.token }
func (s *fixedCSRFStore) Save(_ *gin.Context, t string) error { s.token = t; return nil }

type failOnReadBody struct{ read bool }

func (b *failOnReadBody) Read([]byte) (int, error) {
	b.read = true
	return 0, io.EOF
}
func (b *failOnReadBody) Close() error { return nil }

func TestCSRFSkipsBodyParseForNonFormRequestsWithoutHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &fixedCSRFStore{token: "tok-123"}
	engine := gin.New()
	engine.POST("/json", CSRFMiddleware(store), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	engine.POST("/form", CSRFMiddleware(store), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	probe := &failOnReadBody{}
	reqJSON := httptest.NewRequest(http.MethodPost, "/json", probe)
	reqJSON.Header.Set("Content-Type", "application/json")
	recJSON := httptest.NewRecorder()
	engine.ServeHTTP(recJSON, reqJSON)
	if recJSON.Code != http.StatusForbidden {
		t.Fatalf("缺 CSRF 头的 JSON POST 应返回 403: got=%d", recJSON.Code)
	}
	if probe.read {
		t.Fatal("非表单请求未带 X-CSRF-Token 头时不应读取/解析请求体")
	}

	reqForm := httptest.NewRequest(http.MethodPost, "/form", strings.NewReader("csrf_token=tok-123"))
	reqForm.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recForm := httptest.NewRecorder()
	engine.ServeHTTP(recForm, reqForm)
	if recForm.Code != http.StatusOK {
		t.Fatalf("合法表单 csrf_token 字段应放行: got=%d", recForm.Code)
	}
}
