package validate

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Check 按顺序返回第一个非 nil 的校验错误事实（对标 laravel/go validation.For 字段指针校验）。
//
// 所有规则直接接收 DTO 字段指针（如 &r.Name），字段重命名在编译期即可发现，
// 无反射、不引入通用表单 Schema，且与 binding.Form/JSON 的 Validate() error 原生直通。
func Check(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// When 仅在 cond 为 true 时惰性求值 fn，用于条件必填或分段校验。
func When(cond bool, fn func() error) error {
	if !cond || fn == nil {
		return nil
	}
	return fn()
}

// RequireString 要求字符串去首尾空白后非空。
func RequireString(field *string, err error) error {
	if field == nil || strings.TrimSpace(*field) == "" {
		return err
	}
	return nil
}

// MaxRunes 要求字符串 Unicode 字符数不超过 max（空串不报错，必填请组合 RequireString）。
func MaxRunes(field *string, max int, err error) error {
	if field != nil && utf8.RuneCountInString(*field) > max {
		return err
	}
	return nil
}

// MinRunes 要求非空字符串去首尾空白后的 Unicode 字符数不少于 min。
func MinRunes(field *string, min int, err error) error {
	if field == nil {
		return err
	}
	trimmed := strings.TrimSpace(*field)
	if trimmed != "" && utf8.RuneCountInString(trimmed) < min {
		return err
	}
	return nil
}

// Between 要求有序标量落在闭区间 [lo, hi] 内。
func Between[T cmp.Ordered](field *T, lo, hi T, err error) error {
	if field == nil || *field < lo || *field > hi {
		return err
	}
	return nil
}

// Positive 要求数值严格大于 0。
func Positive[T ~int | ~int64 | ~float64](field *T, err error) error {
	if field == nil || *field <= 0 {
		return err
	}
	return nil
}

// OneOf 要求字段值属于 allowed 白名单之一。
func OneOf[T comparable](field *T, err error, allowed ...T) error {
	if field == nil || !slices.Contains(allowed, *field) {
		return err
	}
	return nil
}

// Each 按元素指针逐项校验切片，遇到首个错误立即返回。
func Each[T any](items []T, fn func(index int, item *T) error) error {
	for i := range items {
		if err := fn(i, &items[i]); err != nil {
			return err
		}
	}
	return nil
}
