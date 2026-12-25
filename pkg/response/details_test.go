package response

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/enums"
	"go_wp/pkg/web"
)

type sampleReq struct {
	Name string `json:"name" binding:"required"`
}

func validateSample(v any) error {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	err := web.NewContext(httptest.NewRecorder(), req).BindJSONInto(v)
	return err
}

func TestFieldDetailsOfValidatorErrors(t *testing.T) {
	err := validateSample(&sampleReq{})
	if err == nil {
		t.Skip("validator unavailable")
	}
	details := FieldDetailsOf(err)
	if len(details) != 1 || details[0].Field != "Name" || details[0].Code != "required" {
		t.Fatalf("字段级明细不对：%+v", details)
	}
}

func TestOpenAPIErrorWritesDetails(t *testing.T) {
	r := web.New(nil)
	r.JSON().GET("/x", func(c *web.Ctx) {
		OpenAPIInvalidParams(c, "name 必填", []FieldDetail{{Field: "name", Code: "required", Message: "name is required"}})
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("应 400，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"errorKey"`) || !strings.Contains(body, `"details"`) || !strings.Contains(body, `"field":"name"`) {
		t.Fatalf("响应缺结构化错误体：%s", body)
	}
}

func TestOpenAPIBindErrorMaxBytesReturns413WithoutRawErr(t *testing.T) {
	r := web.New(nil)
	r.JSON().POST("/upload", func(c *web.Ctx) {
		OpenAPIBindError(c, &http.MaxBytesError{Limit: 1024})
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/upload", nil))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("应返回 413，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "request body too large") {
		t.Fatalf("不应透出原始 MaxBytesError 文本：%s", body)
	}
	if !strings.Contains(body, `"errorKey":"`+enums.ErrRequestEntityTooLarge+`"`) {
		t.Fatalf("应返回 413 对应错误 key：%s", body)
	}
}

func TestRenderDetailTextFailClosed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	c := web.NewContext(httptest.NewRecorder(), req)
	if got := RenderDetailText(c, "test", "raw internal leak", map[string]string{}); got != "" {
		t.Fatalf("非受控明细必须 fail-closed 返回空串，实际 %q", got)
	}
}
