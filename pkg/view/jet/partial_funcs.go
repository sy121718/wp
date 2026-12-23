package jet

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/view/ui"
)

// createdLinkAttrPattern 是 createdLink 第四个参数（a 上的 data 钩子名）的允许形状。
// 只接受 data- 小写 kebab 形式，防止把任意属性名（如 onmouseover）拼进标签。
var createdLinkAttrPattern = regexp.MustCompile(`^data-[a-z0-9-]+$`)

const (
	badgePartialPath           = "admin/partials/badge.html"
	taskStatusBadgePartialPath = "admin/partials/task_status_badge.html"
	aiJobBadgePartialPath      = "admin/partials/ai_job_badge.html"
	severityBadgePartialPath   = "admin/partials/severity_badge.html"
	enumBadgePartialPath       = "admin/partials/enum_badge.html"
	emptyStatePartialPath      = "admin/partials/empty_state.html"
	csrfFieldPartialPath       = "admin/partials/csrf_field.html"
	paginationPartialPath      = "admin/partials/pagination.html"
	createdLinkPartialPath     = "admin/partials/created_link.html"
	statSparkPartialPath       = "admin/partials/stat_spark.html"
)

// partialVars 把请求级取词上下文透传给片段：t / lang 来自执行期 VarMap。
func partialVars(r *jet.Runtime) jet.VarMap {
	vars := make(jet.VarMap)
	if tv := r.Resolve("t"); tv.IsValid() && tv.CanInterface() {
		vars.Set("t", tv.Interface())
	}
	if lv := r.Resolve("lang"); lv.IsValid() && lv.CanInterface() {
		vars.Set("lang", lv.Interface())
	}
	if cv := r.Resolve("csrf_token"); cv.IsValid() && cv.CanInterface() {
		vars.Set("csrf_token", cv.Interface())
	}
	for _, key := range []string{"canAccess", "resource"} {
		if av := r.Resolve(key); av.IsValid() && av.CanInterface() {
			vars.Set(key, av.Interface())
		}
	}
	return vars
}

// renderPartial 在当前 Jet 运行时下执行指定片段模板，透传请求级 t 与 lang。
//
// 不把 HTML 拼在 Go 代码里：所有标签与转义仍由 Jet 模板完成，这里只把渲染委托给固定片段。
func renderPartial(set *jet.Set, tplPath string, data any) jet.Renderer {
	return jet.RendererFunc(func(r *jet.Runtime) {
		if set == nil || r == nil || r.Writer == nil {
			return
		}
		tpl, err := set.GetTemplate(tplPath)
		if err != nil {
			panic(fmt.Errorf("jet partial %s: %w", tplPath, err))
		}
		if err := tpl.Execute(r.Writer, partialVars(r), data); err != nil {
			panic(fmt.Errorf("jet partial %s execute: %w", tplPath, err))
		}
	})
}

// emptyStateGlobal 是 {{ emptyState(title) }} / {{ emptyState(title, href, label) }} 的入口。
//
// 入参是已取好词的文案（与 badge 一致，片段不取词）；缺省参数按零值处理，
// 最终仍由 admin/partials/empty_state.html 渲染，Go 不拼 HTML。
func emptyStateGlobal(set *jet.Set) jet.Func {
	return func(a jet.Arguments) reflect.Value {
		data := map[string]any{}
		if a.IsSet(0) {
			data["title"] = a.Get(0).Interface()
		}
		if a.IsSet(1) {
			// 与 createdLink 同一注入面：这个串会进 <a href>，同样过白名单。
			data["actionHref"] = safeURL(a.Get(1).Interface())
		}
		if a.IsSet(2) {
			data["actionLabel"] = a.Get(2).Interface()
		}
		return reflect.ValueOf(renderPartial(set, emptyStatePartialPath, data))
	}
}

