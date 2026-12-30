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

// JSON 绑定并校验 JSON 请求体（自动设 Cache-Control: no-store 与执行 Validate，并将绑定错包装为 400 参数事实）。
func JSON[T any](c *web.Ctx) (*T, error) {
	if c == nil {
		req := new(T)
		return req, wrapBindErr(web.ErrEmptyJSONBody, req, "json")
	}
	c.NoStore()
	req, err := c.BindJSON[T]()
	return req, validateBound(req, err, "json")
}

// Query 绑定并校验查询串（只读 URL query，自动执行 Validate，并将绑定错包装为 400 参数事实）。
func Query[T any](c *web.Ctx) (*T, error) {
	if c == nil || c.Request() == nil || c.Request().URL == nil {
		req := new(T)
		return req, wrapBindErr(errors.New("binding: 缺少请求"), req, "query")
	}
	req, err := c.BindQuery[T]()
	return req, validateFields(req, err, "query")
}

// ErrFormContentType 表示请求声明的编码不是表单。
//
// 单独给一个可判定的错误：调用方统一回 400 即可，不需要解析错误文案。
var ErrFormContentType = errors.New("binding: 表单端点只接受 application/x-www-form-urlencoded 或 multipart/form-data")

// HasFormField 用于同一路由按字段存在性选择不同 DTO；解析失败必须在分支之前返回。
func HasFormField(c *web.Ctx, name string) (bool, error) {
	if c == nil {
		return false, wrapBindErr(ErrFormContentType, nil, "form")
	}
	c.NoStore()
	present, err := c.HasFormField(name)
	if errors.Is(err, web.ErrFormContentType) {
		err = ErrFormContentType
	}
	return present, wrapBindErr(err, nil, "form")
}

// Form 是显式表单绑定与校验统一入口：只读 body、自动设 Cache-Control: no-store、
// 自动执行 ValidatePresence / 字段转换 / binding tag 校验 / DTO Validate()，并将原始绑定错包装为 400 参数事实。
func Form[T any](c *web.Ctx) (*T, error) {
	req := new(T)
	return req, bindForm(c, req)
}

// 按 DTO 保留类型化分配，所有表单共享同一份解析和校验逻辑。
func bindForm(c *web.Ctx, req any) error {
	if c == nil {
		return wrapBindErr(ErrFormContentType, req, "form")
	}
	c.NoStore()
	var err error
	if p, ok := req.(PresenceValidator); ok {
		err = c.BindFormInto(req, p.ValidatePresence)
	} else {
		err = c.BindFormInto(req)
	}
	if errors.Is(err, web.ErrFormContentType) {
		err = ErrFormContentType
	}
	return validateFields(req, err, "form")
}

// 表单和查询串在解码成功后校验字段，JSON 解码器已执行这一层。
func validateFields(req any, err error, tag string) error {
	if err == nil {
		err = validate.Validate(req)
	}
	return validateBound(req, err, tag)
}

// 各协议完成解码与字段约束后只执行一次 DTO 校验，错误链保留底层原因。
func validateBound(req any, err error, tag string) error {
	if err == nil {
		if v, ok := req.(Validator); ok {
			err = v.Validate()
		}
	}
	return wrapBindErr(err, req, tag)
}

// PresenceValidator 由 DTO 实现，声明「哪些字段必须有值」。
type PresenceValidator interface {
	ValidatePresence(url.Values) error
}
