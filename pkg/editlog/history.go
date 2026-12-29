// Package editlog 生成有界变更摘要。历史归属当前实体，内部统计不进入可编辑业务数据。
package editlog

import (
	"context"
	"strings"
	"time"

	"go_wp/pkg/pagination"
	"go_wp/pkg/web/actor"
)

type Field struct {
	Field  string `json:"field"`
	Mode   string `json:"mode,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

type Entry struct {
	Kind          string    `json:"kind"`
	Source        string    `json:"source"`
	OperatorID    int64     `json:"operator_id"`
	OperatorName  string    `json:"operator_name"`
	CreatedAt     time.Time `json:"created_at"`
	Fields        []Field   `json:"fields"`
	OperatorEdits int64     `json:"-"`
}

type History struct {
	ProjectID, ID   string
	Total, Revision int64
	UpdatedAt       time.Time
	Rows            []Entry
	Pagination      pagination.Page
}

func NewEntry(ctx context.Context, kind, source string, fields []Field) Entry {
	who := actor.From(ctx)
	if source == "" {
		switch {
		case who.Name == "openapi":
			source = "openapi"
		case who.System():
			source = "system"
		default:
			source = "admin"
		}
	}
	return Entry{Kind: kind, Source: source, OperatorID: who.ID, OperatorName: strings.TrimSpace(who.Name), CreatedAt: time.Now().UTC(), Fields: fields}
}
