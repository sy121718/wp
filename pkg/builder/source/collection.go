package source

import (
	"context"
	"strings"
)

type CollectionResolver interface {
	ResolveCollection(ctx context.Context, source string, filter map[string]string) (items []map[string]any, err error)
}

type CollectionSchema struct {
	Source string

	Label string

	LabelKey string

	Fields []string

	Filters []CollectionFilter

	OrderBy []string
}

type CollectionSchemaProvider interface {
	CollectionSchemas(ctx context.Context) ([]CollectionSchema, error)
}

type CollectionQuery struct {
	Filter map[string]string

	// OrderBy 由集合源验证，在限定条数和偏移之前按全量候选排序。
	OrderBy string

	Offset int

	// ScanOffset 为上一页的候选位置，只供相同条件的连续翻页使用。Offset 仍按可见项计数。
	ScanOffset int

	Limit int
}

type CollectionPage struct {
	Items []map[string]any

	Total int

	// ScanOffset 为零表示无需续扫。过滤掉未发布项的数据源可返回下次读取位置。
	ScanOffset int
}

type CollectionPager interface {
	ResolveCollectionPage(ctx context.Context, source string, q CollectionQuery) (CollectionPage, error)
}

type CollectionFilter struct {
	Key  string   `json:"key"`
	Enum []string `json:"enum,omitempty"`

	Prefix bool `json:"prefix,omitempty"`
}

func ContentContextFor(entityType, field string) string {
	typ := strings.TrimSpace(entityType)
	f := strings.TrimSpace(field)
	if typ == "" || f == "" {
		return ""
	}
	return typ + "." + f
}
