package contentservice

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	contentcontract "go_wp/internal/module/content/contract"
	contentmodel "go_wp/internal/module/content/model"
)

const (
	// articleOptionKeywordMax 是标题关键词上限：选择器的搜索框不是全文检索入口，
	// 超长输入直接截断，不拿它去拼 ILIKE。
	articleOptionKeywordMax = 60
	// articleOptionPickedMax 是一次按 id 回填的上限：一屏选中数不会比这更多。
	articleOptionPickedMax = 100
)

var _ contentcontract.ArticleOptionPort = (*Service)(nil)

// ArticleOptions 供编辑器文章选择器读取文章事实（id / slug / 标题 / 更新时间）。
//
// ids 非空时按 id 回填标题：作者重开面板要看到已选文章叫什么，而不是一串 uuid。
// 否则按关键词匹配标题，关键词为空就取最近更新的若干条。
func (s *Service) ArticleOptions(ctx context.Context, projectID, keyword string, ids []string, limit int) (options []*contentcontract.ArticleOption, err error) {
	keyword = clipRunes(strings.TrimSpace(keyword), articleOptionKeywordMax)
	var rows []*contentmodel.ArticleOptionRow
	if picked := articlePickedIDs(ids); len(picked) > 0 {
		if rows, err = s.m.ArticlesByIDs(ctx, projectID, contentcontract.EntityTypeArticle, picked); err != nil {
			return nil, err
		}
	} else if rows, err = s.m.ArticleOptions(ctx, projectID, contentcontract.EntityTypeArticle, keyword, limit); err != nil {
		return nil, err
	}
	options = make([]*contentcontract.ArticleOption, 0, len(rows))
	for _, row := range rows {
		if row == nil || strings.TrimSpace(row.ID) == "" {
			continue
		}
		options = append(options, &contentcontract.ArticleOption{
			ID: row.ID, Slug: row.Slug, Title: row.Title, UpdatedAt: row.UpdatedAt,
		})
	}
	return options, nil
}

// articlePickedIDs 把作者传来的 id 收敛成能进 uuid 列的值：
// 非 uuid 直接丢（脏值送进 PG 是一次查询失败），重复项去重，超量截断。
func articlePickedIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		if _, parseErr := uuid.Parse(id); parseErr != nil {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) >= articleOptionPickedMax {
			break
		}
	}
	return out
}

// clipRunes 按字符（不是字节）截断，避免把多字节标题切出半个字。
func clipRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
