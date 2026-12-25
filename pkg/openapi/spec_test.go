package openapi

import (
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
)

type orderItem struct {
	SKU string `json:"sku" query:"sku" validate:"required"`
	Qty int    `json:"qty" query:"qty" validate:"required,min=1,max=99"`
}

type createOrderReq struct {
	Note  string      `json:"note" query:"note" doc:"订单备注说明"`
	Email string      `json:"email" query:"email" validate:"required,email"`
	Items []orderItem `json:"items" validate:"required,min=1"`
}

type orderResp struct {
	ID        string    `json:"id"`
	Status    string    `json:"status" validate:"oneof=paid pending"`
	Total     float64   `json:"total"`
	CreatedAt time.Time `json:"created_at"`
}

type listQuery struct {
	Keyword string `query:"keyword" validate:"max=32"`
	Page    int    `query:"page" validate:"min=1"`
}

func mustJSON(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("序列化文档: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("反序列化文档: %v", err)
	}
	return out
}

func dig(t *testing.T, root any, path ...string) any {
	t.Helper()
	current := root
	for _, key := range path {
		m, ok := current.(map[string]any)
		if !ok {
			t.Fatalf("路径 %v 处不是对象: %T", path, current)
		}
		current, ok = m[key]
		if !ok {
			t.Fatalf("路径 %v 缺少键 %q", path, key)
		}
	}
	return current
}

