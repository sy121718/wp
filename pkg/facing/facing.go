package facing

import "errors"

type Error struct {
	key      string
	fallback string
}

func New(key string) *Error {
	return &Error{key: key}
}

// NewMessage 构造带兜底文案的错误事实，供共享失败出口按当前语言取词。
func NewMessage(key, fallback string) *Error {
	return &Error{key: key, fallback: fallback}
}

func (e *Error) Error() string { return e.key }

func (e *Error) Is(target error) bool {
	if target == nil {
		return false
	}
	return KeyOf(target) == KeyOf(e)
}

func (e *Error) Facing() (key, fallback string) { return e.key, e.fallback }

type Labeled struct {
	Label string
	Msg   Msg
}

type fallbackError struct {
	error
	key, fallback string
}

func (e *fallbackError) Unwrap() error            { return e.error }
func (e *fallbackError) Facing() (string, string) { return e.key, e.fallback }

// WithFallback 只为显式声明的消息补充缺失的兜底，保留原有错误身份、状态及明细。
func WithFallback(err error, fallback string) error {
	var src Source
	if fallback == "" || !errors.As(err, &src) {
		return err
	}
	key, existing := src.Facing()
	if key == "" || existing != "" {
		return err
	}
	return &fallbackError{error: err, key: key, fallback: fallback}
}
