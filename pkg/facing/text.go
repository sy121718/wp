package facing

import (
	"errors"
	"strings"
)

// TextError 是已经成句的受控对外消息事实。
//
// 用于调用方已经完成按请求语言取词与参数替换、但必须经统一失败出口输出的场景
// （例如带具名占位符替换的短句）。它只承载可直接展示的受控文案，不承载内部原文；
// 统一出口遇到它时不再二次取词。
type TextError struct {
	Text string
}

func NewText(text string) *TextError {
	return &TextError{Text: text}
}

func (e *TextError) Error() string {
	if e == nil {
		return ""
	}
	return e.Text
}

func (e *TextError) Facing() (key, fallback string) {
	if e == nil {
		return "", ""
	}
	return e.Text, e.Text
}

// MessageText 返回可直接展示的受控文案。
func (e *TextError) MessageText() string {
	if e == nil {
		return ""
	}
	return e.Text
}

// MessageTextOf 识别已经成句的消息事实。
func MessageTextOf(err error) (string, bool) {
	var message interface{ MessageText() string }
	if !errors.As(err, &message) {
		return "", false
	}
	text := strings.TrimSpace(message.MessageText())
	if text == "" {
		return "", false
	}
	return text, true
}
