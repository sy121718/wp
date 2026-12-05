package main

import (
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

type targetWithCustomJSON struct {
	Key string `json:"key"`
}

func (*targetWithCustomJSON) MarshalJSON() ([]byte, error) { return []byte(`"自定义输出"`), nil }

func TestJSONDeclarationsUseWireShape(t *testing.T) {
	type options struct {
		Value string `json:"value"`
		Label string `json:"label,omitempty"`
	}
	type node struct {
		RenamedInGo string            `json:"id"`
		Hidden      bool              `json:"hidden,omitempty"`
		Limit       int               `json:"limit,omitempty"`
		ZeroLimit   int               `json:"zeroLimit,omitzero"`
		Version     *int              `json:"version,omitzero"`
		Name        *string           `json:"name,omitzero"`
		Extras      map[string]string `json:"extras,omitempty"`
		Props       json.RawMessage   `json:"props"`
		Theme       *json.RawMessage  `json:"theme,omitzero"`
		Children    []*node           `json:"children"`
		Options     []options         `json:"options,omitempty"`
		Internal    string            `json:"-"`
	}
	out, err := jsonDeclarations(wireJSONX, typeSource{typ: reflect.TypeFor[node](), name: "NodeJSON"})
	if err != nil {
		t.Fatal(err)
	}
	const want = `export interface NodeJSON {
    id: string;
    hidden: boolean;
    limit: number;
    zeroLimit?: number;
    version?: number;
    name?: string;
    extras?: Record<string, string>;
    props: unknown;
    theme?: unknown;
    children: Array<NodeJSON | null> | null;
    options?: Array<options>;
}

export interface options {
    value: string;
    label?: string;
}
`
	if _, declarations, ok := strings.Cut(string(out), "\n\n"); !ok || declarations != want {
		t.Fatalf("声明未按线上的 JSON 形状生成：\n%s", out)
	}

	// 用真实编码验证同一份类型：omitempty 不丢 false/0，指针保留显式空值。
	sample := node{
		RenamedInGo: "0007", Version: new(0), Name: new(""), Theme: new(json.RawMessage(nil)),
		Props: json.RawMessage(`{"extra":false}`), Children: []*node{{RenamedInGo: "0008"}, nil},
		Options: []options{{Value: "0"}},
	}
	got, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}
	const expected = `{"id":"0007","hidden":false,"limit":0,"version":0,"name":"","props":{"extra":false},"theme":null,"children":[{"id":"0008","hidden":false,"limit":0,"props":null,"children":null},null],"options":[{"value":"0"}]}`
	if string(got) != expected {
		t.Fatalf("编码的零值、缺省或递归数组不符：\n实际 %s\n期望 %s", got, expected)
	}
}

func TestHTTPDeclarationsUseGinEncoding(t *testing.T) {
	type record struct {
		ID        uint64          `json:"id,string"`
		Hidden    bool            `json:"hidden,omitempty"`
		Count     int             `json:"count,omitempty"`
		Limit     *int            `json:"limit,omitempty"`
		ZeroTime  utils.JSONTime  `json:"zeroTime,omitempty"`
		MaybeTime *utils.JSONTime `json:"maybeTime,omitempty"`
		EventTime utils.JSONTime  `json:"eventTime"`
	}
	out, err := jsonDeclarations(wireHTTP, typeSource{typ: reflect.TypeFor[record]()})
	if err != nil {
		t.Fatal(err)
	}
	const want = `export interface record {
    id: string;
    hidden?: boolean;
    count?: number;
    limit?: number;
    zeroTime: number | null;
    maybeTime?: number | null;
    eventTime: number | null;
}
`
	if _, declarations, ok := strings.Cut(string(out), "\n\n"); !ok || declarations != want {
		t.Fatalf("HTTP 声明与编码规则不符：\n%s", out)
	}
	rec := httptest.NewRecorder()
	ctx := webtest.Context(nil, rec)
	ctx.SetRequest(httptest.NewRequest("GET", "/", nil))
	response.Success(ctx, record{ID: 9007199254740993, Limit: new(0), MaybeTime: new(utils.JSONTime), EventTime: utils.NewJSONTime(time.UnixMilli(123))})
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if constJSON := `{"id":"9007199254740993","limit":0,"zeroTime":null,"maybeTime":null,"eventTime":123}`; string(envelope.Data) != constJSON {
		t.Fatalf("真实 HTTP 编码：实际 %s，期望 %s", envelope.Data, constJSON)
	}
}

func TestJSONDeclarationsRejectUnsupportedShapes(t *testing.T) {
	type customField struct {
		Value targetWithCustomJSON `json:"value"`
	}
	type bytesField struct {
		Value []byte `json:"value"`
	}
	type unsupportedOption struct {
		Value string `json:"value,string"`
	}
	for _, typ := range []reflect.Type{reflect.TypeFor[customField](), reflect.TypeFor[bytesField](), reflect.TypeFor[unsupportedOption]()} {
		t.Run(typ.Name(), func(t *testing.T) {
			out, err := jsonDeclarations(wireJSONX, typeSource{typ: typ})
			if err == nil || !strings.Contains(err.Error(), typ.Name()+".Value") || len(out) != 0 {
				t.Fatalf("不支持的字段必须定位且不产出声明：输出 %q，错误 %v", out, err)
			}
		})
	}
}
