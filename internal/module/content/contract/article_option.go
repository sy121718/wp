package contentcontract

import (
	"context"
	"time"
)

// ArticleOption 是编辑器「指定文章」选择器要的一行事实。
//
// 只有挑文章要用的四项：正文与摘要不在这里 —— 那是公开搜索的事，
// 选择器不该为了列个标题把整篇内容拉进面板。
type ArticleOption struct {
	ID        string
	Slug      string
	Title     string
	UpdatedAt time.Time
}

// ArticleOptionPort 供编辑器文章选择器读取文章事实。
//
// 两种取法，由调用方给的事实决定：
//   - ids 非空：按 id 回填（作者重开面板要看到已选文章的标题，此时 keyword 忽略）；
//   - ids 为空：按标题模糊匹配 keyword；keyword 为空就取最近更新的 limit 条。
//
// 条数上限由实现决定，不信任调用方的 limit。
type ArticleOptionPort interface {
	ArticleOptions(ctx context.Context, projectID, keyword string, ids []string, limit int) (options []*ArticleOption, err error)
}
