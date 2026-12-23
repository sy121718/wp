package binding

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
)

type unifiedFormDTO struct {
	Name  string `form:"name" binding:"required"`
	Count int    `form:"count"`
}

func (r *unifiedFormDTO) ValidatePresence(vals url.Values) error {
	if _, has := vals["count"]; has && strings.TrimSpace(vals.Get("count")) == "" {
		return facing.New("test.countRequired")
	}
	return nil
}

func (r *unifiedFormDTO) Validate() error {
	if r.Count < 0 {
		return facing.WithStatus(facing.New("test.negativeCount"), http.StatusUnprocessableEntity)
	}
	return nil
}

type unifiedJSONDTO struct {
	Title string `json:"title" binding:"required"`
}

func (r *unifiedJSONDTO) Validate() error {
	if r.Title == "forbidden" {
		return facing.New("test.forbiddenTitle")
	}
	return nil
}

type unifiedQueryDTO struct {
	Page int `form:"page"`
}

func (r *unifiedQueryDTO) Validate() error {
	if r.Page < 0 {
		return facing.New("test.badPage")
	}
	return nil
}

func TestUnifiedFormSetsNoStoreAndRunsPresenceAndValidate(t *testing.T) {
	// 1. 成功路径设置 Cache-Control: no-store
	c, rec := newContext(http.MethodPost, "/x", "name=ok&count=2")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req, err := Form[unifiedFormDTO](c)
	if err != nil || req.Name != "ok" || req.Count != 2 {
		t.Fatalf("Form 合法输入应成功：req=%+v err=%v", req, err)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Form 必须设置 Cache-Control: no-store，实际 %q", cc)
	}

	// 2. ValidatePresence 先于 int 解析执行
	c, _ = newContext(http.MethodPost, "/x", "name=ok&count=")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, err = Form[unifiedFormDTO](c)
	if fact, ok := facing.FactOf(err); !ok || fact.Key != "test.countRequired" {
		t.Fatalf("ValidatePresence 业务事实应原样保留，实际 err=%v", err)
	}

	// 3. Validate() 自动执行并保留自定义状态码 422
	c, _ = newContext(http.MethodPost, "/x", "name=ok&count=-1")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, err = Form[unifiedFormDTO](c)
	if st, ok := facing.StatusOf(err); !ok || st != http.StatusUnprocessableEntity {
		t.Fatalf("Validate() 状态码 422 应保留，实际 st=%d ok=%v err=%v", st, ok, err)
	}

	// 4. 非业务绑定错误包装为 400 + ErrInvalidParams，同时保留 errors.Is
	c, _ = newContext(http.MethodPost, "/x", `{"name":"x"}`)
	c.Request().Header.Set("Content-Type", "application/json")
	_, err = Form[unifiedFormDTO](c)
	if !errors.Is(err, ErrFormContentType) {
		t.Fatalf("errors.Is(ErrFormContentType) 应成立，实际 err=%v", err)
	}
	fact, ok := facing.FactOf(err)
	st, hasSt := facing.StatusOf(err)
	if !ok || !fact.Business || fact.Key != enums.ErrInvalidParams || !hasSt || st != http.StatusBadRequest {
		t.Fatalf("原始绑定错应包装为 400 ErrInvalidParams：fact=%+v st=%d", fact, st)
	}

	// 5. MaxBytesError 原样透传（由出口转 413）
	rec413 := httptest.NewRecorder()
	c413 := webtest.Context(nil, rec413)
	rawReq := httptest.NewRequest(http.MethodPost, "/x", http.MaxBytesReader(rec413, io.NopCloser(strings.NewReader("name=toolongtoolong")), 4))
	rawReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c413.SetRequest(rawReq)
	_, err = Form[unifiedFormDTO](c413)
	var maxErr *http.MaxBytesError
	if !errors.As(err, &maxErr) {
		t.Fatalf("MaxBytesError 应保留以便出口转 413，实际 err=%v", err)
	}
}

func TestUnifiedJSONAndQueryRunValidateAndWrapErrors(t *testing.T) {
	c, rec := newContext(http.MethodPost, "/x", `{"title":"forbidden"}`)
	c.Request().Header.Set("Content-Type", "application/json")
	_, err := JSON[unifiedJSONDTO](c)
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("JSON 必须设置 Cache-Control: no-store，实际 %q", cc)
	}
	if fact, ok := facing.FactOf(err); !ok || fact.Key != "test.forbiddenTitle" {
		t.Fatalf("JSON Validate() 业务错误未保留，实际 err=%v", err)
	}

	c, _ = newContext(http.MethodPost, "/x", "  ")
	c.Request().Header.Set("Content-Type", "application/json")
	_, err = JSON[unifiedJSONDTO](c)
	if !errors.Is(err, web.ErrEmptyJSONBody) {
		t.Fatalf("errors.Is(web.ErrEmptyJSONBody) 应成立，实际 err=%v", err)
	}
	if st, _ := facing.StatusOf(err); st != http.StatusBadRequest {
		t.Fatalf("空 JSON 体应为 400，实际 %d", st)
	}

	c, _ = newContext(http.MethodGet, "/x?page=-2", "")
	_, err = Query[unifiedQueryDTO](c)
	if fact, ok := facing.FactOf(err); !ok || fact.Key != "test.badPage" {
		t.Fatalf("Query Validate() 业务错误未保留，实际 err=%v", err)
	}
}

func TestParseEntrancesSetNoStoreAndRunValidate(t *testing.T) {
	c, rec := newContext(http.MethodPost, "/x", `{"title":"forbidden"}`)
	c.Request().Header.Set("Content-Type", "application/json")
	_, err := ParseJSON[unifiedJSONDTO](c)
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("ParseJSON 必须设置 Cache-Control: no-store，实际 %q", cc)
	}
	if fact, ok := facing.FactOf(err); !ok || fact.Key != "test.forbiddenTitle" {
		t.Fatalf("ParseJSON 必须执行 Validate()，实际 err=%v", err)
	}

	c, rec = newContext(http.MethodPost, "/x", "name=ok&count=-1")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, err = ParseForm[unifiedFormDTO](c)
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("ParseForm 必须设置 Cache-Control: no-store，实际 %q", cc)
	}
	if st, ok := facing.StatusOf(err); !ok || st != http.StatusUnprocessableEntity {
		t.Fatalf("ParseForm 必须执行 Validate()，实际 st=%d ok=%v err=%v", st, ok, err)
	}

	c, _ = newContext(http.MethodGet, "/x?page=-2", "")
	_, err = ParseQuery[unifiedQueryDTO](c)
	if fact, ok := facing.FactOf(err); !ok || fact.Key != "test.badPage" {
		t.Fatalf("ParseQuery 必须执行 Validate()，实际 err=%v", err)
	}
}
