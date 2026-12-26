package middleware

import (
	"net/http"
	"reflect"
	"sort"
	"strings"

	"go_wp/pkg/enums"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// OpenAPIEndpoint 是发现端点返回的单条端点事实。
type OpenAPIEndpoint struct {
	Method         string `json:"method"`
	Path           string `json:"path"`
	Summary        string `json:"summary"`
	SupportsDryRun bool   `json:"supportsDryRun"`
	RequiresIdem   bool   `json:"requiresIdem"`
	Params         any    `json:"params,omitempty"`
	RequestBody    any    `json:"requestBody,omitempty"`
	Response       any    `json:"resp,omitempty"`
}

// OpenAPIDomain 是一个领域的能力目录事实。
type OpenAPIDomain struct {
	Domain string `json:"domain"`
	Count  int    `json:"count"`
	Desc   string `json:"description,omitempty"`
}

var openAPIDomainDesc = map[string]string{
	"projects":   "工程与主题设置",
	"inventory":  "仓库与库存",
	"purchase":   "采购单与来源",
	"discounts":  "营销折扣规则",
	"mail":       "全局邮件活动",
	"content":    "文章、文章分类",
	"media":      "媒体上传、编辑与引用",
	"blocks":     "全局区块",
	"navigation": "导航菜单",
	"analytics":  "访问统计",
	"seo":        "SEO 体检与站点地图",
	"products":   "商品、变体与分类维度",
	"orders":     "订单与售后",
	"pages":      "页面与画布原子节点",
}

// OpenAPIRouteAllowed 判断当前请求是否可访问某 Open API 路由。
//
// 判定 = 令牌 scope 覆盖路由策略权限码 ∩ 账号 Casbin 实时权限。
// 缺少身份、缺少策略、或 Casbin 未初始化时一律按拒绝处理（fail closed）。
func OpenAPIRouteAllowed(c *web.Ctx, rt web.APIRoute) bool {
	identity := OpenAPIIdentityOf(c)
	if identity == nil {
		return false
	}
	perms := OpenAPIRoutePerms(rt)
	if !identity.AllowsRoute(perms) {
		return false
	}
	allowed, err := enforceOpenAPIRoute(identity, rt)
	return err == nil && allowed
}

// 发现与执行共用同一业务权限检查。直授权仍有效，只有代调身份可使用路由明确声明的等价后台权限。
func enforceOpenAPIRoute(identity *OpenAPIIdentity, rt web.APIRoute) (bool, error) {
	if !rt.Meta.ActingAsOnly {
		allowed, err := EnforceForUser(identity.UserID, rt.Pattern, rt.Method)
		if err != nil || allowed {
			return allowed, err
		}
	}
	if identity.Kind != "acting_as" || len(rt.Meta.ActingAs) == 0 {
		return false, nil
	}
	for _, target := range rt.Meta.ActingAs {
		if target.Path == "" || !validHTTPMethod(target.Method) {
			return false, nil
		}
		allowed, err := EnforceForUser(identity.UserID, target.Path, target.Method)
		if err != nil || !allowed {
			return false, err
		}
	}
	return true, nil
}

// OpenAPIRoutePerms 返回一条路由的数据库策略权限码集合。
func OpenAPIRoutePerms(rt web.APIRoute) []string {
	return casbinRouteCodes(rt.Pattern, rt.Method)
}

// OpenAPIDiscoveryHandlers 构造两个只读发现端点的处理器。
//
// capabilities：仅返回调用者有至少 1 条有权限端点的域目录；
// openapi/{domain}：返回该域内「调用者权限 ∩ 令牌 scope」允许的端点定义。
func OpenAPIDiscoveryHandlers(entries []web.APIRoute) (capabilities web.Handler, openapi web.Handler) {
	entries = append([]web.APIRoute(nil), entries...)
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Meta.Domain != entries[j].Meta.Domain {
			return entries[i].Meta.Domain < entries[j].Meta.Domain
		}
		if entries[i].Pattern != entries[j].Pattern {
			return entries[i].Pattern < entries[j].Pattern
		}
		return entries[i].Method < entries[j].Method
	})

	capabilities = func(c *web.Ctx) web.Result {
		counts := map[string]int{}
		order := make([]string, 0)
		for _, rt := range entries {
			if !OpenAPIRouteAllowed(c, rt) {
				continue
			}
			d := strings.TrimSpace(rt.Meta.Domain)
			if d == "" {
				continue
			}
			if _, ok := counts[d]; !ok {
				order = append(order, d)
			}
			counts[d]++
		}
		sort.Strings(order)
		domains := make([]OpenAPIDomain, 0, len(order))
		for _, d := range order {
			domains = append(domains, OpenAPIDomain{Domain: d, Count: counts[d], Desc: openAPIDomainDesc[d]})
		}
		if !c.Written() {
			c.JSON(http.StatusOK, map[string]any{
				"code": http.StatusOK, "message": "ok",
				"data": map[string]any{"domains": domains},
			})
		}
		return nil
	}

	openapi = func(c *web.Ctx) web.Result {
		domain := strings.TrimSpace(c.Param("domain"))
		if domain == "" {
			domain = strings.TrimSpace(c.Param("file"))
		}
		domain = strings.TrimSuffix(domain, ".json")
		if domain == "" {
			response.OpenAPIInvalidParams(c, "domain 必填", []response.FieldDetail{
				{Field: "domain", Code: "required", Message: "domain path parameter is required"},
			})
			return nil
		}
		endpoints := make([]OpenAPIEndpoint, 0)
		for _, rt := range entries {
			if strings.TrimSpace(rt.Meta.Domain) != domain {
				continue
			}
			if !OpenAPIRouteAllowed(c, rt) {
				continue
			}
			ep := OpenAPIEndpoint{
				Method:         rt.Method,
				Path:           rt.Pattern,
				Summary:        rt.Meta.Summary,
				SupportsDryRun: rt.Meta.SupportsDryRun,
				RequiresIdem:   rt.Meta.RequiresIdem,
			}
			if rt.Meta.Query != nil {
				ep.Params = OpenAPIParamSchema(rt.Meta.Query)
			}
			if rt.Meta.Req != nil {
				ep.RequestBody = OpenAPIJSONSchema(rt.Meta.Req)
			}
			if rt.Meta.Resp != nil {
				ep.Response = OpenAPIJSONSchema(rt.Meta.Resp)
			}
			endpoints = append(endpoints, ep)
		}
		if len(endpoints) == 0 {
			response.OpenAPIError(c, http.StatusNotFound, enums.ErrOpenAPIDomain, "domain not found or no accessible endpoints", nil)
			return nil
		}
		if !c.Written() {
			c.JSON(http.StatusOK, map[string]any{
				"openapi":   "3.1.0",
				"domain":    domain,
				"info":      map[string]any{"title": "go_wp Open API v1 - " + domain, "version": "1.0.0"},
				"endpoints": endpoints,
			})
		}
		return nil
	}
	return capabilities, openapi
}

