package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestBodyLimitRejectsSpoofedMultipartOnNormalRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(RequestBodyLimitMiddleware(64, 4096))
	engine.POST("/api/login", func(c *gin.Context) {
		_, err := io.ReadAll(c.Request.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			c.Status(http.StatusRequestEntityTooLarge)
			_ = maxErr
			return
		}
		c.Status(http.StatusOK)
	})
	engine.POST("/api/media/replace", AllowUploadBody, func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	})

	bigBody := bytes.Repeat([]byte("a"), 256)

	// 普通端点即使声明 multipart/form-data 也只能按 requestBodyLimit (64B) 限制。
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(bigBody))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=abc")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("伪造 multipart 不应绕过普通端点体积上限: got=%d want=413", rec.Code)
	}

	// 未知 ContentLength (chunked) 流超限时同样由 MaxBytesReader 拦截。
	recChunked := httptest.NewRecorder()
	reqChunked := httptest.NewRequest(http.MethodPost, "/api/login", io.NopCloser(bytes.NewReader(bigBody)))
	reqChunked.ContentLength = -1
	engine.ServeHTTP(recChunked, reqChunked)
	if recChunked.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("流式超限请求体应返回 413: got=%d", recChunked.Code)
	}

	// 显式挂 AllowUploadBody 的端点放行到 uploadBodyLimit (4096B)。
	recUpload := httptest.NewRecorder()
	reqUpload := httptest.NewRequest(http.MethodPost, "/api/media/replace", bytes.NewReader(bigBody))
	reqUpload.Header.Set("Content-Type", "multipart/form-data; boundary=abc")
	engine.ServeHTTP(recUpload, reqUpload)
	if recUpload.Code != http.StatusOK {
		t.Fatalf("显式声明 AllowUploadBody 的端点应放行合法上传包: got=%d", recUpload.Code)
	}
}