// pagerBarGlobal 是 {{ pagerBar(page, reqPath) }} 的入口：把分页事实交给
// ui.NewPagination 后委托 admin/partials/pagination.html 渲染。
//
// 参数可能来自缺键的页面数据（.["Pagination"]），所以按 jet.Func 用 IsSet 取值；
// 缺省时构造器给零值（片段 Present=false，不输出任何字节）。
func pagerBarGlobal(set *jet.Set) jet.Func {
	return func(a jet.Arguments) reflect.Value {
		var page any
		if a.IsSet(0) {
			page = a.Get(0).Interface()
		}
		var reqPath string
		if a.IsSet(1) {
			// reqPath 会被拼进分页链接的 href，页面数据可能来自不可信来源，
			// 统一过 safeURL 白名单后再交 NewPagination。
			reqPath = safeURL(a.Get(1).Interface())
		}
		return reflect.ValueOf(renderPartial(set, paginationPartialPath, ui.NewPagination(page, reqPath)))
	}
}

// createdLinkGlobal 是 {{ createdLink(message, href, label) }} 的入口。
//
// 新建成功片段统一走 admin/partials/created_link.html：状态句、链接地址与文案都由
// 调用点（Jet）准备好，Go 只搬运；第四个参数是可选的 data 钩子名（迁移存量页面时
// 保留原有 data-write-nav 选择器）。
func createdLinkGlobal(set *jet.Set) jet.Func {
	return func(a jet.Arguments) reflect.Value {
		data := map[string]any{}
		if a.IsSet(0) {
			data["message"] = a.Get(0).Interface()
		}
		if a.IsSet(1) {
			// href 直接落进 a 标签，走与 queryURL / pageBase 同一套白名单。
			data["href"] = safeURL(a.Get(1).Interface())
		}
		if a.IsSet(2) {
			data["label"] = a.Get(2).Interface()
		}
		if a.IsSet(3) {
			if link := stringify(a.Get(3).Interface()); createdLinkAttrPattern.MatchString(link) {
				data["link"] = link
			}
		}
		return reflect.ValueOf(renderPartial(set, createdLinkPartialPath, data))
	}
}

// csrfFieldGlobal 是 {{ csrfField() }} 的入口：把当前页面顶层数据（含 csrf_token）
// 作为上下文交给 admin/partials/csrf_field.html，转义仍由 Jet 完成。
//
// 只认 map 上下文（后台页面与片段经 prepareView 注入 csrf_token 的形态）：
// struct 上下文下传空 map，片段渲染成空 value，渲染失败会由失败出口处理，
// 不会让缺键把整页打崩（与直接 include 该片段时的边界一致）。
func csrfFieldGlobal(set *jet.Set) func() jet.Renderer {
	return func() jet.Renderer {
		return jet.RendererFunc(func(r *jet.Runtime) {
			if set == nil || r == nil || r.Writer == nil {
				return
			}
			tpl, err := set.GetTemplate(csrfFieldPartialPath)
			if err != nil {
				panic(fmt.Errorf("jet partial %s: %w", csrfFieldPartialPath, err))
			}
			data := any(map[string]any{})
			hasMapToken := false
			if ctx := r.Context(); ctx.IsValid() && ctx.CanInterface() {
				v := ctx
				for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
					if v.IsNil() {
						break
					}
					v = v.Elem()
				}
				if v.IsValid() && v.Kind() == reflect.Map && v.Type().Key().Kind() == reflect.String {
					data = ctx.Interface()
					hasMapToken = v.MapIndex(reflect.ValueOf("csrf_token")).IsValid()
				}
			}
			if !hasMapToken {
				if cv := r.Resolve("csrf_token"); cv.IsValid() && cv.CanInterface() {
					data = map[string]any{"csrf_token": cv.Interface()}
				}
			}
			if err := tpl.Execute(r.Writer, partialVars(r), data); err != nil {
				panic(fmt.Errorf("jet partial %s execute: %w", csrfFieldPartialPath, err))
			}
		})
	}
}

func badgeGlobal(set *jet.Set) func(tone, label any) jet.Renderer {
	return func(tone, label any) jet.Renderer {
		return renderPartial(set, badgePartialPath, ui.NewBadge(stringify(tone), stringify(label)))
	}
}

