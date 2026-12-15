// Package collectionloop 提供「集合循环」通用组件：把子节点按数据集合逐项复刻。
//
// 数据来源有两条：
//   - 集合源（content:article / content:product / content:category），由内容模块注册到 CollectionResolver；
//   - 数组字段（product.images / article.tags），从当前实体解析出的 JSON 数组。
//
// 子节点在复制上下文里渲染：绑定写 item.xxx 或实体前缀（product.name / article.title）
// 都取当前项，因此云端模板可用一份卡片结构同时服务商品列表、文章列表与图片墙。
package collectionloop

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.collectionLoop"

// templateName 是注册到组件模板表的键，主题覆盖链按它解析。
const templateName = "collectionloop"

// 集合源：与内容模块注册的 CollectionSchema 对齐。
const (
	SourceArticle  = "content:article"
	SourceProduct  = "content:product"
	SourceCategory = "content:category"
)

const (
	// sourcePrefix 是集合源标识的前缀，去掉它得到实体类型（product / article / category）。
	sourcePrefix = "content:"
	// filterKeyRelated 是「当前实体关联」筛选键；值 current 在该层解析成当前实体 id。
	filterKeyRelated = "relatedTo"
)

// 空数据处理。
const (
	EmptyModeText = "text"
	EmptyModeHide = "hide"
	EmptyModeNode = "node"
)

const (
	defaultLimit     = 6
	maxLimit         = 48
	defaultColumns   = 3
	maxColumns       = 6
	maxPageSize      = 48
	defaultEmptyText = "暂无内容"
)

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate(templateName, collectionloopTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) CollectionProp() string { return "source" }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"columns":   defaultColumns,
			"limit":     defaultLimit,
			"emptyMode": EmptyModeText,
			"emptyText": defaultEmptyText,
		},
		DisplayName: "集合循环",
		Hint:        "按数据集合逐项复刻子节点（商品列表 / 文章列表 / 图片墙）",
	}
}

type Props struct {
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`

	// Source 是集合源；留空表示改用当前实体的数组字段。
	Source string `json:"source,omitempty" ct:"select,=当前实体数组字段,content:article=文章集合,content:product=商品集合,content:category=分类集合,sec=data,label=数据来源" l10n:"-"`

	// Field 是当前实体里的数组字段路径，如 product.images、article.tags。
	Field string `json:"field,omitempty" ct:"text,maxlen=64,sec=data,label=数组字段" l10n:"-"`

	// Filter 交给集合源做等值筛选，可写多个键（如 {"relatedTo":"current"}）。
	// 默认模板用它表达「当前实体关联推荐 / 同分类延伸阅读」这类上下文筛选。
	Filter map[string]string `json:"filter,omitempty"`

	// FilterKey / FilterValue 是编辑器里可填的单键快捷形式；Filter 里已有同名键时以 Filter 为准。
	FilterKey   string `json:"filterKey,omitempty" ct:"text,maxlen=40,sec=data,label=筛选字段" l10n:"-"`
	FilterValue string `json:"filterValue,omitempty" ct:"text,maxlen=80,sec=data,label=筛选值" l10n:"-"`

	// SortBy / SortDir 在构建期对数据集排序：集合源自身不保证稳定顺序，
	// 静态发布没有后端分页，排序只能在这一层做完。
	SortBy  string `json:"sortBy,omitempty" ct:"text,maxlen=40,sec=data,label=排序字段" l10n:"-"`
	SortDir string `json:"sortDir,omitempty" ct:"select,=原序,asc=升序,desc=降序,sec=data,label=排序方向" l10n:"-"`

	Limit   int `json:"limit,omitempty" ct:"number,min=1,max=48,sec=data,label=条数上限"`
	Columns int `json:"columns,omitempty" ct:"number,min=1,max=6,sec=layout,label=每行条数"`

	// PageSize 大于 0 时按页切分，页码链接用 #锚点 切换，静态页无需脚本。
	PageSize int `json:"pageSize,omitempty" ct:"number,min=0,max=48,sec=data,label=每页条数(0=不分页)"`

	// FilterEndpoint 可选的 HTMX 外部筛选/分页接口：留空保持纯静态 HTML；
	// 配置站内相对路径后输出稳定容器 ID 与 hx-get / hx-target / hx-swap / hx-push-url="true"。
	FilterEndpoint string `json:"filterEndpoint,omitempty" ct:"url,maxlen=200,sec=data,label=外部筛选分页接口" l10n:"-"`

	EmptyMode string `json:"emptyMode,omitempty" ct:"select,text=显示提示,hide=隐藏组件,node=用空态子节点,sec=data,label=空数据" l10n:"-"`
	EmptyText string `json:"emptyText,omitempty" ct:"text,maxlen=60,sec=data,label=空态文案" l10n:"plain"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return core.ValidateChildren(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	switch p.EmptyMode {
	case "", EmptyModeText, EmptyModeHide, EmptyModeNode:
	default:
		return fmt.Errorf("节点 %s: 无效的空数据处理方式 %q", node.ID, p.EmptyMode)
	}
	switch p.SortDir {
	case "", "asc", "desc":
	default:
		return fmt.Errorf("节点 %s: 无效的排序方向 %q", node.ID, p.SortDir)
	}
	if p.Limit < 0 || p.Limit > maxLimit {
		return fmt.Errorf("节点 %s: 条数上限必须在 1–%d 之间", node.ID, maxLimit)
	}
	if p.Columns < 0 || p.Columns > maxColumns {
		return fmt.Errorf("节点 %s: 每行条数必须在 1–%d 之间", node.ID, maxColumns)
	}
	if p.PageSize < 0 || p.PageSize > maxPageSize {
		return fmt.Errorf("节点 %s: 每页条数必须在 0–%d 之间（0 表示不分页）", node.ID, maxPageSize)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	return core.ValidateSpec(&p, node.ID)
}

//go:embed collectionloop.css
var collectionloopCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	cols := effectiveColumns(p.Columns)
	tablet := cols
	if tablet > 2 {
		tablet = 2
	}
	vars := map[string]string{
		"cols":        strconv.Itoa(cols),
		"cols_tablet": strconv.Itoa(tablet),
		"cols_mobile": "1",
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, collectionloopCSS, vars); err != nil {
		core.ReportCSSCompileFailure("collectionloop", err)
	}
}

//go:embed collectionloop.jet
var collectionloopTemplate string

func effectiveLimit(v int) int {
	if v <= 0 {
		return defaultLimit
	}
	if v > maxLimit {
		return maxLimit
	}
	return v
}

func effectiveColumns(v int) int {
	if v <= 0 {
		return defaultColumns
	}
	if v > maxColumns {
		return maxColumns
	}
	return v
}

func emptyTextOf(p *Props) string {
	if text := strings.TrimSpace(p.EmptyText); text != "" {
		return text
	}
	return defaultEmptyText
}

// itemPrefixOf 让循环内沿用实体前缀写法：content:product → product，数组字段取首段。
func itemPrefixOf(p *Props) string {
	if sourceID := strings.TrimSpace(p.Source); sourceID != "" {
		if _, name, ok := strings.Cut(sourceID, ":"); ok {
			return strings.TrimSpace(name)
		}
	}
	field := strings.TrimSpace(p.Field)
	if idx := strings.IndexByte(field, '.'); idx > 0 {
		return strings.TrimSpace(field[:idx])
	}
	return ""
}
