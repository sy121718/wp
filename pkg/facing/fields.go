package facing

// FieldError 只声明输入字段名与消息事实，不附带用户提交的字段值。
type FieldError interface {
	error
	FieldMessages() map[string]Msg
}

type fieldError struct {
	error
	fields map[string]Msg
}

func (e *fieldError) Unwrap() error                 { return e.error }
func (e *fieldError) FieldMessages() map[string]Msg { return e.fields }

// WithFields 保留原始错误链及其 HTTP 状态。
func WithFields(err error, fields map[string]Msg) error {
	if err == nil || len(fields) == 0 {
		return err
	}
	return &fieldError{error: err, fields: fields}
}
