package web

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/validate"
)

// ErrFormContentType 表示请求声明的编码不是表单。
var ErrFormContentType = errors.New("web: 表单端点只接受 application/x-www-form-urlencoded 或 multipart/form-data")

// ErrEmptyJSONBody 表示 JSON 端点的请求体为空。
var ErrEmptyJSONBody = errors.New("web: JSON 端点请求体为空")

// defaultMultipartMemory 与 gin 的默认值一致（32 MiB），超出落磁盘临时文件。
const defaultMultipartMemory = 32 << 20

// requestForm 只解析请求体。表单分支探测与随后 DTO 绑定复用同一份值。
func requestForm(req *http.Request, multipartOnly bool) (url.Values, map[string][]*multipart.FileHeader, error) {
	mt, ok := formMediaType(req)
	if multipartOnly && mt != "multipart/form-data" {
		return nil, nil, ErrNotMultipart
	}
	if !ok {
		return nil, nil, ErrFormContentType
	}
	var values url.Values
	var files map[string][]*multipart.FileHeader
	if mt == "multipart/form-data" {
		if req.MultipartForm == nil {
			if err := req.ParseMultipartForm(defaultMultipartMemory); err != nil {
				return nil, nil, err
			}
		}
		if req.MultipartForm != nil {
			values = req.MultipartForm.Value
			files = req.MultipartForm.File
		}
	} else {
		if req.PostForm == nil {
			if err := req.ParseForm(); err != nil {
				return nil, nil, err
			}
		}
		// PostForm 只含正文，Form 还会混入查询串。
		values = req.PostForm
	}
	return values, files, nil
}

// HasFormField 仅报告表单正文是否包含指定字段，空串也算提交。
func (c *Ctx) HasFormField(name string) (bool, error) {
	values, _, err := requestForm(c.req, false)
	return values.Has(name), err
}

func bindForm(req *http.Request, dst any, multipartOnly bool, before ...func(url.Values) error) error {
	values, files, err := requestForm(req, multipartOnly)
	if err != nil {
		return err
	}
	for _, check := range before {
		if err := check(values); err != nil {
			return err
		}
	}
	if files != nil {
		if err := bindMultipartFiles(dst, files); err != nil {
			return err
		}
	}
	return fillStruct(dst, values, "form")
}

func bindQuery(req *http.Request, dst any) error {
	if req == nil {
		return errors.New("web: 缺少请求")
	}
	return fillStruct(dst, req.URL.Query(), "query")
}

func bindJSON(req *http.Request, dst any) error {
	if req == nil || req.Body == nil {
		return ErrEmptyJSONBody
	}
	payload, err := io.ReadAll(req.Body)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(payload)) == 0 {
		return ErrEmptyJSONBody
	}
	if err := json.Unmarshal(payload, dst); err != nil {
		return err
	}
	return validateJSONTarget(dst)
}

// validateJSONTarget 在 JSON 绑定成功后执行 DTO 的 binding tag 校验。
//
// Ctx.BindJSONInto 与 binding.JSON 共用此处的结构体校验，后者另行执行 DTO 的 Validate。
// 非结构体目标（map、切片等）没有 tag 可校验，保持原有绑定语义不变。
func validateJSONTarget(dst any) error {
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return nil
	}
	return validate.Validate(dst)
}

// formMediaType 解析 Content-Type 并判断是否为两种表单编码之一。
//
// 必须 ParseMediaType 后精确比较：前缀匹配会把
// `application/x-www-form-urlencoded+json` 当成表单，于是非表单请求体
// 退回零值表单并静默成功。
func formMediaType(req *http.Request) (string, bool) {
	if req == nil {
		return "", false
	}
	raw := strings.TrimSpace(req.Header.Get("Content-Type"))
	if raw == "" {
		return "", false
	}
	mt, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return "", false
	}
	switch mt {
	case "multipart/form-data", "application/x-www-form-urlencoded":
		return mt, true
	default:
		return mt, false
	}
}

// 字段转换失败时仅把已声明的输入名交给绑定层，不解析错误文本或回显输入值。
type fieldBindError struct {
	error
	name string
}

func (e *fieldBindError) Unwrap() error     { return e.error }
func (e *fieldBindError) InputName() string { return e.name }