func taskBadgeGlobal(set *jet.Set) func(status any) jet.Renderer {
	return func(status any) jet.Renderer {
		return renderPartial(set, taskStatusBadgePartialPath, stringify(status))
	}
}

func aiJobBadgeGlobal(set *jet.Set) func(state any) jet.Renderer {
	return func(state any) jet.Renderer {
		return renderPartial(set, aiJobBadgePartialPath, stringify(state))
	}
}

// enumBadgeGlobal 是 {{ enumBadge(kind, value, label) }} 的入口：档位判断交给固定片段，
// 业务层只给枚举取值与已取好词的文案。
func enumBadgeGlobal(set *jet.Set) func(kind, value, label any) jet.Renderer {
	return func(kind, value, label any) jet.Renderer {
		return renderPartial(set, enumBadgePartialPath, ui.NewEnumBadge(stringify(kind), stringify(value), stringify(label)))
	}
}

func severityBadgeGlobal(set *jet.Set) func(severity any) jet.Renderer {
	return func(severity any) jet.Renderer {
		return renderPartial(set, severityBadgePartialPath, stringify(severity))
	}
}

// statSparkGlobal 是 {{ statSpark(series, field, tone) }} 的入口：
// 从业务切片提取序列并委托 admin/partials/stat_spark.html 渲染，点数不足 2 时输出空。
func statSparkGlobal(set *jet.Set) jet.Func {
	return func(a jet.Arguments) reflect.Value {
		var series any
		if a.IsSet(0) {
			series = a.Get(0).Interface()
		}
		var field string
		if a.IsSet(1) {
			field = strings.TrimSpace(stringify(a.Get(1).Interface()))
		}
		tone := "c1"
		if a.IsSet(2) {
			switch strings.TrimSpace(stringify(a.Get(2).Interface())) {
			case "c1", "c2", "c3", "c4", "c5":
				tone = strings.TrimSpace(stringify(a.Get(2).Interface()))
			}
		}
		pts := extractSparkPoints(series, field)
		return reflect.ValueOf(renderPartial(set, statSparkPartialPath, map[string]string{
			"Points": pts,
			"Tone":   tone,
		}))
	}
}

// extractSparkPoints 从结构体切片或数值切片提取逗号分隔的趋势点序列；不足 2 点返回空串。
func extractSparkPoints(series any, field string) string {
	if series == nil {
		return ""
	}
	if raw, ok := series.(string); ok {
		parts := strings.Split(raw, ",")
		pts := make([]string, 0, len(parts))
		for _, p := range parts {
			s := strings.TrimSpace(p)
			if s == "" {
				continue
			}
			if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				pts = append(pts, strconv.FormatFloat(f, 'f', -1, 64))
			}
		}
		if len(pts) < 2 {
			return ""
		}
		return strings.Join(pts, ",")
	}

	rv := reflect.ValueOf(series)
	for rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return ""
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return ""
	}
	n := rv.Len()
	if n < 2 {
		return ""
	}

	pts := make([]string, 0, n)
	for i := 0; i < n; i++ {
		elem := rv.Index(i)
		for elem.Kind() == reflect.Interface || elem.Kind() == reflect.Pointer {
			if elem.IsNil() {
				elem = reflect.Value{}
				break
			}
			elem = elem.Elem()
		}
		if !elem.IsValid() {
			continue
		}
		val := elem
		if field != "" {
			if elem.Kind() == reflect.Struct {
				val = elem.FieldByName(field)
			} else if elem.Kind() == reflect.Map && elem.Type().Key().Kind() == reflect.String {
				val = elem.MapIndex(reflect.ValueOf(field))
			} else {
				continue
			}
		}
		if formatted, ok := formatSparkNumber(val); ok {
			pts = append(pts, formatted)
		}
	}
	if len(pts) < 2 {
		return ""
	}
	return strings.Join(pts, ",")
}

func formatSparkNumber(v reflect.Value) (string, bool) {
	if !v.IsValid() {
		return "", false
	}
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return "", false
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(v.Uint(), 10), true
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true
	default:
		return "", false
	}
}
