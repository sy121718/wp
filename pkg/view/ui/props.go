package ui

import (
	"strings"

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
// 商品目录沿用 size 作为每页条数参数：pagination.Page.LimitParam 让同一份公共片段
// 生成 size 链接，目录不再维护第二套算术模板。状态徽标已收敛到 badge()；裸计数徽标、
// 带额外类或动态拼接的片段不是徽标形态，保留为显式例外（收口预算见架构测试）。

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

// PaginationProps 是 admin/partials/pagination.html 的唯一入参。
//
// Page 是分页事实（pkg/pagination.Page），Base 已按「Page.Base 优先、否则从 ReqPath
// 回退」在构造期定好；ReqPath 保留原值，供片段与测试核对回退来源。
//
// Present 记录「调用方真的交了分页事实」。模板据此保留改造前 isset(.Pagination) 的
// 空输出边界：没有事实时整段不输出（零值 Page 与缺键同形），有事实但只有一页时
// 输出空行——两者是页面上看不见的空白差异，但它是逐字节回归的一部分。它不是业务
// 语义，只是「入参是否存在」的事实位。
type PaginationProps struct {
	Page    pagination.Page
	ReqPath string
	Present bool
}

// NewPagination 把分页事实与回退路径组装成片段入参。
//
// v 接受 pagination.Page / *pagination.Page；nil 或其它类型给零值（片段因此不渲染，
// 与「单页 / 空集」同一形态）。回退口径与改造前模板一致：Page.Base 为空时用
// ReqPath 去掉 page 与 limit 得到链接基址（参数名默认 page，与 pagination.Derive 同口径）。
//
// 构造器不取词、不派生窗口：窗口与链接仍在 pkg/pagination（Pager 方法给 Derived）。
func NewPagination(v any, reqPath string) PaginationProps {
	page, present := pageOf(v)
	if present && page.Base == "" && strings.TrimSpace(reqPath) != "" {
		param := page.PageParam
		if param == "" {
			// 与 pagination.Derive 的默认页码参数同名；这里只用于从 req_path 摘除旧参数。
			param = "page"
		}
		limitParam := page.LimitParam
		if limitParam == "" {
			limitParam = "limit"
		}
		page.Base = pagination.PageBase(reqPath, param, limitParam)
	}
	return PaginationProps{Page: page, ReqPath: reqPath, Present: present}
}

// Pager 返回分页片段直接消费的派生视图（窗口槽位、上一页/下一页链接）。
//
// 模板写作 {{pg := .Pager()}}；派生逻辑全部在 pkg/pagination.Derive，
// 模板只判断「省略号 / 当前页 / 普通页」三个分支。
func (p PaginationProps) Pager() pagination.Derived {
	return pagination.Derive(p.Page)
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

// FormFieldView 是 core.form 字段控件的渲染入参（jet funcs 的 formFieldHTML 消费）。
//
// 放在 ui 而不是 components/form：jet 全局函数属于视图层装配，组件包不该被 view/jet
// 反向依赖（view/jet 已经 import ui 取 BadgeProps，同一形态）。字段形状由组件包定义，
// 这里只持有渲染必需的展示事实；DOMID 由组件渲染上下文拼好传入。
type FormFieldView struct {
	Type        string
	Label       string
	Name        string
	DOMID       string
	Required    bool
	Placeholder string
	Value       string
	Options     []FormOptionView
	Min         string
	Max         string
	MinLength   int
	MaxLength   int
	Pattern     string
}

// FormOptionView 是 select/radio 选项的渲染入参：提交值与显示文案分离。
type FormOptionView struct {
	Value string
	Label string
}
