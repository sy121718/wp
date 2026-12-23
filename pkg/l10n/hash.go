package l10n

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// SourceHash 返回规范化原文的 sha256（小写 hex），与 DDL 的 ^[0-9a-f]{64}$ 一致。
// 规范化策略随本文件版本冻结：CRLF -> LF、去尾部空白、拒绝 NUL 与除换行/制表外的控制字符。
func SourceHash(text string, kind FieldKind) (string, error) {
	normalized, err := NormalizeSource(text, kind)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:]), nil
}

// NormalizeSource 按字段类型规范化原文：哈希与长度校验共用同一份结果。
func NormalizeSource(text string, kind FieldKind) (string, error) {
	if !utf8.ValidString(text) {
		return "", errors.New("原文不是合法 UTF-8")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimRight(text, " \t\n")
	for _, r := range text {
		if r == '\n' || r == '\t' {
			continue
		}
		if r == 0 || (r < 0x20) || r == 0x7f {
			return "", fmt.Errorf("原文包含非法控制字符 U+%04X", r)
		}
	}
	if strings.TrimSpace(text) == "" {
		return "", errors.New("原文为空")
	}
	if kind == KindSlug {
		text = strings.ToLower(text)
	}
	return text, nil
}

// ValidateValue 校验译文形态与长度，值必须与声明类型相符。
func ValidateValue(spec FieldSpec, value string) error {
	if !spec.Declared() {
		return errors.New("该字段未声明为可本地化")
	}
	if strings.TrimSpace(value) == "" {
		return errors.New("译文为空")
	}
	if !utf8.ValidString(value) {
		return errors.New("译文不是合法 UTF-8")
	}
	if spec.MaxBytes > 0 && len(value) > spec.MaxBytes {
		return fmt.Errorf("译文超过 %d 字节", spec.MaxBytes)
	}
	if spec.MaxRunes > 0 && utf8.RuneCountInString(value) > spec.MaxRunes {
		return fmt.Errorf("译文超过 %d 个字符", spec.MaxRunes)
	}
	switch spec.Kind {
	case KindURL:
		return validateURL(value)
	case KindSlug:
		return validateSlug(value)
	case KindMedia, KindPlain, KindText, KindHTML:
		return nil
	}
	return fmt.Errorf("未知字段类型 %q", spec.Kind)
}

func validateURL(value string) error {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return errors.New("URL 形态非法")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https", "http":
		if parsed.Host == "" {
			return errors.New("绝对 URL 缺少主机")
		}
		return nil
	case "mailto", "tel":
		if parsed.Opaque == "" && parsed.Path == "" {
			return errors.New("mailto/tel 缺少目标")
		}
		return nil
	}
	return fmt.Errorf("不接受的 URL 协议: %q", parsed.Scheme)
}

func validateSlug(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return errors.New("slug 为空")
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasSuffix(trimmed, "/") {
		return errors.New("slug 只存局部片段，不含首尾斜杠")
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" {
			return errors.New("slug 含空路径段")
		}
		for _, r := range seg {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			default:
				return fmt.Errorf("slug 含非法字符 %q", r)
			}
		}
	}
	return nil
}