// fillStruct 把 url.Values 填进结构体：按 tag 名匹配，缺字段保持零值。
func fillStruct(dst any, values url.Values, tagName string) error {
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return errors.New("web: 绑定目标必须是非空指针")
	}
	elem := rv.Elem()
	if elem.Kind() != reflect.Struct {
		return errors.New("web: 绑定目标必须指向结构体")
	}
	t := elem.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		// 内嵌结构体按字段展开绑定：gin 的绑定器同样递归匿名嵌入，
		// 顶层只按 tag 跳过的做法会让 MailContactDeleteForm 这类
		// 「顶层 id + 内嵌 MailContactBulkForm{IDs...}」的表单整段绑不上。
		if field.Anonymous && field.Type.Kind() == reflect.Struct {
			if err := fillStruct(elem.Field(i).Addr().Interface(), values, tagName); err != nil {
				return fmt.Errorf("内嵌字段 %s: %w", field.Name, err)
			}
			continue
		}
		if field.PkgPath != "" {
			continue // 未导出字段不参与绑定
		}
		// 返回列表的条件只从本次解析的查询串提取，忽略客户端拼好的 ListQuery。
		if tagName == "query" && field.Name == "ListQuery" {
			if keys, ok := field.Tag.Lookup("listquery"); ok {
				if field.Type.Kind() != reflect.String {
					return errors.New("web: listquery 需要字符串字段")
				}
				selected := url.Values{}
				for key := range strings.SplitSeq(keys, ",") {
					key = strings.TrimSpace(key)
					// 只有显式声明 [] 的多选条件保留全部非空值，普通键仍只取首值。
					if name, multi := strings.CutSuffix(key, "[]"); multi && name != "" {
						for _, value := range values[name] {
							if value = strings.TrimSpace(value); value != "" {
								selected.Add(name, value)
							}
						}
						continue
					}
					if value := strings.TrimSpace(values.Get(key)); key != "" && value != "" {
						selected.Set(key, value)
					}
				}
				elem.Field(i).SetString(selected.Encode())
				continue
			}
		}
		if tagName == "form" {
			if prefix := field.Tag.Get("formPrefix"); prefix != "" {
				// 动态控件只接收声明前缀下的键，保留每个键的全部值及其顺序。
				dest, ok := elem.Field(i).Addr().Interface().(*map[string][]string)
				if !ok {
					return fmt.Errorf("字段 %s 的 formPrefix 需要 map[string][]string", field.Name)
				}
				for key, items := range values {
					if id, found := strings.CutPrefix(key, prefix); found && id != "" {
						if *dest == nil {
							*dest = make(map[string][]string)
						}
						(*dest)[id] = append([]string(nil), items...)
					}
				}
				continue
			}
			if source := field.Tag.Get("formBlank"); source != "" {
				if field.Type.Kind() != reflect.Bool {
					return fmt.Errorf("字段 %s 的 formBlank 需要布尔值", field.Name)
				}
				elem.Field(i).SetBool(values.Has(source) && strings.TrimSpace(values.Get(source)) == "")
				continue
			}
		}
		name := fieldTag(field, tagName)
		if name == "-" || name == "" {
			continue // 无显式 tag 时不猜测字段名：表单名必须与 tag 一致
		}
		raw := values[name]
		_, option, _ := strings.Cut(field.Tag.Get(tagName), ",")
		if err := setInput(elem.Field(i), raw, option); err != nil {
			return &fieldBindError{error: fmt.Errorf("字段 %s: %w", field.Name, err), name: name}
		}
	}
	return nil
}

func fieldTag(field reflect.StructField, tagName string) string {
	tag := field.Tag.Get(tagName)
	if tag == "" && tagName != "form" {
		// 查询串绑定与 gin 的 ShouldBindQuery 一致：优先 query tag，没有就退回 form tag。
		tag = field.Tag.Get("form")
	}
	if i := strings.Index(tag, ","); i >= 0 {
		tag = tag[:i]
	}
	return tag
}

// setInput 只应用当前协议显式声明的选项。查询参数沿用 form 字段名时不继承表单转换规则。
func setInput(field reflect.Value, raw []string, option string) error {
	// 只接受无符号十进制文本，非法值（含符号或溢出）沿用声明的默认值。
	if fallback, ok := strings.CutPrefix(option, "digits="); ok {
		if field.Kind() != reflect.Int {
			return errors.New("digits 需要 int")
		}
		if len(raw) > 0 {
			if v, err := strconv.ParseUint(raw[0], 10, field.Type().Bits()-1); err == nil {
				field.SetInt(int64(v))
				return nil
			}
		}
		return setField(field, []string{fallback})
	}
	if fallback, ok := strings.CutPrefix(option, "default="); ok {
		if len(raw) > 0 {
			if val := strings.TrimSpace(raw[0]); val != "" && setField(field, []string{val}) == nil {
				return nil
			}
		}
		return setField(field, []string{fallback})
	}
	if len(raw) == 0 {
		return nil
	}
	if checked, ok := strings.CutPrefix(option, "checkbox="); ok {
		if field.Kind() != reflect.Bool || checked == "" {
			return errors.New("checkbox 需要布尔字段与非空勾选值")
		}
		field.SetBool(raw[0] == checked)
		return nil
	}
	switch option {
	case "":
	case "trim":
		return setField(field, []string{strings.TrimSpace(raw[0])})
	case "single":
		if len(raw) > 1 {
			return errors.New("参数只能出现一次")
		}
	case "checkbox":
		if field.Kind() != reflect.Bool {
			return errors.New("checkbox 需要布尔值")
		}
		switch strings.ToLower(strings.TrimSpace(raw[0])) {
		case "1", "true", "on", "yes":
			field.SetBool(true)
		default:
			field.SetBool(false)
		}
		return nil
	case "omitblank":
		if strings.TrimSpace(raw[0]) == "" {
			return nil
		}
		return setField(field, []string{strings.TrimSpace(raw[0])})
	case "json":
		text := strings.TrimSpace(raw[0])
		if text == "" {
			return nil
		}
		return json.Unmarshal([]byte(text), field.Addr().Interface())
	default:
		return fmt.Errorf("未知表单选项 %s", option)
	}
	return setField(field, raw)
}

