package utils

import "strings"

// Option 控制 MergeTrimmed 的合并语义。
type Option func(*mergeOptions)

type mergeOptions struct {
	lower     bool
	manyFirst bool
}

// Lower 让小写化参与判重与输出。
func Lower() Option {
	return func(o *mergeOptions) { o.lower = true }
}

// ManyFirst 先合并多值列表再合并单值（默认单值优先）；保持首次出现顺序。
func ManyFirst() Option {
	return func(o *mergeOptions) { o.manyFirst = true }
}

// MergeTrimmed 把单个值与列表合并为去重、去空白且保持首次出现顺序的字符串切片。
// 默认单值优先，随后按列表顺序追加；ManyFirst 改为先列表后单值，Lower 先转小写再判重/输出。
func MergeTrimmed(single string, many []string, opts ...Option) []string {
	var cfg mergeOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	var out []string
	seen := make(map[string]struct{}, len(many)+1)
	appendValue := func(raw string) {
		v := strings.TrimSpace(raw)
		if cfg.lower {
			v = strings.ToLower(v)
		}
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	if cfg.manyFirst {
		for _, raw := range many {
			appendValue(raw)
		}
		appendValue(single)
		return out
	}
	appendValue(single)
	for _, raw := range many {
		appendValue(raw)
	}
	return out
}

// PositiveInt 是 MergePositive 支持的整数类型集合。
type PositiveInt interface {
	~int | ~int64 | ~uint64
}

// MergePositive 把单个正数与列表合并为去重、只保留正数且保持首次出现顺序的切片。
// 单值优先，随后按列表顺序追加；空值（非正数）与重复项跳过。
func MergePositive[T PositiveInt](single T, many []T) []T {
	var out []T
	seen := make(map[T]struct{}, len(many)+1)
	appendValue := func(v T) {
		if v <= 0 {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	appendValue(single)
	for _, v := range many {
		appendValue(v)
	}
	return out
}
