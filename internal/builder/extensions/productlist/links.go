package productlist

import (
	json "go_wp/pkg/jsonx"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/seo"
)

const catalogPath = "/api/site/product/catalog"

type linkContext struct {
	instanceQuery string
	pushQuery     string

	pageURL string
}

func newLinkContext(nodeID string, p *Props, ctx *core.RenderContext) linkContext {
	semantic := url.Values{}
	for key, value := range collectionFilter(p) {
		if key != filterKeyStatus {
			semantic.Set(key, value)
		}
	}
	semantic.Set("orderBy", effectiveOrder(p))
	semantic.Set("pageSize", strconv.Itoa(EffectivePageSize(p)))
	semantic.Set("layout", effectiveLayout(p))
	semantic.Set("columns", effectiveColumns(p))
	for key, value := range parseQuery(p.PushQuery) {
		semantic[key] = value
	}
	lc := linkContext{instanceQuery: catalogQuery(nodeID, p, ctx), pushQuery: semantic.Encode()}
	if ctx != nil {
		lc.pageURL = seo.AbsoluteSiteURL(strings.TrimSpace(ctx.CurrentPath))
	}
	return lc
}

func (c linkContext) pushURL(override url.Values) string {
	values := url.Values{}
	for k, v := range parseQuery(c.pushQuery) {
		values[k] = v
	}
	// 普通导航不把作者当前的默认视图变成访客手动覆盖。
	values.Del("columns")
	values.Del("layout")
	for k, v := range override {
		if len(v) == 0 || strings.TrimSpace(v[0]) == "" {
			values.Del(k)
			continue
		}
		values[k] = v
	}
	if encoded := values.Encode(); encoded != "" {
		return "?" + encoded
	}
	return "?"
}

type catalogFormField struct {
	Name  string
	Value string
}

// 原生 GET 表单以成功提交的控件替换地址中的查询串，必须显式保留其余条件。
func (c linkContext) formFields() ([]catalogFormField, string, string) {
	params := parseQuery(c.pushQuery)
	params.Del("page")
	params.Del("columns")
	params.Del("layout")
	query := params.Get("q")
	params.Del("q")
	fields := make([]catalogFormField, 0, len(params))
	for _, key := range slices.Sorted(maps.Keys(params)) {
		if value := params.Get(key); value != "" {
			fields = append(fields, catalogFormField{Name: key, Value: value})
		}
	}
	return fields, query, c.fallbackHref(url.Values{"q": {""}, "page": {""}})
}

func (c linkContext) fallbackHref(override url.Values) string {
	q := c.pushURL(override)
	if c.pageURL == "" {
		return q
	}
	if q == "?" {
		return c.pageURL
	}
	return c.pageURL + q
}

func parseQuery(raw string) url.Values {
	raw = strings.Trim(strings.TrimSpace(raw), "&")
	if raw == "" {
		return url.Values{}
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return url.Values{}
	}
	return values
}

func catalogQuery(_ string, p *Props, ctx *core.RenderContext) string {
	q := url.Values{}
	if ctx != nil {
		q.Set("projectId", ctx.ProjectID)
		if ctx.Lang != "" {
			q.Set("lang", ctx.Lang)
		}
	}
	filter := collectionFilter(p)
	encoded, _ := json.Marshal(filter)
	q.Set("filter", string(encoded))
	q.Set("sort", effectiveOrder(p))
	q.Set("page", strconv.Itoa(EffectivePage(p)))
	size := EffectivePageSize(p)
	if size == 0 {
		size = effectiveLimit(p)
		if size > MaxPageSize {
			size = MaxPageSize
		}
	}
	q.Set("pageSize", strconv.Itoa(size))
	return q.Encode()
}
