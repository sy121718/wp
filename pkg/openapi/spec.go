// Package openapi 把 Go 类型与路由声明生成 OpenAPI 3.1 文档。
//
// 与仓库真实响应协议保持一致的硬约束：
//   - 每个响应的成功/错误 schema 都是 response.Response 的信封
//     {code:int, message:string, data:<Resp>}，不是裸数据；
//   - 状态码由调用方显式声明，缺省成功 200、错误 400/401/403/500；
//   - 参数位置显式区分 path / query / form / json，不按请求头猜测。
//
// 本包是纯基础设施：不 import internal/**；首期只生成 JSON，不做在线调试台。
package openapi

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"

	json "go_wp/pkg/jsonx"
)

// OpenAPIVersion 是本包生成的规范版本。
const OpenAPIVersion = "3.1.0"

// 默认错误状态码：与仓库 401/403/400/500 的真实语义对齐。
var defaultErrorStatuses = []int{400, 401, 403, 500}

// Info 是文档元信息。
type Info struct {
	Title       string `json:"title"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
}

// Endpoint 描述一个路由的请求与响应契约。
type Endpoint struct {
	// Method 是 HTTP 方法（大写）。
	Method string
	// Path 是 OpenAPI 风格路径，例如 /api/orders/{id}。
	Path string
	// Summary 是一句话说明。
	Summary string
	// PathParams 可选：路径参数结构体，字段名需与 {name} 对应。
	PathParams any
	// Query 可选：查询参数结构体，按 query tag 展开为 in:query。
	Query any
	// Body 可选：JSON 请求体类型。
	Body any
	// Form 可选：表单请求体类型（application/x-www-form-urlencoded）。
	Form any
	// Resp 可选：成功响应里的 data 类型；为零值时 data 允许任意。
	Resp any
	// Status 是成功状态码，0 表示 200。
	Status int
	// Errors 是额外错误状态码；为空时用 400/401/403/500。
	Errors []int
}

// Spec 累积路由并生成 OpenAPI 文档。
type Spec struct {
	info Info

	mu      sync.Mutex
	paths   map[string]map[string]any
	schemas map[string]any
	builder *schemaBuilder
}

// New 构造文档。
func New(info Info) *Spec {
	if info.Title == "" {
		info.Title = "API"
	}
	if info.Version == "" {
		info.Version = "1.0.0"
	}
	s := &Spec{
		info:    info,
		paths:   make(map[string]map[string]any),
		schemas: make(map[string]any),
	}
	s.builder = &schemaBuilder{spec: s}
	return s
}

// Add 追加一个路由。
func (s *Spec) Add(ep Endpoint) error {
	if s == nil {
		return errors.New("openapi: 文档为空")
	}
	method := normalizeMethod(ep.Method)
	if method == "" {
		return errors.New("openapi: 不支持的 HTTP 方法")
	}
	if ep.Path == "" || ep.Path[0] != '/' {
		return errors.New("openapi: 路径必须以 / 开头")
	}

	operation, err := s.buildOperation(ep)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.paths[ep.Path]; !ok {
		s.paths[ep.Path] = make(map[string]any)
	}
	name := method
	if ep.Summary != "" {
		operation["summary"] = ep.Summary
	}
	s.paths[ep.Path][name] = operation
	return nil
}

func normalizeMethod(method string) string {
	switch upper := strings.ToUpper(strings.TrimSpace(method)); upper {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
		return strings.ToLower(upper)
	default:
		return ""
	}
}

// Document 返回文档对象（已按确定性顺序组装）。
func (s *Spec) Document() map[string]any {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	paths := make(map[string]any, len(s.paths))
	keys := make([]string, 0, len(s.paths))
	for path := range s.paths {
		keys = append(keys, path)
	}
	sort.Strings(keys)
	for _, path := range keys {
		paths[path] = s.paths[path]
	}

	doc := map[string]any{
		"openapi": OpenAPIVersion,
		"info":    s.info,
		"paths":   paths,
	}
	if len(s.schemas) > 0 {
		doc["components"] = map[string]any{"schemas": s.schemas}
	}
	return doc
}

// JSON 生成确定性 JSON（map 键由 encoding/json 排序）。
func (s *Spec) JSON() ([]byte, error) {
	return json.MarshalIndent(s.Document(), "", "  ")
}

func (s *Spec) buildOperation(ep Endpoint) (map[string]any, error) {
	operation := map[string]any{}

	if ep.PathParams != nil {
		params, err := s.builder.parameters(ep.PathParams, "path")
		if err != nil {
			return nil, err
		}
		operation["parameters"] = params
	}
	if ep.Query != nil {
		params, err := s.builder.parameters(ep.Query, "query")
		if err != nil {
			return nil, err
		}
		existing, _ := operation["parameters"].([]map[string]any)
		operation["parameters"] = append(existing, params...)
	}
	if ep.Body != nil || ep.Form != nil {
		if ep.Body != nil && ep.Form != nil {
			return nil, errors.New("openapi: 同一路由不能同时声明 JSON 与表单请求体")
		}
		contentType := "application/json"
		source := ep.Body
		if ep.Form != nil {
			contentType = "application/x-www-form-urlencoded"
			source = ep.Form
		}
		schema := s.builder.schemaForValue(source)
		operation["requestBody"] = map[string]any{
			"required": true,
			"content": map[string]any{
				contentType: map[string]any{"schema": schema},
			},
		}
	}

	status := ep.Status
	if status == 0 {
		status = 200
	}
	responses := map[string]any{
		strconv.Itoa(status): map[string]any{
			"description": "成功",
			"content": map[string]any{
				"application/json": map[string]any{"schema": s.builder.envelope(ep.Resp)},
			},
		},
	}
	errorStatuses := ep.Errors
	if len(errorStatuses) == 0 {
		errorStatuses = defaultErrorStatuses
	}
	for _, code := range errorStatuses {
		if code == status {
			continue
		}
		responses[strconv.Itoa(code)] = map[string]any{
			"description": errorDescription(code),
			"content": map[string]any{
				"application/json": map[string]any{"schema": s.builder.envelope(nil)},
			},
		}
	}
	operation["responses"] = responses
	return operation, nil
}

func errorDescription(code int) string {
	switch code {
	case 400:
		return "参数错误"
	case 401:
		return "未登录"
	case 403:
		return "无权限"
	case 404:
		return "不存在"
	case 409:
		return "冲突"
	case 422:
		return "校验失败"
	case 429:
		return "限流"
	case 500:
		return "服务端错误"
	default:
		return "错误"
	}
}
