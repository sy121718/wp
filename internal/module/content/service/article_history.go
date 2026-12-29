package contentservice

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/editlog"
	json "go_wp/pkg/jsonx"
)

// 每次写入只比较一次业务值。摘要内容可能相同，例如正文等长替换仍然需要计数。
func (s *Service) recordArticleChangeTx(ctx context.Context, tx *gorm.DB, projectID, articleID, kind string, before, after map[string]any) error {
	entries := make(map[string]editlog.Entry, 1)
	if err := collectArticleChange(ctx, entries, articleID, kind, before, after); err != nil {
		return err
	}
	return s.m.AppendArticleChangesTx(ctx, tx, projectID, entries)
}

func collectArticleChange(ctx context.Context, entries map[string]editlog.Entry, articleID, kind string, before, after map[string]any) error {
	fields, err := articleFieldChanges(before, after)
	if err != nil || len(fields) == 0 {
		return err
	}
	entries[articleID] = editlog.NewEntry(ctx, kind, "", fields)
	return nil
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

func articleFieldChanges(before, after map[string]any) ([]editlog.Field, error) {
	fields := make([]editlog.Field, 0)
	add := func(field, old, current string) {
		if old != current {
			fields = append(fields, editlog.Summary(field, old, current))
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

func (s *Service) ArticleHistory(ctx context.Context, q *contentdto.ArticleHistoryQuery) (*editlog.History, error) {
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
	history, err := s.m.ArticleHistory(ctx, projectID, q.ID, q.Page)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	return history, err
}
