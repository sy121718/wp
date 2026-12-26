package binding

import (
	"bytes"
	"errors"
	"go_wp/pkg/web/webtest"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type parseFormReq struct {
	ID string `form:"id"`
}

// 写端点只读 body：查询串里的 id 不能被当成表单字段。
func TestParseFormDoesNotMergeQueryString(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/save?id=from-query", bytes.NewBufferString("")))
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")

	req, err := ParseForm[parseFormReq](c)
	if err != nil {
		t.Fatalf("绑定不应失败: %v", err)
	}
	if req.ID != "" {
		t.Fatalf("查询串不得进入写表单，实际 id=%q", req.ID)
	}
}

// 非表单编码必须直接报错，不能退化成「绑定成功 + 全零值」。
//
// 这条判据来自一个真实的写入风险：偏好表单的默认值规则会把缺失的 pageSize
// 补成 20、通知开关补成 false。若 JSON 请求被当成空表单通过，用户提交的
// application/json 不会改任何字段，却把默认值完整写进偏好表 —— 用户看到的
// 是 200，数据库里是「被重置」。
func TestParseFormRejectsNonFormEncodings(t *testing.T) {
	for _, tc := range []struct{ name, contentType, body string }{
		{"JSON", "application/json", `{"id":"from-json"}`},
		{"JSON 带 charset", "application/json; charset=utf-8", `{"id":"from-json"}`},
		{"纯文本", "text/plain", "id=from-text"},
		{"无 Content-Type", "", `{"id":"from-json"}`},
		// 前缀匹配的两个漏口：媒体类型以表单串开头但不是表单。用 HasPrefix 判定时
		// 两者都会「绑定成功 + 全零值」，正是偏好被默认值覆盖的那条路径。
		{"表单串 + 后缀 +json", "application/x-www-form-urlencoded+json", `{"id":"from-json"}`},
		{"表单串 + garbage", "application/x-www-form-urlencodedgarbage", "id=from-body"},
		{"multipart 串 + 后缀", "multipart/form-datax", "id=from-body"},
		{"畸形媒体类型", "application/x-www-form-urlencoded;;;", "id=from-body"},
		{"大小写变体的 JSON", "Application/JSON", `{"id":"from-json"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := webtest.Context(nil, httptest.NewRecorder())
			c.SetRequest(httptest.NewRequest(http.MethodPost, "/save", bytes.NewBufferString(tc.body)))
			if tc.contentType != "" {
				c.Request().Header.Set("Content-Type", tc.contentType)
			}
			req, err := ParseForm[parseFormReq](c)
			if !errors.Is(err, ErrFormContentType) {
				t.Fatalf("非表单编码应返回 ErrFormContentType，实际 err=%v req=%+v", err, req)
			}
		})
	}
}

// multipart 与 urlencoded 都仍是合法表单：拒绝面只针对「声明的不是表单」。
func TestParseFormAcceptsBothFormEncodings(t *testing.T) {
	for _, contentType := range []string{
		"application/x-www-form-urlencoded",
		"application/x-www-form-urlencoded; charset=utf-8",
	} {
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest(http.MethodPost, "/save", bytes.NewBufferString("id=from-body")))
		c.Request().Header.Set("Content-Type", contentType)
		req, err := ParseForm[parseFormReq](c)
		if err != nil || req.ID != "from-body" {
			t.Fatalf("%s 应正常绑定：%+v err=%v", contentType, req, err)
		}
	}
}

func TestParseFormReadsURLEncodedBody(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	body := url.Values{"id": {"from-body"}}.Encode()
	req0 := httptest.NewRequest(http.MethodPost, "/save", bytes.NewBufferString(body))
	req0.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.SetRequest(req0)

	req, err := ParseForm[parseFormReq](c)
	if err != nil || req.ID != "from-body" {
		t.Fatalf("应读到 body 字段：%+v err=%v", req, err)
	}
}

func TestParseFormReadsMultipartBody(t *testing.T) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("id", "from-multipart"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	c := webtest.Context(nil, httptest.NewRecorder())
	req0 := httptest.NewRequest(http.MethodPost, "/save", &buf)
	req0.Header.Set("Content-Type", writer.FormDataContentType())
	c.SetRequest(req0)

	req, err := ParseForm[parseFormReq](c)
	if err != nil || req.ID != "from-multipart" {
		t.Fatalf("应读到 multipart body 字段：%+v err=%v", req, err)
	}
}

// 上下文或请求缺失时没有可解析的声明编码：「无法证明是表单」就要报错，
// 既不能 panic，也不能当成空表单放行。
func TestParseFormNilContextAndRequest(t *testing.T) {
	if req, err := ParseForm[parseFormReq](nil); !errors.Is(err, ErrFormContentType) {
		t.Fatalf("nil 上下文应返回 ErrFormContentType，实际 req=%+v err=%v", req, err)
	}
	c := webtest.Context(nil, httptest.NewRecorder())
	if req, err := ParseForm[parseFormReq](c); !errors.Is(err, ErrFormContentType) {
		t.Fatalf("请求缺失应返回 ErrFormContentType，实际 req=%+v err=%v", req, err)
	}
}

// 只有空白的 Content-Type 与缺失等价：去掉空白后没有可解析的媒体类型。
func TestParseFormWhitespaceOnlyContentType(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/save", bytes.NewBufferString("id=from-body")))
	c.Request().Header.Set("Content-Type", "   ")

	req, err := ParseForm[parseFormReq](c)
	if !errors.Is(err, ErrFormContentType) {
		t.Fatalf("空白 Content-Type 应返回 ErrFormContentType，实际 req=%+v err=%v", req, err)
	}
}

// 媒体类型按 RFC 大小写不敏感、声明两侧允许空白：解析器归一后再精确比较仍然成立。
func TestParseFormAcceptsMediaTypeCaseAndWhitespace(t *testing.T) {
	for _, tc := range []struct{ name, contentType string }{
		{"urlencoded 大小写变体", "Application/X-WWW-Form-UrlEncoded"},
		{"urlencoded 前导空白", "  application/x-www-form-urlencoded"},
		{"urlencoded 参数前空白", "Application/X-WWW-Form-UrlEncoded ;charset=UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := webtest.Context(nil, httptest.NewRecorder())
			c.SetRequest(httptest.NewRequest(http.MethodPost, "/save", bytes.NewBufferString("id=from-body")))
			c.Request().Header.Set("Content-Type", tc.contentType)
			req, err := ParseForm[parseFormReq](c)
			if err != nil || req.ID != "from-body" {
				t.Fatalf("%q 应正常绑定：%+v err=%v", tc.contentType, req, err)
			}
		})
	}
}

// multipart 的大小写变体也要走 FormMultipart：分派按解析后的媒体类型，不按原始串。
func TestParseFormAcceptsMultipartMediaTypeCase(t *testing.T) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("id", "from-multipart"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/save", &buf))
	c.Request().Header.Set("Content-Type", strings.Replace(writer.FormDataContentType(), "multipart/form-data", "Multipart/Form-Data", 1))

	req, err := ParseForm[parseFormReq](c)
	if err != nil || req.ID != "from-multipart" {
		t.Fatalf("大小写变体的 multipart 应正常绑定：%+v err=%v", req, err)
	}
}

// 声明了 multipart 但缺 boundary 属于解析失败：分派已经放行，错误必须来自解析器本身，
// 不能被报成「编码不是表单」——调用方看到的失败原因要指向真实问题。
func TestParseFormMultipartWithoutBoundaryFails(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/save", bytes.NewBufferString("--x--")))
	c.Request().Header.Set("Content-Type", "multipart/form-data")

	req, err := ParseForm[parseFormReq](c)
	if err == nil {
		t.Fatalf("缺少 boundary 的 multipart 应报错，实际绑定成功：%+v", req)
	}
	if errors.Is(err, ErrFormContentType) {
		t.Fatalf("缺 boundary 属解析失败，不应报成编码不符：%v", err)
	}
}

func TestDeclaredFormFields(t *testing.T) {
	type input struct {
		IDs    []int               `form:"ids,json"`
		Flag   bool                `form:"flag,checkbox"`
		Size   int                 `form:"size,default=20"`
		Parent *int                `form:"parent,omitblank"`
		Clear  bool                `form:"-" formBlank:"parent"`
		Attrs  map[string][]string `form:"-" formPrefix:"attr:"`
	}
	for _, multipartBody := range []bool{false, true} {
		parse := func(v url.Values) (*input, error) {
			c := webtest.Context(nil, httptest.NewRecorder())
			typ := "application/x-www-form-urlencoded"
			var body bytes.Buffer
			if multipartBody {
				w := multipart.NewWriter(&body)
				typ = w.FormDataContentType()
				for key, values := range v {
					for _, value := range values {
						if err := w.WriteField(key, value); err != nil {
							t.Fatal(err)
						}
					}
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			} else {
				body.WriteString(v.Encode())
			}
			c.SetRequest(httptest.NewRequest(http.MethodPost, "/save?attr:foreign=1&flag=yes&size=99", &body))
			c.Request().Header.Set("Content-Type", typ)
			return ParseForm[input](c)
		}
		got, err := parse(url.Values{"ids": {"[1,2]"}, "flag": {" YES "}, "parent": {" "}, "size": {"12"}, "attr:color": {"red", "blue"}, "attr:": {"bad"}})
		if err != nil || len(got.IDs) != 2 || got.IDs[1] != 2 || !got.Flag || got.Parent != nil || !got.Clear || got.Size != 12 || len(got.Attrs) != 1 || strings.Join(got.Attrs["color"], ",") != "red,blue" {
			t.Fatalf("声明绑定异常 %+v %v", got, err)
		}
		got, err = parse(nil)
		if err != nil || got.Flag || got.Size != 20 || got.Clear || got.Attrs != nil {
			t.Fatalf("未提交字段异常 %+v %v", got, err)
		}
		got, err = parse(url.Values{"size": {"bad"}, "parent": {"0"}})
		if err != nil || got.Size != 20 || got.Parent == nil || *got.Parent != 0 || got.Clear {
			t.Fatalf("默认值或零值异常 %+v %v", got, err)
		}
		_, err = parse(url.Values{"ids": {"[invalid"}})
		var field interface{ InputName() string }
		if !errors.As(err, &field) || field.InputName() != "ids" {
			t.Fatalf("错误未定位到表单字段 %v", err)
		}
	}
}
