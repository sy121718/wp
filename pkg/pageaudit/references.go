package pageaudit

import (
	"errors"
	"io"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// 地址内部可含逗号（如 data:、查询参数），读取到空白后才跳过宽度、密度描述。
func (a *inspection) srcset(value, id string) {
	const spaces = " \t\r\n\f"
	for len(value) > 0 && a.ctx.Err() == nil && len(a.seen) <= maxResources {
		value = strings.TrimLeft(value, spaces+",")
		if value == "" {
			return
		}
		end := strings.IndexAny(value, spaces)
		if end < 0 {
			end = len(value)
		}
		raw := value[:end]
		a.resource(strings.TrimRight(raw, ","), id)
		value = value[end:]
		if !strings.HasSuffix(raw, ",") {
			_, value, _ = strings.Cut(value, ",")
		}
	}
}

func (a *inspection) stylesheet(value, id string) error {
	lexer := css.NewLexer(parse.NewInputString(value))
	imported := false
	for {
		if err := a.ctx.Err(); err != nil {
			return err
		}
		kind, data := lexer.Next()
		switch kind {
		case css.ErrorToken:
			if err := lexer.Err(); !errors.Is(err, io.EOF) {
				return ErrInput
			}
			return nil
		case css.WhitespaceToken, css.CommentToken:
			continue
		case css.BadURLToken:
			a.resource("", id)
		case css.URLToken:
			_, raw, _ := strings.Cut(string(data), "(")
			raw = strings.TrimSpace(strings.TrimSuffix(raw, ")"))
			a.resource(strings.Trim(raw, "\"'"), id)
		case css.StringToken:
			if imported {
				a.resource(strings.Trim(string(data), "\"'"), id)
			}
		}
		imported = kind == css.AtKeywordToken && strings.EqualFold(string(data), "@import")
	}
}
