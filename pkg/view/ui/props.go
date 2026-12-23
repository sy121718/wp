package ui

import (
	"go_wp/pkg/pagination"
)

// 本文件是公共片段 pagination / badge 的模板入参类型与构造入口（frontend-taskbook T9）。
//
// 为什么要有明确的 props 而不是 map：片段之前用 map("tone", …) / 无参 include 调用，
// 字段名只存在于调用点与片段两处字符串里，写错时 Jet 到执行期才报（或更糟：渲染成空）。
// 改成结构体后，Go 侧构造器固定字段名，模板按字段取值；真实执行测试覆盖边界。
//
// 构造器只做「事实 → 展示入参」的搬运：
//   - 不取词：界面文案仍由执行期 t 生成，片段不接收 label 以外的文本来源；
//   - 不做档位归一：tone 是模板选定的展示档，构造器不映射、不改写。
//
// BadgeProps 是 admin/partials/badge.html 的唯一入参。
//
// Tone 是展示档位（success / warning / mute / info / danger，以及 ui.css 另有的
// ok / warn 别名），由模板按状态选择；Label 是已取好词的文本 —— 片段不取词。
type BadgeProps struct {
	Tone  string
	Label string
}

// NewBadge 组装徽标入参。不做档位校验、不取词：档位是否越表由调用点与
// TestBadgeToneVocabulary 核对，文案由调用方用执行期 t 取好再传入。
func NewBadge(tone, label string) BadgeProps {
	return BadgeProps{Tone: tone, Label: label}
}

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