// TestEnvelopeMatchesRealResponse 生成的信封与真实 response.Success 输出的键 100% 一致。
func TestEnvelopeMatchesRealResponse(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx := webtest.Context(nil, recorder)
	ctx.SetRequest(httptest.NewRequest(http.MethodGet, "/", nil))
	sample := orderResp{ID: "o-1", Status: "paid", Total: 12.5, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	response.Success(ctx, sample)

	var realBody map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &realBody); err != nil {
		t.Fatalf("解析真实响应: %v (body=%s)", err, recorder.Body.String())
	}
	realKeys := sortedKeys(realBody)
	if strings.Join(realKeys, ",") != "code,data,message" {
		t.Fatalf("真实响应信封键应为 code,data,message, got=%v", realKeys)
	}

	spec := New(Info{Title: "订单", Version: "1.0.0"})
	if err := spec.Add(Endpoint{Method: "POST", Path: "/api/orders", Body: createOrderReq{}, Resp: orderResp{}}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	doc := mustJSON(t, spec.Document())

	envelope := dig(t, doc, "paths", "/api/orders", "post", "responses", "200", "content", "application/json", "schema").(map[string]any)
	properties, _ := envelope["properties"].(map[string]any)
	if got := sortedKeys(properties); strings.Join(got, ",") != "code,data,message" {
		t.Fatalf("生成信封的键应为 code,data,message, got=%v", got)
	}
	required, _ := envelope["required"].([]any)
	if !contains(required, "code") || !contains(required, "message") {
		t.Fatalf("code/message 必须 required, got=%v", required)
	}

	// 真实 data 的键与生成 schema 的 properties 键一致（经 components 引用）。
	dataRef, _ := envelope["properties"].(map[string]any)["data"].(map[string]any)["$ref"].(string)
	schemaName := strings.TrimPrefix(dataRef, "#/components/schemas/")
	schemaProps := dig(t, doc, "components", "schemas", schemaName, "properties").(map[string]any)

	var realData map[string]any
	raw, _ := json.Marshal(realBody["data"])
	_ = json.Unmarshal(raw, &realData)
	if strings.Join(sortedKeys(schemaProps), ",") != strings.Join(sortedKeys(realData), ",") {
		t.Fatalf("data 字段不一致: schema=%v real=%v", sortedKeys(schemaProps), sortedKeys(realData))
	}
}

// TestValidationKeywordsFromTags validate/binding tag 翻译成 JSON Schema 关键字。
func TestValidationKeywordsFromTags(t *testing.T) {
	spec := New(Info{Title: "t", Version: "1"})
	if err := spec.Add(Endpoint{Method: "POST", Path: "/api/orders", Body: createOrderReq{}, Resp: orderResp{}}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	doc := mustJSON(t, spec.Document())
	reqSchema := componentByName(t, doc, "createOrderReq")

	required, _ := reqSchema["required"].([]any)
	if !contains(required, "email") || !contains(required, "items") {
		t.Fatalf("required 应含 email 与 items, got=%v", required)
	}
	props := reqSchema["properties"].(map[string]any)
	note := props["note"].(map[string]any)
	if note["description"] != "订单备注说明" {
		t.Fatalf("note 应透传 doc tag 为 description, got=%v", note)
	}
	email := props["email"].(map[string]any)
	if email["format"] != "email" {
		t.Fatalf("email 应带 format=email, got=%v", email)
	}
	items := props["items"].(map[string]any)
	if items["minItems"] == nil {
		t.Fatalf("数组 min=1 应映射为 minItems, got=%v", items)
	}

	// 嵌套 item 的 min/max 与 oneof 生效。
	itemSchema := componentByName(t, doc, "orderItem")
	itemProps := itemSchema["properties"].(map[string]any)
	qty := itemProps["qty"].(map[string]any)
	if qty["minimum"] == nil || qty["maximum"] == nil {
		t.Fatalf("数字 min/max 应映射为 minimum/maximum, got=%v", qty)
	}

	respSchema := componentByName(t, doc, "orderResp")
	status := respSchema["properties"].(map[string]any)["status"].(map[string]any)
	enum, _ := status["enum"].([]any)
	if len(enum) != 2 {
		t.Fatalf("oneof 应映射为 enum, got=%v", status)
	}
	created := respSchema["properties"].(map[string]any)["created_at"].(map[string]any)
	if created["format"] != "date-time" {
		t.Fatalf("time.Time 应为 date-time, got=%v", created)
	}
}

// TestParameterLocations 参数位置显式区分 path/query/form/json。
func TestParameterLocations(t *testing.T) {
	spec := New(Info{Title: "t", Version: "1"})
	if err := spec.Add(Endpoint{
		Method: "POST",
		Path:   "/api/orders/{id}",
		PathParams: struct {
			ID string `json:"id"`
		}{},
		Query: listQuery{},
		Form:  createOrderReq{},
		Resp:  orderResp{},
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	doc := mustJSON(t, spec.Document())
	op := dig(t, doc, "paths", "/api/orders/{id}", "post").(map[string]any)

	params, _ := op["parameters"].([]any)
	if len(params) != 3 {
		t.Fatalf("应有 3 个参数（1 path + 2 query）, got=%v", params)
	}
	locations := map[string]string{}
	for _, raw := range params {
		p := raw.(map[string]any)
		locations[p["name"].(string)] = p["in"].(string)
	}
	if locations["id"] != "path" || locations["keyword"] != "query" || locations["page"] != "query" {
		t.Fatalf("参数位置不符: %v", locations)
	}

	body := op["requestBody"].(map[string]any)["content"].(map[string]any)
	if _, ok := body["application/x-www-form-urlencoded"]; !ok {
		t.Fatalf("表单请求体应为 form-urlencoded, got=%v", body)
	}
}

// TestStatusCodes 成功码与错误码按声明生成。
func TestStatusCodes(t *testing.T) {
	spec := New(Info{Title: "t", Version: "1"})
	if err := spec.Add(Endpoint{
		Method: "POST", Path: "/api/orders", Body: createOrderReq{}, Resp: orderResp{},
		Status: http.StatusCreated, Errors: []int{409, 422},
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	doc := mustJSON(t, spec.Document())
	responses := dig(t, doc, "paths", "/api/orders", "post", "responses").(map[string]any)
	for _, code := range []string{"201", "409", "422"} {
		if _, ok := responses[code]; !ok {
			t.Fatalf("缺少状态码 %s: %v", code, sortedKeys(responses))
		}
	}
	if _, ok := responses["200"]; ok {
		t.Fatal("显式 201 时不应再生成 200")
	}
}

// TestDeterministicJSON 同一份声明生成完全相同的字节。
func TestDeterministicJSON(t *testing.T) {
	build := func() []byte {
		spec := New(Info{Title: "t", Version: "1"})
		_ = spec.Add(Endpoint{Method: "GET", Path: "/a", Resp: orderResp{}})
		_ = spec.Add(Endpoint{Method: "POST", Path: "/b", Body: createOrderReq{}})
		raw, err := spec.JSON()
		if err != nil {
			t.Fatalf("JSON: %v", err)
		}
		return raw
	}
	if string(build()) != string(build()) {
		t.Fatal("两次生成的 JSON 应完全一致")
	}
}

// TestRecursiveTypeStops 自引用类型不会无限递归。
func TestRecursiveTypeStops(t *testing.T) {
	type node struct {
		Name string `json:"name"`
		Next *node  `json:"next"`
	}
	spec := New(Info{Title: "t", Version: "1"})
	if err := spec.Add(Endpoint{Method: "GET", Path: "/n", Resp: node{}}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	doc := mustJSON(t, spec.Document())
	schema := componentByName(t, doc, "node")
	next := schema["properties"].(map[string]any)["next"].(map[string]any)
	if _, ok := next["anyOf"]; !ok {
		t.Fatalf("自引用字段应可空且引用自身, got=%v", next)
	}
}

// TestRejectsInvalidEndpoints 非法声明直接拒绝。
func TestRejectsInvalidEndpoints(t *testing.T) {
	spec := New(Info{Title: "t", Version: "1"})
	cases := []Endpoint{
		{Method: "FETCH", Path: "/a"},
		{Method: "GET", Path: "a"},
		{Method: "POST", Path: "/a", Body: createOrderReq{}, Form: createOrderReq{}},
	}
	for _, ep := range cases {
		if err := spec.Add(ep); err == nil {
			t.Fatalf("非法声明应被拒: %+v", ep)
		}
	}
}

func componentByName(t *testing.T, doc map[string]any, suffix string) map[string]any {
	t.Helper()
	schemas := dig(t, doc, "components", "schemas").(map[string]any)
	for name, value := range schemas {
		if strings.HasSuffix(name, suffix) {
			return value.(map[string]any)
		}
	}
	t.Fatalf("找不到 schema %s: %v", suffix, sortedKeys(schemas))
	return nil
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	strings.Join(out, "")
	// 简单排序，避免引入额外依赖。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func contains(list []any, want string) bool {
	for _, v := range list {
		if s, ok := v.(string); ok && s == want {
			return true
		}
	}
	return false
}
