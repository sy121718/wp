package contentservice

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentmodel "go_wp/internal/module/content/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/web/actor"
)

// 每次有效写入只追加一行，创建保留初值但不算作修改。操作人取自登录会话或开放接口身份。
func (s *Service) recordArticleChangeTx(ctx context.Context, tx *gorm.DB, projectID, articleID, kind string, before, after map[string]any) error {
	rows, err := collectArticleChange(ctx, nil, projectID, articleID, kind, before, after)
	if err != nil {
		return err
	}
	return s.m.AppendArticleChangesTx(ctx, tx, rows)
}

func collectArticleChange(ctx context.Context, rows []contentmodel.ArticleChange, projectID, articleID, kind string, before, after map[string]any) ([]contentmodel.ArticleChange, error) {
	fields, err := articleFieldChanges(before, after)
	if err != nil || len(fields) == 0 {
		return rows, err
	}
	changes, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return append(rows, articleHistoryRow(ctx, projectID, articleID, kind, changes)), nil
}

func articleHistoryRow(ctx context.Context, projectID, articleID, kind string, changes json.RawMessage) contentmodel.ArticleChange {
	who := actor.From(ctx)
	return contentmodel.ArticleChange{
		ProjectID: projectID, ArticleID: articleID, Kind: kind,
		OperatorID: who.ID, OperatorName: who.Name, Changes: changes, CreatedAt: time.Now().UTC(),
	}
}

// 分类的单选和多选投影描述同一组字段。优先显示名称，在名称相同但归属变化时保留标识。
func articleListValue(data map[string]any, plural, single string) string {
	var list []string
	switch v := data[plural].(type) {
	case []string:
		list = v
	case []any:
		for _, item := range v {
			if str, ok := item.(string); ok {
				list = append(list, str)
			}
		}
	}
	if len(list) > 0 {
		return strings.Join(list, "、")
	}
	if single == "" {
		return ""
	}
	return articleStr(data, single)
}

func articleFieldChanges(before, after map[string]any) ([]contentdto.ArticleFieldChange, error) {
	fields := make([]contentdto.ArticleFieldChange, 0)
	add := func(field, old, current string) {
		if old != current {
			fields = append(fields, contentdto.ArticleFieldChange{Field: field, Before: old, After: current})
		}
	}
	oldCat, newCat := articleListValue(before, "categories", "category"), articleListValue(after, "categories", "category")
	add("category", oldCat, newCat)
	if oldCat == newCat {
		add("categoryIds", articleListValue(before, "categoryIds", "categoryId"), articleListValue(after, "categoryIds", "categoryId"))
		add("categorySlugs", articleListValue(before, "categorySlugs", "categorySlug"), articleListValue(after, "categorySlugs", "categorySlug"))
	}

	keys := make(map[string]any, len(before)+len(after))
	maps.Copy(keys, before)
	maps.Copy(keys, after)
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		switch key {
		case "category", "categories", "categoryId", "categoryIds", "categorySlug", "categorySlugs":
			continue
		case "targetSiteIds":
			add(key, articleListValue(before, key, ""), articleListValue(after, key, ""))
			continue
		case "bodyMode":
			old := articleBodyModeOf(before)
			if before == nil {
				old = ""
			}
			add(key, old, articleBodyModeOf(after))
			continue
		}
		old, err := articleChangeValue(before[key])
		if err != nil {
			return nil, err
		}
		current, err := articleChangeValue(after[key])
		if err != nil {
			return nil, err
		}
		add(key, old, current)
	}
	return fields, nil
}

func articleChangeValue(v any) (string, error) {
	switch value := v.(type) {
	case nil:
		return "", nil
	case string:
		return value, nil
	}
	// 标签等数组的 Go 类型在存入 jsonb 后由 []string 变为 []any，统一按 JSON 比较。
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if string(raw) == "null" {
		return "", nil
	}
	return string(raw), nil
}

func (s *Service) ArticleHistory(ctx context.Context, q *contentdto.ArticleHistoryQuery) (*contentdto.ArticleHistoryResp, error) {
	if q == nil || uuid.Validate(q.ProjectID) != nil || uuid.Validate(q.ID) != nil || q.Page < 0 || s.projects == nil {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	projectID, err := s.projects.ResolveProjectID(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}
	if projectID != q.ProjectID {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	stats, err := s.m.ArticleHistoryStats(ctx, projectID, q.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	page := pagination.NewPage(stats.Records, q.Page, 5)
	res := &contentdto.ArticleHistoryResp{ProjectID: projectID, ID: q.ID, Total: stats.Edits, Pagination: page, Revision: stats.Revision, UpdatedAt: stats.UpdatedAt}
	if stats.Records == 0 {
		return res, nil
	}
	rows, err := s.m.ArticleHistoryPage(ctx, projectID, q.ID, stats.LastID, page.Start-1, page.Limit)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item := contentdto.ArticleChangeResp{
			Kind: row.Kind, OperatorID: row.OperatorID, OperatorName: row.OperatorName,
			OperatorEdits: row.OperatorEdits, CreatedAt: row.CreatedAt,
		}
		if err := json.Unmarshal(row.Changes, &item.Fields); err != nil {
			return nil, err
		}
		for i := range item.Fields {
			f := &item.Fields[i]
			f.OldFragment, f.NewFragment = articleChangeFragments(f.Before, f.After)
		}
		res.Rows = append(res.Rows, item)
	}
	return res, nil
}

// 长文去掉相同的首尾，保留改动周围的上下文。完整原文另存，预览按字符边界截取。
func articleChangeFragments(old, current string) (string, string) {
	const contextSize = 24
	const maxFragment = 156
	if utf8.RuneCountInString(old) <= maxFragment && utf8.RuneCountInString(current) <= maxFragment {
		return "", ""
	}
	a, b := []rune(old), []rune(current)
	left, right := 0, 0
	for left < min(len(a), len(b)) && a[left] == b[left] {
		left++
	}
	for right < min(len(a), len(b))-left && a[len(a)-1-right] == b[len(b)-1-right] {
		right++
	}
	clip := func(input []rune) string {
		start, end := max(0, left-contextSize), len(input)-max(0, right-contextSize)
		var out strings.Builder
		if start > 0 {
			out.WriteRune('…')
		}
		if end-start > maxFragment {
			out.WriteString(string(input[start : start+maxFragment/2]))
			out.WriteRune('…')
			out.WriteString(string(input[end-maxFragment/2 : end]))
		} else {
			out.WriteString(string(input[start:end]))
		}
		if end < len(input) {
			out.WriteRune('…')
		}
		return out.String()
	}
	return clip(a), clip(b)
}
