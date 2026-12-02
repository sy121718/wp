package pagination

// Result 是列表查询的统一分页容器：本页行 + 精确总数 + 当前页/每页条数。
//
// 它只承载「数据库分页」的事实，不参与页码窗口与链接派生（那是前端展示，
// 由 Window / Derive / QueryURL 负责）。Paging 让容器直接满足 pkg/view.PageList，
// 渲染链无需再为每个模块的列表 DTO 单独接线。
type Result[T any] struct {
	Items []T
	Total int64
	Page  int
	Limit int
}

// Paging 把分页事实投影成公共分页结构。
func (r Result[T]) Paging() Page {
	return Page{Total: r.Total, Page: r.Page, Limit: r.Limit}
}

type Page struct {
	Total int64
	Page  int
	Limit int

	PageParam string
	// LimitParam 是每页条数的查询参数名；空值等价 "limit"。
	// 商品目录沿用 "size"，统一分页因此不再需要第二套模板。
	LimitParam string
	DropLimit  bool
	Base       string
}

// WithBase 返回一份只把 Base 换掉的副本，作为分页取址的**纯展示**能力。
//
// 为什么需要它：Base 是「这一页的分页链接该挂在哪个地址上」的展示决定（窗口与
// 链接由模板算），而派生结构 Derived 上的 WithBase 只对 Derived 有效 —— 页面的
// data 里装的是 Page，模板拿不到把 Base 装回 Page 的办法。补这一个值接收者方法，
// 让模板能在自己的上下文里拼好 Base 再交给公共分页片段。
//
// 值接收者：入参是副本，只改副本的 Base，调用方持有的 Page 一个字段都不动
// （分页事实是只读输入，改它会是隐蔽的串页）。
func (p Page) WithBase(base string) Page {
	p.Base = base
	return p
}
