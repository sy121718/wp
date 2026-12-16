package utils

import "strings"

// MergeTrimmedStrings 把单个值与列表合并为去重、去空白且保持出现顺序的字符串切片。
// 单值优先，随后按列表顺序追加；空值与重复项跳过。
func MergeTrimmedStrings(single string, many []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(many)+1)
	appendValue := func(raw string) {
		v := strings.TrimSpace(raw)
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	appendValue(single)
	for _, raw := range many {
		appendValue(raw)
	}
	return out
}

// MergeLowerTrimmedStrings 与 MergeTrimmedStrings 相同，但每个值先转小写再判重/输出。
func MergeLowerTrimmedStrings(single string, many []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(many)+1)
	appendValue := func(raw string) {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	appendValue(single)
	for _, raw := range many {
		appendValue(raw)
	}
	return out
}

// MergePositiveInt64 把单个正整数与列表合并为去重、只保留正数且保持顺序的 int64 切片。
func MergePositiveInt64(single int64, many []int64) []int64 {
	var out []int64
	seen := make(map[int64]struct{}, len(many)+1)
	appendValue := func(v int64) {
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
