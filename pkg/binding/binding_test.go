package binding

import (
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

type sampleReq struct {
	Name  string   `form:"name"`
	Page  int      `form:"page"`
	Extra []string `form:"extra"`
}

type listReq struct {
	Name      string `form:"name"`
	ListQuery string `form:"-" json:"-" listquery:"name,page"`
}

// 绑定入口都把错误交回调用方（包内不写响应），这里同时固化这一点。
func TestJSONRejectsBadBody(t *testing.T) {
	c, rec := newContext(http.MethodPost, "/x", "{not json")
	if _, err := JSON[sampleReq](c); err == nil {
		t.Fatal("非法 JSON 必须报错")
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("JSON 不该写响应，实际 %s", rec.Body.String())
	}
}

// 显式 JSON 入口不接受表单体：协议由端点声明，不按 Content-Type 猜。
func TestJSONRejectsFormBody(t *testing.T) {
	c, _ := newContext(http.MethodPost, "/x", "name=abc&page=3")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := JSON[sampleReq](c); err == nil {
		t.Fatal("JSON 不该接受表单体")
	}
}

// 查询入口只读查询串，并按 listquery tag 回填 ListQuery。
func TestQueryReadsOnlyQueryString(t *testing.T) {
	c, _ := newContext(http.MethodGet, "/x?name=abc&page=3&untagged=zzz", "")
	req, err := Query[listReq](c)
	if err != nil {
		t.Fatalf("合法查询串应绑定成功: %v", err)
	}
	if req.Name != "abc" {
		t.Fatalf("带 tag 的字段应绑上，实际 %+v", req)
	}
	if req.ListQuery != "name=abc&page=3" {
		t.Fatalf("ListQuery 必须按 listquery tag 回填，实际 %q", req.ListQuery)
	}

	c, _ = newContext(http.MethodPost, "/x?name=q", "name=body&page=9")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req, err = Query[listReq](c)
	if err != nil {
		t.Fatalf("查询串绑定应成功: %v", err)
	}
	if req.Name != "q" {
		t.Fatalf("查询入口不该读表单体，实际 %+v", req)
	}
}

// 表单入口只读 body，不合并查询串；切片接收全部重复值。
func TestFormBindsRepeatedBodyValues(t *testing.T) {
	c, _ := newContext(http.MethodPost, "/x?name=from-query", "page=2&extra=a&extra=b")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req, err := Form[sampleReq](c)
	if err != nil {
		t.Fatalf("合法表单应绑定成功: %v", err)
	}
	if req.Name != "" || req.Page != 2 {
		t.Fatalf("只该读 body，实际 %+v", req)
	}
	if len(req.Extra) != 2 || req.Extra[0] != "a" || req.Extra[1] != "b" {
		t.Fatalf("切片应收到全部表单值，实际 %+v", req.Extra)
	}
}

func TestFormReadsMultiValueBody(t *testing.T) {
	type multiReq struct {
		TagIDs []string `form:"tagIds"`
	}
	c, _ := newContext(http.MethodPost, "/x", "tagIds=t1&tagIds=t2&tagIds=t3")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req, err := Form[multiReq](c)
	if err != nil {
		t.Fatalf("多值表单应能绑定: %v", err)
	}
	if len(req.TagIDs) != 3 || req.TagIDs[0] != "t1" || req.TagIDs[2] != "t3" {
		t.Fatalf("同名多值没收成切片：%v", req.TagIDs)
	}
}

func TestFormKeepsPartialValuesOnError(t *testing.T) {
	c, rec := newContext(http.MethodPost, "/x", "name=abc")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")

	req, err := Form[requiredNameReq](c)
	if err == nil {
		t.Fatal("缺必填项应报错（由调用方决定怎么渲染，包内不写响应）")
	}
	if req == nil || req.Name != "abc" {
		t.Fatalf("失败时也要回已绑上的字段，实际 %+v", req)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("Form 不该写响应，实际 %s", rec.Body.String())
	}
}

type requiredNameReq struct {
	Name  string `form:"name"`
	Title string `form:"title" binding:"required"`
}

func newContext(method, target, body string) (*web.Ctx, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	c.SetRequest(req)
	return c, rec
}

func TestListQueryMultiValue(t *testing.T) {
	type request struct {
		ListQuery string `form:"-" listquery:"serviceType[],status"`
	}
	c, _ := newContext(http.MethodGet, "/x?serviceType=gift&serviceType=%20&serviceType=A%26B&status=open&status=other&unexpected=x&ListQuery=evil", "")
	got, err := Query[request](c)
	if err != nil || got.ListQuery != "serviceType=gift&serviceType=A%26B&status=open" {
		t.Fatalf("仅保留显式多选字段的全部非空值：%+v %v", got, err)
	}
}

func TestListQueryIsDerivedOnlyFromAllowedQueryKeys(t *testing.T) {
	target := "/x?ListQuery=forged&listQuery=forged&name=+a%26b+&name=other&page=%20&unexpected=x"
	c, _ := newContext(http.MethodGet, target, "")
	got, err := Query[listReq](c)
	if err != nil || got.ListQuery != "name=a%26b" {
		t.Fatalf("列表筛选应仅保留白名单内首个值并转义：%+v %v", got, err)
	}
	c, _ = newContext(http.MethodGet, "/x?ListQuery=forged&listQuery=forged", "")
	got, err = Query[listReq](c)
	if err != nil || got.ListQuery != "" {
		t.Fatalf("不能接收直接提交的筛选串：%+v %v", got, err)
	}
	c, _ = newContext(http.MethodPost, target, "name=test&ListQuery=forged")
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got, err = Form[listReq](c)
	if err != nil || got.ListQuery != "" {
		t.Fatalf("表单不能回填筛选串：%+v %v", got, err)
	}
	c, _ = newContext(http.MethodPost, target, `{"name":"test","ListQuery":"forged"}`)
	c.Request().Header.Set("Content-Type", "application/json")
	got, err = JSON[listReq](c)
	if err != nil || got.ListQuery != "" {
		t.Fatalf("JSON 不能回填筛选串：%+v %v", got, err)
	}
}