// OpenAPIParamSchema 把查询参数结构体按 form/json tag 展开为参数 schema 列表。
func OpenAPIParamSchema(source any) []map[string]any {
	t := reflect.TypeOf(source)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	out := make([]map[string]any, 0, t.NumField())
	for _, f := range discoveryFields(t, tagParamName, nil) {
		if f.PkgPath != "" {
			continue
		}
		name := tagParamName(f)
		if name == "" || name == "-" {
			continue
		}
		out = append(out, map[string]any{
			"name":     name,
			"in":       "query",
			"required": hasBinding(f, "required"),
			"type":     jsonSchemaType(f.Type),
		})
	}
	return out
}

// OpenAPIJSONSchema 把 DTO 类型按 json tag 生成对象级 JSON Schema。
func OpenAPIJSONSchema(source any) map[string]any {
	t := reflect.TypeOf(source)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	props := map[string]any{}
	required := make([]string, 0)
	for _, f := range discoveryFields(t, jsonTagName, nil) {
		if f.PkgPath != "" {
			continue
		}
		name := jsonTagName(f)
		if name == "" || name == "-" {
			continue
		}
		prop := map[string]any{}
		if f.Type != reflect.TypeOf(jsonx.RawMessage(nil)) {
			prop["type"] = jsonSchemaType(f.Type)
		}
		if desc := strings.TrimSpace(f.Tag.Get("doc")); desc != "" {
			prop["description"] = desc
		}
		props[name] = prop
		if hasBinding(f, "required") {
			required = append(required, name)
		}
	}
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func tagParamName(f reflect.StructField) string {
	for _, tag := range []string{"query", "form", "json"} {
		if raw := f.Tag.Get(tag); raw != "" {
			name, _, _ := strings.Cut(raw, ",")
			return name
		}
	}
	return ""
}

func jsonTagName(f reflect.StructField) string {
	raw := f.Tag.Get("json")
	if raw == "" {
		return ""
	}
	name, _, _ := strings.Cut(raw, ",")
	return name
}

func hasBinding(f reflect.StructField, rule string) bool {
	for _, tag := range []string{"binding", "validate"} {
		for _, part := range strings.Split(f.Tag.Get(tag), ",") {
			if strings.TrimSpace(part) == rule {
				return true
			}
		}
	}
	return false
}

func jsonSchemaType(t reflect.Type) string {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return "object"
	}
	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		return "array"
	default:
		return "object"
	}
}

// 展开未命名的内嵌请求字段，显式命名和忽略的字段维持原有边界。
func discoveryFields(t reflect.Type, name func(reflect.StructField) string, path []reflect.Type) []reflect.StructField {
	for _, parent := range path {
		if parent == t {
			return nil
		}
	}
	path = append(path, t)
	var fields []reflect.StructField
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous && name(f) == "" {
			nested := f.Type
			if nested.Kind() == reflect.Pointer {
				nested = nested.Elem()
			}
			if nested.Kind() == reflect.Struct {
				fields = append(fields, discoveryFields(nested, name, path)...)
				continue
			}
		}
		fields = append(fields, f)
	}
	return fields
}
