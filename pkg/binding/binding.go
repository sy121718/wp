package binding

import (
	"errors"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"strings"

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

func wrapBindErr(err error) error {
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
		cause:  err,
		fact:   facing.New(enums.ErrInvalidParams),
		status: http.StatusBadRequest,
	}
}

// formMediaType 解析请求声明的媒体类型，并回答它是否就是两种表单编码之一。
//
// 必须解析后精确比较，不能用前缀匹配：`application/x-www-form-urlencoded+json` 与
// `application/x-www-form-urlencodedgarbage` 都以表单前缀开头，前缀匹配会把它们
// 当成表单，于是非表单请求体退回零值表单并静默成功 —— 带默认值的 DTO（偏好页大小、
// 通知开关）会把「用户没提交」写成「用户要求默认值」。
func formMediaType(c *web.Ctx) (string, bool) {
	if c == nil || c.Request() == nil {
		return "", false
	}
	raw := strings.TrimSpace(c.GetHeader("Content-Type"))
	if raw == "" {
		return "", false
	}
	mt, _, err := mime.ParseMediaType(raw)
	if err != nil {
		// 媒体类型本身不合法（含 `;garbage` 之外的畸形串）：无法证明它是表单。
		return "", false
	}
	switch mt {
	case "multipart/form-data", "application/x-www-form-urlencoded":
		return mt, true
	default:
		return mt, false
	}
}

type QueryBinder interface {
	BindQuery(url.Values) error
}

// JSON 绑定并校验 JSON 请求体（自动设 Cache-Control: no-store 与执行 Validate，并将绑定错包装为 400 参数事实）。
func JSON[T any](c *web.Ctx) (*T, error) {
	req, err := parseJSONRaw[T](c)
	if err != nil {
		return req, wrapBindErr(err)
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
		return req, wrapBindErr(err)
	}
	return req, nil
}

// ParseQuery 是旧的查询串绑定入口（与 Query[T] 同样执行 Validate，供未迁移调用点过渡使用）。
func ParseQuery[T any](c *web.Ctx) (*T, error) {
	return parseQueryRaw[T](c)
}

func parseQueryRaw[T any](c *web.Ctx) (*T, error) {
	if c == nil {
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
	if c == nil {
		var req T
		return &req, wrapBindErr(ErrFormContentType)
	}
	c.SetHeader("Cache-Control", "no-store")
	mt, ok := formMediaType(c)
	if !ok {
		var req T
		return &req, wrapBindErr(ErrFormContentType)
	}
	if mt == "multipart/form-data" {
		if err := c.Request().ParseMultipartForm(32 << 20); err != nil {
			var req T
			return &req, wrapBindErr(err)
		}
	} else {
		if err := c.Request().ParseForm(); err != nil {
			var req T
			return &req, wrapBindErr(err)
		}
	}
	var probe T
	if p, ok := any(&probe).(PresenceValidator); ok {
		if err := p.ValidatePresence(bodyValues(c)); err != nil {
			return &probe, wrapBindErr(err)
		}
	}
	req, err := parseFormRaw[T](c)
	if err != nil {
		return req, wrapBindErr(err)
	}
	return req, nil
}

// ParseForm 是显式表单绑定入口：与 Form[T] 同样设置 Cache-Control: no-store、执行 ValidatePresence 与 Validate。
func ParseForm[T any](c *web.Ctx) (*T, error) {
	if c != nil {
		c.SetHeader("Cache-Control", "no-store")
	}
	return parseFormRaw[T](c)
}

func parseFormRaw[T any](c *web.Ctx) (*T, error) {
	if c == nil {
		var req T
		return &req, ErrFormContentType
	}
	// 表单绑定由底座实现：只读 body、按声明编码选 urlencoded 或 multipart。
	req, err := c.Form[T]()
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
	if p, ok := any(req).(PresenceValidator); ok {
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
