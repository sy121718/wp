// Package source 提供架构门禁共用的源码扫描工具。
package source

import (
	"bytes"
	"io"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

// TSCode 逐条交出 TS 注释，返回保留行号的去注释源码。
func TSCode(src string, comment func(line int, text string)) (string, error) {
	lexer := js.NewLexer(parse.NewInputString(src))
	var code strings.Builder
	line := 1
	prev := ""
	var prevKind js.TokenType
	for {
		kind, b := lexer.Next()
		if kind == js.DivToken || kind == js.DivEqToken {
			// 词法器把斜线先视作除法，表达式开头需要按正则字面量重读。
			switch prev {
			case "", "=", "(", "[", "{", ",", ":", "?", "!", "&&", "||", "=>", "return", "case":
				kind, b = lexer.RegExp()
			}
		}
		n := bytes.Count(b, []byte{'\n'})
		switch kind {
		case js.ErrorToken:
			if err := lexer.Err(); err != io.EOF {
				return "", err
			}
			return code.String(), nil
		case js.CommentToken, js.CommentLineTerminatorToken:
			if comment != nil {
				comment(line, string(b))
			}
			code.WriteByte(' ')
			code.WriteString(strings.Repeat("\n", n))
		default:
			if kind != js.WhitespaceToken && kind != js.LineTerminatorToken {
				// 非空断言是后缀运算符。保留左操作数，防止把后续除号误读成正则。
				if kind != js.NotToken || !(js.IsIdentifier(prevKind) || prevKind == js.CloseBracketToken || prevKind == js.CloseParenToken) {
					prev, prevKind = string(b), kind
				}
			}
			code.Write(b)
		}
		line += n
	}
}
