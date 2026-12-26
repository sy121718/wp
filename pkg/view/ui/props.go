package ui

import (
	"go_wp/pkg/pagination"
)

// EnumBadgeProps 是 admin/partials/enum_badge.html 的唯一入参：枚举种类、原始取值与已取好词的文案。
//
// 档位（tone）不进业务层：Kind + Value → 档位的判断写在片段里，换配色只改模板。
type EnumBadgeProps struct {
	Kind  string
	Value string
	Label string
}

func NewEnumBadge(kind, value, label string) EnumBadgeProps {
	return EnumBadgeProps{Kind: kind, Value: value, Label: label}
}

// PaginationProps 仅把已有分页事实与模板声明的链接参数交给公共片段。
type PaginationProps struct {
	Page                           pagination.Page
	ReqPath, PageParam, LimitParam string
	Present                        bool
}

func NewPagination(v any, reqPath string, params ...string) PaginationProps {
	page, present := pageOf(v)
	p := PaginationProps{Page: page, Present: present, ReqPath: reqPath, PageParam: "page", LimitParam: "limit"}
	if len(params) > 0 && params[0] != "" {
		p.PageParam = params[0]
	}
	if len(params) > 1 {
		p.LimitParam = params[1]
	}
	return p
}

func pageOf(v any) (pagination.Page, bool) {
	switch p := v.(type) {
	case pagination.Page:
		return p, true
	case *pagination.Page:
		if p == nil {
			return pagination.Page{}, false
		}
		return *p, true
	default:
		return pagination.Page{}, false
	}
}
