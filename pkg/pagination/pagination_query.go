package pagination

import (
	"net/url"
	"strings"
)

const DefaultPageSize = 20

func BaseURL(path string, q url.Values) string {
	if q == nil {
		return path
	}
	if enc := q.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

func Query(kv ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		if v := strings.TrimSpace(kv[i+1]); v != "" {
			q.Set(kv[i], v)
		}
	}
	return q
}

func ClampPage(page, size int, total int64) int {
	if size < 1 {
		size = DefaultPageSize
	}
	if page < 1 {
		page = 1
	}
	pages := pageCount(total, size)
	if pages < 1 {
		return 1
	}
	if page > pages {
		return pages
	}
	return page
}

func Slice[T any](all []T, page, size int) ([]T, int) {
	if size < 1 {
		size = DefaultPageSize
	}
	page = ClampPage(page, size, int64(len(all)))
	from := (page - 1) * size
	if from > len(all) {
		from = len(all)
	}
	to := from + size
	if to > len(all) {
		to = len(all)
	}
	return all[from:to], page
}

// NormalizePaging 夹取页码/页大小并给出偏移。
//
// 数值分页的唯一实现：各域默认值与上限由调用方传入，偏移溢出返回 MaxInt。
func NormalizePaging(page, size, defaultSize, maxSize int) Paging {
	page, size = NormalizePageParams(page, size, defaultSize, maxSize)
	return Paging{Page: page, Size: size, Offset: PageOffset(page, size)}
}

// Paging 是一次分页计算的归一结果。
type Paging struct {
	Page   int
	Size   int
	Offset int
}

// PageOffset 只算偏移（页码越界夹到第 1 页，溢出返回 MaxInt）。
func PageOffset(page, size int) int {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		return 0
	}
	maxInt := int(^uint(0) >> 1)
	if page-1 > maxInt/size {
		return maxInt
	}
	return (page - 1) * size
}

// NormalizeLimitOffset 夹取 limit/offset。
func NormalizeLimitOffset(limit, offset, defaultLimit, maxLimit int) (int, int) {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// Range 由服务声明查询范围，模型在同一筛选条件下计数后调用一次。
// 这样事务中的明细查询直接使用有效范围，无需越界后重做计数和取数。
type Range func(total int64) (offset, limit int)

// ByPage 适用于页码查询，超出末页时落到最后一页。
func ByPage(page, limit int) Range {
	if limit < 1 {
		limit = DefaultPageSize
	}
	return func(total int64) (int, int) {
		return PageOffset(ClampPage(page, limit, total), limit), limit
	}
}

// ByOffset 用于按偏移扫描或导出，抵达末尾时不能重新读取最后一页。
func ByOffset(offset, limit int) Range {
	offset = max(offset, 0)
	if limit < 1 {
		limit = DefaultPageSize
	}
	return func(int64) (int, int) { return offset, limit }
}
