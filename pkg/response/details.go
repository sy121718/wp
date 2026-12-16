package response

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// FieldDetail 是机器可读的字段级错误：数据消费者按 field 定位、按 code 判定，
// 不解析主 message 的自然语言。
type FieldDetail struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// OpenAPIErrorData 是 Open API v1 的失败响应 data 形状：
// {errorKey, hint, details:[{field, code, message}]}。非字段级错误 details 为空。
type OpenAPIErrorData struct {
	ErrorKey string        `json:"errorKey"`
	Hint     string        `json:"hint,omitempty"`
	Details  []FieldDetail `json:"details,omitempty"`
}

// DryRunResult 是 Open API v1 写操作预演（?dryRun=true）的标准返回事实。
type DryRunResult struct {
	DryRun           bool     `json:"dryRun"`
	Summary          string   `json:"summary"`
	WouldAffectCount int      `json:"wouldAffectCount"`
	Warnings         []string `json:"warnings,omitempty"`
	DiffPreview      any      `json:"diffPreview,omitempty"`
	PreviewURL       string   `json:"previewUrl,omitempty"`
}

// FieldDetailsOf 把 validator 校验错误翻译成字段级明细；非校验错误返回 nil。
//
// message 只用「字段 + 规则」的机器事实拼出归口说明，不取界面词条：词条需要请求语言，
// 而字段明细的首要消费者是脚本与 AI。主 message 仍由统一出口按请求语言取词。
func FieldDetailsOf(err error) []FieldDetail {
	var ve validator.ValidationErrors
	if !errors.As(err, &ve) {
		return nil
	}
	out := make([]FieldDetail, 0, len(ve))
	for _, fe := range ve {
		field := fe.Field()
		if ns := fe.StructNamespace(); ns != "" {
			// StructNamespace 形如 CreateReq.Name；去掉结构体前缀只留字段路径。
			if i := strings.Index(ns, "."); i >= 0 && i+1 < len(ns) {
				field = ns[i+1:]
			}
		}
		code := fe.Tag()
		msg := field + " " + describeValidationRule(code, fe.Param())
		out = append(out, FieldDetail{Field: field, Code: code, Message: msg})
	}
	return out
}

func describeValidationRule(tag, param string) string {
	switch tag {
	case "required":
		return "is required"
	case "oneof":
		return "must be one of: " + param
	case "min":
		return "must be >= " + param
	case "max":
		return "must be <= " + param
	case "gt":
		return "must be > " + param
	case "gte":
		return "must be >= " + param
	case "lt":
		return "must be < " + param
	case "lte":
		return "must be <= " + param
	case "email":
		return "must be a valid email"
	case "url":
		return "must be a valid URL"
	default:
		if param != "" {
			return "failed rule " + tag + "(" + param + ")"
		}
		return "failed rule " + tag
	}
}

// OpenAPIError 写出 Open API v1 的失败响应：真实状态码 + 统一信封 + 结构化 data。
//
// message 走共享取词（缺词退归口文案），errorKey 保留机器事实，details 给字段级明细。
func OpenAPIError(c *web.Ctx, status int, messageKey, hint string, details []FieldDetail) {
	if c == nil || c.Written() {
		return
	}
	if status <= 0 {
		status = http.StatusInternalServerError
	}
	message := messageKey
	if messageKey == InternalKey {
		message = translate(c, InternalKey)
	} else {
		message = businessText(c, "openapi", facing.Fact{Key: messageKey, Fallback: "", Business: true})
	}
	c.JSON(status, Response{
		Code:    status,
		Message: message,
		Data:    OpenAPIErrorData{ErrorKey: messageKey, Hint: hint, Details: details},
	})
}

// OpenAPIInvalidParams 是 Open API v1 参数错误的统一出口：状态 400 或 409 由调用方给。
func OpenAPIInvalidParams(c *web.Ctx, hint string, details []FieldDetail) {
	OpenAPIError(c, http.StatusBadRequest, enums.ErrInvalidParams, hint, details)
}

// OpenAPIBindError 是 Open API v1 请求绑定或基础校验失败的统一出口：请求体超限返回 413，
// 自定义 Validate 业务错误保留真实状态码，其余一律返回 400 与字段级 details。
func OpenAPIBindError(c *web.Ctx, err error) {
	var bodyLimit *http.MaxBytesError
	if errors.As(err, &bodyLimit) {
		OpenAPIError(c, http.StatusRequestEntityTooLarge, enums.ErrInvalidParams, err.Error(), nil)
		return
	}
	details := FieldDetailsOf(err)
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		status := ErrorStatus(err)
		if status == http.StatusInternalServerError {
			status = http.StatusBadRequest
		}
		key := strings.TrimSpace(strings.SplitN(fact.Key, "|", 2)[0])
		if key == "" {
			key = enums.ErrInvalidParams
		}
		OpenAPIError(c, status, key, "", details)
		return
	}
	OpenAPIInvalidParams(c, err.Error(), details)
}

// FieldDetailsFromType 按 DTO 类型生成「必填字段」的空 details 说明，供发现端点标注参数。
// 只在文档侧使用，不参与请求判定。
func FieldDetailsFromType(t reflect.Type) []FieldDetail {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	out := make([]FieldDetail, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		name := jsonFieldName(f)
		if name == "" || name == "-" {
			continue
		}
		required := strings.Contains(f.Tag.Get("binding"), "required")
		if !required {
			continue
		}
		out = append(out, FieldDetail{Field: name, Code: "required", Message: fmt.Sprintf("%s is required", name)})
	}
	return out
}

func jsonFieldName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "" {
		tag = f.Tag.Get("form")
	}
	if tag == "" {
		return ""
	}
	name, _, _ := strings.Cut(tag, ",")
	return name
}

// OpenAPIErrorAuto 是 Open API v1 的业务错误统一出口：按错误事实取状态码与 key，
// 响应带结构化 errorKey 与字段级 details（validator 错误时自动填充）。
func OpenAPIErrorAuto(c *web.Ctx, scene string, err error) {
	status := ErrorStatus(err)
	details := FieldDetailsOf(err)
	key := InternalKey
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		key = strings.TrimSpace(strings.SplitN(fact.Key, "|", 2)[0])
		if key == "" {
			key = InternalKey
		}
		if status == http.StatusInternalServerError {
			status = http.StatusBadRequest
		}
	} else if len(details) > 0 {
		OpenAPIInvalidParams(c, "", details)
		return
	} else {
		if scene == "" {
			scene = "http"
		}
		logInternalError(c, scene, "handler 内部错误", err)
	}
	OpenAPIError(c, status, key, "", details)
}
