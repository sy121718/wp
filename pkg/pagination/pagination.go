package pagination

// Page 是业务层给出的有效查询范围与完整翻页目标。不可用的相邻页为 0。
// 路径、筛选参数名和链接编码由调用模板声明。
type Page struct {
	Total                           int64
	Page, Limit, Pages              int
	Start, End                      int
	HasPagination, HasPrev, HasNext bool
	PrevPage, NextPage              int
	Items                           []Item `json:"window"`
}

// NewPage 在计数之后、查询本页之前调用。空集合固定第 1 页，范围 0–0。
func NewPage(total int64, page, limit int) Page {
	if limit < 1 {
		limit = DefaultPageSize
	}
	if total <= 0 {
		return Page{Page: 1, Limit: limit}
	}
	pages := pageCount(total, limit)
	page = min(max(page, 1), pages)
	p := Page{Total: total, Page: page, Limit: limit, Pages: pages, Start: PageOffset(page, limit) + 1,
		HasPagination: pages > 1, HasPrev: page > 1, HasNext: page < pages}
	if p.HasPrev {
		p.PrevPage = page - 1
	}
	if p.HasNext {
		p.NextPage = page + 1
		p.End = page * limit
	} else {
		p.End = int(total)
	}
	p.Items = Window(page, pages)
	for i := range p.Items {
		p.Items[i].Current = p.Items[i].Page == page
	}
	return p
}

func pageCount(total int64, limit int) int {
	if total <= 0 {
		return 0
	}
	return int((total-1)/int64(limit) + 1)
}

// PageFacts 供 Result 内嵌，避免字段名与页码 Page 冲突。
type PageFacts = Page

type Result[T any] struct {
	Items []T
	PageFacts
}

func NewResult[T any](items []T, total int64, page, limit int) Result[T] {
	return Result[T]{Items: items, PageFacts: NewPage(total, page, limit)}
}

func (r Result[T]) Paging() Page { return r.PageFacts }
