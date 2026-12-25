package binding

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/validate"
	"go_wp/pkg/web"
)

type FormBinder interface {
	BindForm(url.Values) error
}

// Validator 由 DTO 实现，在字段绑定与 tag 校验之后执行跨字段基础校验。
type Validator interface {
	Validate() error
}

type bindError struct {
	cause  error
	fact   *facing.Error
	status int
}

// Error 只给参数事实的 key：对外文案由词库取词，绑定细节（字段名、gin 原文、JSON
// 语法位置）留在 Unwrap 里供日志排查，不进响应。
func (e *bindError) Error() string {
	if e.fact != nil {
		return e.fact.Error()
	}
	return enums.ErrInvalidParams
}
func (e *bindError) Unwrap() error   { return e.cause }
func (e *bindError) HTTPStatus() int { return e.status }
func (e *bindError) Facing() (string, string) {
	if e.fact == nil {
		return enums.ErrInvalidParams, ""
	}
	return e.fact.Facing()
}

func wrapBindErr(err error, req any, tag string) error {
	if err == nil {
		return nil
	}
	var bodyLimit *http.MaxBytesError
	if errors.As(err, &bodyLimit) {
		return err
	}
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		if _, hasStatus := facing.StatusOf(err); hasStatus {
			return err
		}
		return facing.WithStatus(err, http.StatusBadRequest)
	}
	return &bindError{
		cause:  facing.WithFields(err, inputFields(err, req, tag)),
		fact:   facing.New(enums.ErrInvalidParams),
		status: http.StatusBadRequest,
	}
}

// inputFields 只认 DTO 显式声明的输入名。嵌套字段归属顶层输入，不回传 Go 字段名、规则与值。
func inputFields(err error, req any, tag string) map[string]facing.Msg {
	var input interface{ InputName() string }
	invalid := facing.Msg{Key: enums.ErrInvalidParams}
	if errors.As(err, &input) {
		return map[string]facing.Msg{input.InputName(): invalid}
	}
	var failures validator.ValidationErrors
	if !errors.As(err, &failures) {
		return nil
	}
	typ := reflect.TypeOf(req).Elem()
	if typ.Kind() != reflect.Struct {
		return nil
	}
	fields := make(map[string]facing.Msg, len(failures))
	for _, failure := range failures {
		current := typ
		path := strings.TrimPrefix(failure.StructNamespace(), typ.Name()+".")
		for _, part := range strings.Split(path, ".") {
			fieldName, _, _ := strings.Cut(part, "[")
			field, ok := current.FieldByName(fieldName)
			if !ok || !field.IsExported() {
				break
			}
			name, _, _ := strings.Cut(field.Tag.Get(tag), ",")
			if tag == "query" && name == "" {
				name, _, _ = strings.Cut(field.Tag.Get("form"), ",")
			}
			if name == "-" {
				break
			}
			if name != "" {
				fields[name] = invalid
				break
			}
			if !field.Anonymous || field.Type.Kind() != reflect.Struct {
				break
			}
			current = field.Type
		}
	}
	return fields
}

type QueryBinder interface {
	BindQuery(url.Values) error
}

// JSON 绑定并校验 JSON 请求体（自动设 Cache-Control: no-store 与执行 Validate，并将绑定错包装为 400 参数事实）。
func JSON[T any](c *web.Ctx) (*T, error) {
	req, err := parseJSONRaw[T](c)
	if err != nil {
		return req, wrapBindErr(err, req, "json")
	}
	return req, nil
}

// ParseJSON 是显式 JSON 绑定入口：与 JSON[T] 同样设置 Cache-Control: no-store 并执行 Validate，
// 供需要显式错误处理的调用点使用（不包装原始绑定错）。
func ParseJSON[T any](c *web.Ctx) (*T, error) {
	return parseJSONRaw[T](c)
}

func parseJSONRaw[T any](c *web.Ctx) (*T, error) {
	if c == nil {
		var req T
		return &req, web.ErrEmptyJSONBody
	}
	c.SetHeader("Cache-Control", "no-store")
	req, err := c.BindJSON[T]()
	if err != nil {
		return req, err
	}
	if v, ok := any(req).(Validator); ok {
		if err := v.Validate(); err != nil {
			return req, err
		}
	}
	return req, nil
}

// Query 绑定并校验查询串（只读 URL query，自动执行 Validate，并将绑定错包装为 400 参数事实）。
func Query[T any](c *web.Ctx) (*T, error) {
	req, err := parseQueryRaw[T](c)
	if err != nil {
		return req, wrapBindErr(err, req, "query")
	}
	return req, nil
}