// setField 按目标类型转换表单值：取第一个值，切片用全部值。
func setField(fv reflect.Value, raw []string) error {
	if len(raw) == 0 {
		return nil
	}
	switch fv.Kind() {
	case reflect.Pointer:
		// 可选字段（*int / *string / *bool）按值类型逐层分配后赋值；未提交则保持 nil。
		if fv.IsNil() {
			fv.Set(reflect.New(fv.Type().Elem()))
		}
		if raw[0] == "" {
			// 显式提交空值：字段存在但内容为空 → 零值指针，而不是 nil 也不是解析失败。
			return nil
		}
		return setField(fv.Elem(), raw)
	case reflect.String:
		fv.SetString(raw[0])
		return nil
	case reflect.Bool:
		if strings.TrimSpace(raw[0]) == "" {
			return nil
		}
		v, err := strconv.ParseBool(raw[0])
		if err != nil {
			return fmt.Errorf("不是合法布尔值：%q", raw[0])
		}
		fv.SetBool(v)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if strings.TrimSpace(raw[0]) == "" {
			return nil
		}
		v, err := strconv.ParseInt(raw[0], 10, fv.Type().Bits())
		if err != nil {
			return fmt.Errorf("不是合法整数：%q", raw[0])
		}
		fv.SetInt(v)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if strings.TrimSpace(raw[0]) == "" {
			return nil
		}
		v, err := strconv.ParseUint(raw[0], 10, fv.Type().Bits())
		if err != nil {
			return fmt.Errorf("不是合法无符号整数：%q", raw[0])
		}
		fv.SetUint(v)
		return nil
	case reflect.Float32, reflect.Float64:
		if strings.TrimSpace(raw[0]) == "" {
			return nil
		}
		v, err := strconv.ParseFloat(raw[0], fv.Type().Bits())
		if err != nil {
			return fmt.Errorf("不是合法小数：%q", raw[0])
		}
		fv.SetFloat(v)
		return nil
	case reflect.Slice:
		out := reflect.MakeSlice(fv.Type(), len(raw), len(raw))
		for i, item := range raw {
			if err := setField(out.Index(i), []string{item}); err != nil {
				return err
			}
		}
		fv.Set(out)
		return nil
	default:
		return fmt.Errorf("不支持的字段类型 %s", fv.Type())
	}
}

// bindMultipartFiles 把上传文件回填到 `*multipart.FileHeader` 与 `[]*multipart.FileHeader` 字段。
func bindMultipartFiles(dst any, files map[string][]*multipart.FileHeader) error {
	if len(files) == 0 {
		return nil
	}
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("web: 绑定目标必须指向结构体")
	}
	elem := rv.Elem()
	fileHeaderType := reflect.TypeOf(&multipart.FileHeader{})
	for i := 0; i < elem.NumField(); i++ {
		field := elem.Type().Field(i)
		if field.Anonymous && field.Type.Kind() == reflect.Struct {
			if err := bindMultipartFiles(elem.Field(i).Addr().Interface(), files); err != nil {
				return err
			}
			continue
		}
		if !field.IsExported() {
			continue
		}
		name := fieldTag(field, "form")
		if name == "" {
			continue
		}
		uploaded := files[name]
		if len(uploaded) == 0 {
			continue
		}
		fv := elem.Field(i)
		switch {
		case fv.Type() == fileHeaderType:
			fv.Set(reflect.ValueOf(uploaded[0]))
		case fv.Type() == reflect.SliceOf(fileHeaderType):
			out := reflect.MakeSlice(fv.Type(), len(uploaded), len(uploaded))
			for j, fh := range uploaded {
				out.Index(j).Set(reflect.ValueOf(fh))
			}
			fv.Set(out)
		}
	}
	return nil
}
