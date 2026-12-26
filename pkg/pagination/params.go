package pagination

import (
	"strconv"
	"strings"
)

// ParsePageParams 把查询串里的原始 page/limit 归一成后端分页事实。
//
// 它属于共享分页能力：各模块的页面查询 DTO 只负责把原始字符串带进来，
// 默认页大小、上限与非法值回退都在这里保持一致，不在模块里各写一份。
func ParsePageParams(rawPage, rawLimit string) (page, limit int) {
	return ParsePageParamsWith(rawPage, rawLimit, 20, 100)
}

// ParsePageParamsWith 是带页面自定义默认值与上限的同一套归一规则。
//
// 只有确有必要改变默认窗口的页面才用；常规页面直接用 ParsePageParams。
func ParsePageParamsWith(rawPage, rawLimit string, defaultLimit, maxLimit int) (page, limit int) {
	page, _ = strconv.Atoi(strings.TrimSpace(rawPage))
	limit, _ = strconv.Atoi(strings.TrimSpace(rawLimit))
	return NormalizePageParams(page, limit, defaultLimit, maxLimit)
}

// NormalizePageParams 对已经解析成整数的 page/limit 应用同一套默认值与上限。
func NormalizePageParams(page, limit, defaultLimit, maxLimit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if defaultLimit < 1 {
		defaultLimit = 20
	}
	if maxLimit < defaultLimit {
		maxLimit = defaultLimit
	}
	if limit < 1 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}

// NormalizePageOrDefault 适用于超出上限必须回退到默认容量的查询协议。
func NormalizePageOrDefault(page, limit, defaultLimit, maxLimit int) (int, int) {
	if limit > maxLimit {
		limit = defaultLimit
	}
	return NormalizePageParams(page, limit, defaultLimit, maxLimit)
}