// ParseQuery 是旧的查询串绑定入口（与 Query[T] 同样执行 Validate，供未迁移调用点过渡使用）。
func ParseQuery[T any](c *web.Ctx) (*T, error) {
	return parseQueryRaw[T](c)
}

func parseQueryRaw[T any](c *web.Ctx) (*T, error) {
	if c == nil || c.Request() == nil || c.Request().URL == nil {
		var req T
		return &req, errors.New("binding: 缺少请求")
	}
	req, err := c.BindQuery[T]()
	if err != nil {
		return req, err
	}
	if b, ok := any(req).(QueryBinder); ok {
		if err := b.BindQuery(c.Request().URL.Query()); err != nil {
			return req, err
		}
	}
	applyListQuery(c, req)
	// 查询串与表单同一套基础校验：枚举、范围这类判据在绑定期收敛，
	// 不能把非法值放进去让 service 事后猜。
	if err := validate.Validate(req); err != nil {
		return req, err
	}
	if v, ok := any(req).(Validator); ok {
		if err := v.Validate(); err != nil {
			return req, err
		}
	}
	return req, nil
}

// ErrFormContentType 表示请求声明的编码不是表单。
//
// 单独给一个可判定的错误：调用方统一回 400 即可，不需要解析错误文案。
var ErrFormContentType = errors.New("binding: 表单端点只接受 application/x-www-form-urlencoded 或 multipart/form-data")

// Form 是显式表单绑定与校验统一入口：只读 body、自动设 Cache-Control: no-store、
// 自动执行 ValidatePresence / FormBinder / binding tag 校验 / DTO Validate()，并将原始绑定错包装为 400 参数事实。
func Form[T any](c *web.Ctx) (*T, error) {
	req, err := parseFormRaw[T](c, true)
	return req, wrapBindErr(err, req, "form")
}

// ParseForm 保留原始绑定错误，字段和自定义绑定完成后再做存在性检查。
func ParseForm[T any](c *web.Ctx) (*T, error) {
	return parseFormRaw[T](c, false)
}

func parseFormRaw[T any](c *web.Ctx, presenceFirst bool) (*T, error) {
	req := new(T)
	if c == nil {
		return req, ErrFormContentType
	}
	c.SetHeader("Cache-Control", "no-store")
	p, _ := any(req).(PresenceValidator)
	var err error
	if presenceFirst && p != nil {
		err = c.BindFormInto(req, p.ValidatePresence)
	} else {
		err = c.BindFormInto(req)
	}
	if err != nil {
		// 只有「编码不符」换成可判定的 ErrFormContentType；缺 boundary 等解析失败原样透出。
		if errors.Is(err, web.ErrFormContentType) {
			return req, ErrFormContentType
		}
		return req, err
	}
	if b, ok := any(req).(FormBinder); ok {
		if err := b.BindForm(bodyValues(c)); err != nil {
			return req, err
		}
	}
	// 必填与基础校验在绑定之后立刻执行。
	if !presenceFirst && p != nil {
		if err := p.ValidatePresence(bodyValues(c)); err != nil {
			return req, err
		}
	}
	if err := validate.Validate(req); err != nil {
		return req, err
	}
	if v, ok := any(req).(Validator); ok {
		if err := v.Validate(); err != nil {
			return req, err
		}
	}
	return req, nil
}

// bodyValues 返回请求体里的表单值：urlencoded 用 PostForm，
// multipart 解析后值在 MultipartForm.Value，PostForm 不会自动合并。
// 两者都只来自 body，不混入查询串。
func bodyValues(c *web.Ctx) url.Values {
	if c == nil || c.Request() == nil {
		return url.Values{}
	}
	if c.Request().MultipartForm != nil {
		return url.Values(c.Request().MultipartForm.Value)
	}
	return c.Request().PostForm
}

func listQueryTag(req any) []string {
	t := reflect.TypeOf(req)
	if t == nil {
		return nil
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	f, ok := t.FieldByName("ListQuery")
	if !ok {
		return nil
	}
	return splitKeys(f.Tag.Get("listquery"))
}

func applyListQuery(c *web.Ctx, req any) {
	keys := listQueryTag(req)
	if len(keys) == 0 {
		return
	}
	rv := reflect.ValueOf(req)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return
	}
	f := rv.FieldByName("ListQuery")
	if !f.IsValid() || f.Kind() != reflect.String || !f.CanSet() {
		return
	}
	f.SetString(ListQuery(c, keys...))
}

func splitKeys(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if k := strings.TrimSpace(p); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// PresenceValidator 由 DTO 实现，声明「哪些字段必须有值」。
type PresenceValidator interface {
	ValidatePresence(url.Values) error
}
