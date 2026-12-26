package jet

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/i18n"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
	"go_wp/pkg/view/ui"
)

func injectGlobals(set *jet.Set) {
	// 独立语言的模板片段可在局部绑定 t，不改变外层的请求语言。
	set.AddGlobal("tFor", TranslateFunc)
	set.AddGlobal("tableLayout", jet.Func(newTableLayout))
	set.AddGlobal("fieldDescription", fieldDescription)
	set.AddGlobal("money", money)
	set.AddGlobal("fixed", fixed)
	set.AddGlobal("percent", percent)
	set.AddGlobal("dateTime", dateTime)
	set.AddGlobal("date", date)
	set.AddGlobal("dateTimeLocal", dateTimeLocal)
	set.AddGlobal("siteDateTime", siteDateTime)
	set.AddGlobal("dateTimeSecond", dateTimeSecond)
	set.AddGlobal("fill", fill)
	set.AddGlobal("formValue", formValue)
	set.AddGlobal("formChecked", formChecked)
	set.AddGlobal("joinNonEmpty", joinNonEmpty)
	set.AddGlobal("join", joinValues)
	set.AddGlobal("textOr", jet.Func(textOr))
	set.AddGlobal("assetURL", jet.Func(assetURL))
	set.AddGlobal("trim", trimSpace)
	set.AddGlobal("richText", richText)
	set.AddGlobal("has", has)
	set.AddGlobal("currencyPrefix", currencyPrefix)
	set.AddGlobal("percentChange", percentChange)
	set.AddGlobal("percentChangeDir", percentChangeDir)
	set.AddGlobal("sprintf", sprintf)
	set.AddGlobal("queryURL", queryURL)
	set.AddGlobal("pageBase", pageBase)
	set.AddGlobal("safeURL", safeURL)
	set.AddGlobal("safeImgSrc", safeImgSrc)
	set.AddGlobal("jsonScript", jsonScriptGlobal())
	set.AddGlobal("route", route)
	set.AddGlobal("formatTime", formatTime)
	set.AddGlobal("truncateWidth", truncateWidth)
	set.AddGlobal("icon", iconGlobal())
	set.AddGlobal("badge", badgeGlobal(set))
	set.AddGlobal("taskBadge", taskBadgeGlobal(set))
	set.AddGlobal("aiJobBadge", aiJobBadgeGlobal(set))
	set.AddGlobal("severityBadge", severityBadgeGlobal(set))
	set.AddGlobal("enumBadge", enumBadgeGlobal(set))
	set.AddGlobal("emptyState", emptyStateGlobal(set))
	set.AddGlobal("pagerBar", pagerBarGlobal(set))
	set.AddGlobal("csrfField", csrfFieldGlobal(set))
	set.AddGlobal("slotKey", slotKey)
	set.AddGlobal("slotKindKey", slotKindKey)
	set.AddGlobal("createdLink", createdLinkGlobal(set))
	set.AddGlobal("statSpark", statSparkGlobal(set))
	set.AddGlobal("paginationProps", paginationPropsGlobal())
	set.AddGlobal("amount", amount)
	set.AddGlobal("amountDash", amountDash)
	set.AddGlobal("tokens", tokens)
	set.AddGlobal("tone", tone)
	set.AddGlobal("latency", latency)
	set.AddGlobal("navActive", NavActive)
	set.AddGlobal("navOpen", NavOpen)
	set.AddGlobal("navBranchActive", NavBranchActive)
	set.AddGlobal("navHasSubnav", NavHasSubnav)
	set.AddGlobal("navOwner", NavOwner)
	set.AddGlobal("navIsOwner", NavIsOwner)
	set.AddGlobal("navIsCurrent", NavIsCurrent)
	set.AddGlobal("navFirstURL", NavFirstURL)
	set.AddGlobal("navExternal", NavExternal)
	// 默认 fail-closed：请求期由 jet_render.go 经 VarMap 覆盖为真实授权函数；
	// 缺请求上下文（如独立渲染单测）一律返回 false，同时消除模板内 67 处 isset(canAccess) 探测。
	set.AddGlobal("resource", func(string, string) any { return nil })
	set.AddGlobal("canAccess", func(string, ...string) bool { return false })
}

// paginationPropsGlobal 允许未装载分页的页面省略参数。可选参数由 Jet 指定页码和页大小的查询键。
func paginationPropsGlobal() jet.Func {
	return func(a jet.Arguments) reflect.Value {
		var page any
		if a.IsSet(0) {
			page = a.Get(0).Interface()
		}
		var path string
		if a.IsSet(1) {
			path = safeURL(a.Get(1).Interface())
		}
		var keys []string
		for i := 2; i < a.NumOfArguments(); i++ {
			keys = append(keys, stringify(a.Get(i).Interface()))
		}
		return reflect.ValueOf(ui.NewPagination(page, path, keys...))
	}
}

func trimSpace(raw any) string {
	return strings.TrimSpace(stringify(raw))
}

func money(cents any, symbol string) string {
	n := toInt64("money", cents)

	if strings.TrimSpace(symbol) == "" {
		symbol = ""
	}

	whole, frac := n/100, n%100
	if frac < 0 {
		frac = -frac
	}
	body := strconv.FormatInt(whole, 10)

	if n < 0 && whole == 0 {
		body = "-0"
	}
	return symbol + body + "." + fmt.Sprintf("%02d", frac)
}

func fixed(v any, digits int) string {
	f := toFloat64("fixed", v)
	if digits < 0 {
		digits = 0
	}
	if digits > 6 {
		digits = 6
	}
	return strconv.FormatFloat(f, 'f', digits, 64)
}

func percent(v any, digits int) string {
	f := toFloat64("percent", v)
	if digits < 0 {
		digits = 0
	}
	if digits > 6 {
		digits = 6
	}
	return strconv.FormatFloat(f, 'f', digits, 64) + "%"
}

// tone 把系列序号映射到配色槽位（CSS 里的 --chart-c1..--chart-c8，1 起）。
//
// 配色是显示格式，归模板：service 只交序列数组，选哪一档颜色不关它的事。
// 槽位数（8）是样式表的约定，写在模板层，改主题时只改这里和 CSS。
func tone(i any) int {
	n := toInt64("tone", i)
	// toInt64 交的是 int64（模板里的序号/计数都是它），这里转成 int 再取模：
	// CSS 槽位是 1..8 的小整数，返回 int 才对得上 --chart-cN 的写法。
	return int(n%8) + 1
}

// tokens 把 token 数按量级缩写成 1.2M / 34.5K 这样的短串。
//
// 这是显示格式，归模板：service 只交整数 token，换单位/换语言/换精度都不该改后端。
func tokens(v any) string {
	n := toInt64("tokens", v)
	switch {
	case n >= 1_000_000_000:
		return strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64) + "B"
	case n >= 1_000_000:
		return strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64) + "M"
	case n >= 10_000:
		return strconv.FormatFloat(float64(n)/1e3, 'f', 1, 64) + "K"
	default:
		return strconv.FormatInt(n, 10)
	}
}

// latency 把毫秒数写成调用耗时（毫秒/秒两档）。
//
// 同样是显示格式：service 交 row.LatencyMs，怎么显示由模板决定。
func latency(v any) string {
	ms := toInt64("latency", v)
	if ms < 0 {
		ms = 0
	}
	if ms < 1000 {
		return strconv.FormatInt(ms, 10) + " ms"
	}
	return strconv.FormatFloat(float64(ms)/1000, 'f', 2, 64) + " s"
}

func dateTime(v any) string {
	t, ok := toTime("dateTime", v)
	if !ok {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

func date(v any) string {
	t, ok := toTime("date", v)
	if !ok {
		return ""
	}
	return t.Local().Format("2006-01-02")
}

func dateTimeLocal(v any) string {
	t, ok := toTime("dateTimeLocal", v)
	if !ok {
		return ""
	}
	local := t.Local()
	if local.Second() != 0 {
		return local.Format("2006-01-02T15:04:05")
	}
	return local.Format("2006-01-02T15:04")
}

func siteDateTime(v any) string {
	t, ok := toTime("siteDateTime", v)
	if !ok {
		return ""
	}
	return t.In(sitetz.Location()).Format("2006-01-02 15:04")
}

func dateTimeSecond(v any) string {
	t, ok := toTime("dateTimeSecond", v)
	if !ok {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func fill(pattern string, kv ...any) string {
	params := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		name, ok := kv[i].(string)
		if !ok {
			panic(misuse("fill", kv[i], "占位符名（字符串）"))
		}
		params[name] = stringify(kv[i+1])
	}
	out, ok := i18n.FillNamedPlaceholders(pattern, params)
	if !ok {
		logger.Scene("template").
			With("pattern", pattern).
			Warn("模板文案填充后仍有残留占位符（词条被改坏或参数名写错）")
	}
	return out
}

func formValue(echo url.Values, name string, fallback any) string {
	if echo != nil {
		if v, ok := echo[name]; ok && len(v) > 0 {
			return v[0]
		}
	}
	return stringify(fallback)
}

func formChecked(echo url.Values, name string, fallback bool) bool {
	if echo != nil {
		if v, ok := echo[name]; ok {
			if len(v) == 0 {
				return false
			}
			switch strings.ToLower(strings.TrimSpace(v[0])) {
			case "", "0", "false", "off", "no":
				return false
			default:
				return true
			}
		}
	}
	return fallback
}

// Stringify 把任意值转成模板输出的字符串（nil 为空串）。
func Stringify(v any) string { return stringify(v) }

func stringify(v any) string {
	if isNil(v) {
		return ""
	}
	return fmt.Sprint(v)
}

func percentChange(v any, digits int) string {
	if isNil(v) {
		return ""
	}
	f := toFloat64("percentChange", v)
	if f > 0 {
		return "+" + percent(f, digits)
	}
	return percent(f, digits)
}

func percentChangeDir(v any) string {
	if isNil(v) {
		return "none"
	}
	switch f := toFloat64("percentChangeDir", v); {
	case f > 0:
		return "up"
	case f < 0:
		return "down"
	default:
		return "flat"
	}
}

// IsNil 是模板辅助函数的导出名，供适配层与测试使用。
func IsNil(v any) bool { return isNil(v) }

func isNil(v any) bool {
	if v == nil {
		return true
	}
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
		return rv.IsNil()
	}
	return false
}

func joinNonEmpty(sep string, parts ...any) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(stringify(p)); v != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, sep)
}

// has 判断一个集合里有没有某个值。
//
// 模板用它在「多值字段」上做显示判断，例如模型的 InputTypes 里有没有 "text"：
// {{if has(row.InputTypes, "text")}}checked{{end}}。
// 支持切片/数组（按元素比较）与 map（按键存在），其它类型一律 false ——
// 模板里拿到 nil 或标量时不该 panic，也不该悄悄为真。
func has(collection any, want any) bool {
	if collection == nil {
		return false
	}
	wantStr := stringify(want)
	rv := reflect.ValueOf(collection)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if stringify(rv.Index(i).Interface()) == wantStr {
				return true
			}
		}
		return false
	case reflect.Map:
		for _, k := range rv.MapKeys() {
			if stringify(k.Interface()) == wantStr {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func currencyPrefix(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "", "CNY", "RMB":
		return "¥"
	default:
		return strings.ToUpper(strings.TrimSpace(code)) + " "
	}
}

func misuse(fn string, v any, want string) error {
	return fmt.Errorf("模板函数 %s：期望%s，实际 %T（值 %v）", fn, want, v, v)
}

func toInt64(fn string, v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case int32:
		return int64(n)
	case uint64:
		if n > math.MaxInt64 {
			panic(misuse(fn, v, "int64 范围内的整数"))
		}
		return int64(n)
	case uint:
		if uint64(n) > math.MaxInt64 {
			panic(misuse(fn, v, "int64 范围内的整数"))
		}
		return int64(n)
	case *int64:
		if n == nil {
			return 0
		}
		return *n
	case float64:

		if n != math.Trunc(n) {
			panic(misuse(fn, v, "整数（money 收整数分；小数通常是把元当分传了）"))
		}
		if n >= maxInt64AsFloat || n < minInt64AsFloat {
			panic(misuse(fn, v, "int64 范围内的整数"))
		}
		return int64(n)
	case float32:
		return toInt64(fn, float64(n))
	case nil:
		return 0
	default:
		panic(misuse(fn, v, "整数"))
	}
}

func amount(v any) string {
	if !amountPresent(v) {
		return ""
	}
	return strconv.FormatFloat(toFloat64("amount", v), 'f', -1, 64)
}

func amountDash(v any) string {
	if !amountPresent(v) {
		return "—"
	}
	return strconv.FormatFloat(toFloat64("amountDash", v), 'f', -1, 64)
}

func amountPresent(v any) bool {
	switch n := v.(type) {
	case nil:
		return false
	case *float64:
		return n != nil
	}
	return true
}

func toFloat64(fn string, v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case *float64:
		if n == nil {
			return 0
		}
		return *n
	case nil:
		return 0
	default:

		return float64(toInt64(fn, v))
	}
}

func toTime(fn string, v any) (t time.Time, ok bool) {
	switch tv := v.(type) {
	case time.Time:
		if tv.IsZero() {
			return time.Time{}, false
		}
		return tv, true
	case *time.Time:
		if tv == nil || tv.IsZero() {
			return time.Time{}, false
		}
		return *tv, true
	case nil:
		return time.Time{}, false

	case utils.JSONTime:
		if tv.IsZero() {
			return time.Time{}, false
		}
		return tv.Time(), true
	case *utils.JSONTime:
		if tv == nil || tv.IsZero() {
			return time.Time{}, false
		}
		return tv.Time(), true
	default:
		panic(misuse(fn, v, "时间"))
	}
}

const (
	maxInt64AsFloat = 9223372036854775808.0
	minInt64AsFloat = -9223372036854775808.0
)

func stringifyAll(args []any) []any {
	out := make([]any, len(args))
	for i, a := range args {
		out[i] = stringify(a)
	}
	return out
}

func sprintf(pattern string, args ...any) string {
	out := fmt.Sprintf(pattern, stringifyAll(args)...)
	if strings.Contains(out, "%!") || strings.Contains(out, "%s") {
		logger.Scene("template").
			With("pattern", pattern).
			Warn("模板位置填充后仍有未替换的占位符（词条被改坏或参数个数写错）")
	}
	return out
}

// richText 从存储的富文本对象里取出可编辑正文：商品/内容把正文存成
// {"html": "..."}，模板需要的是里面的 HTML 原文，不是一个 JSON 字面量。
// 不是对象形态时按纯字符串处理，空值给空串（编辑器就当空文档）。
func richText(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return richText(string(v))
	}
	switch v := reflect.ValueOf(raw); v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return richText(v.Bytes())
		}
	}
	out := map[string]any{}
	if b, err := jsonx.Marshal(raw); err == nil {
		_ = jsonx.Unmarshal(b, &out)
	}
	if value, ok := out["html"].(string); ok {
		return value
	}
	return ""
}

// joinValues 按原顺序保留空项，适用于表单里的逐行内容和图表数列。
func joinValues(items any, sep string) string {
	if values, ok := items.([]string); ok {
		return strings.Join(values, sep)
	}
	if items == nil {
		return ""
	}
	rv := reflect.ValueOf(items)
	if rv.Kind() != reflect.Array && rv.Kind() != reflect.Slice {
		panic(misuse("join", items, "数组或切片"))
	}
	var b strings.Builder
	for i := 0; i < rv.Len(); i++ {
		if i > 0 {
			b.WriteString(sep)
		}
		b.WriteString(stringify(rv.Index(i).Interface()))
	}
	return b.String()
}

// textOr 只替换缺失或长度为零的文本，保留 0、false 和空格。按需计算兜底词条。
func textOr(a jet.Arguments) reflect.Value {
	a.RequireNumOfArguments("textOr", 2, 2)
	v := a.Get(0)
	if v.IsValid() && v.CanInterface() && stringify(v.Interface()) != "" {
		return v
	}
	return a.Get(1)
}

// assetURL 仅接收本站静态路径。请求级变量在循环和局部块切换点上下文后仍可用。
func assetURL(a jet.Arguments) reflect.Value {
	a.RequireNumOfArguments("assetURL", 1, 1)
	var file string
	if err := a.ParseInto(&file); err != nil {
		a.Panicf("assetURL: %v", err)
	}
	if !strings.HasPrefix(file, "/static/") || strings.ContainsAny(file, "?#%\\") || path.Clean(file) != file || safeURL(file) != file {
		return reflect.ValueOf("#")
	}
	version := a.Runtime().Resolve("jsVer")
	if !version.IsValid() {
		// 直接执行模板（如部件示例）时没有 HTTP 渲染器注入变量。
		if ctx := a.Runtime().Context(); ctx.IsValid() && ctx.CanInterface() {
			version = attachRequestVars(nil, ctx.Interface())["jsVer"]
		}
	}
	v := ""
	if version.IsValid() && version.CanInterface() {
		v = stringify(version.Interface())
	}
	if v == "" {
		v = "0"
	}
	return reflect.ValueOf(queryURL(file, "v", v))
}

func queryURL(base string, kv ...any) string {
	return safeURL(pagination.QueryURL(base, kv...))
}

func pageBase(raw string, drop ...string) string {
	return safeURL(pagination.PageBase(raw, drop...))
}

func truncateWidth(raw any, width int) string {
	return utils.TruncateDisplayWidth(stringify(raw), width)
}

// FormatTime 是模板 formatTime 的导出名，供适配层使用。
func FormatTime(raw any) string { return formatTime(raw) }

func formatTime(raw any) string {
	switch v := raw.(type) {
	case time.Time:
		if v.IsZero() {
			return ""
		}
		return v.Local().Format("2006-01-02 15:04")
	case *time.Time:
		if v == nil || v.IsZero() {
			return ""
		}
		return v.Local().Format("2006-01-02 15:04")
	case utils.JSONTime:
		// JSONTime 内部就是 time.Time：先走类型分支，才不会退到字符串兜底再被按 UTC 解析一次。
		if v.IsZero() {
			return ""
		}
		return v.Time().Local().Format("2006-01-02 15:04")
	case *utils.JSONTime:
		if v == nil || v.IsZero() {
			return ""
		}
		return v.Time().Local().Format("2006-01-02 15:04")
	}
	s := strings.TrimSpace(stringify(raw))
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	// 不带时区的字面量按本地时区解释：time.Parse 会当成 UTC，再 Local() 就多加了 8 小时。
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Format("2006-01-02 15:04")
		}
	}
	return s
}

func slotKey(path string) string {
	switch path {
	case "title":
		return "slotTitle"
	case "name":
		return "slotName"
	case "slug":
		return "slotSlug"
	case "excerpt":
		return "slotExcerpt"
	case "body":
		return "slotBody"
	case "description":
		return "slotDesc"
	case "subtitle":
		return "slotSubtitle"
	case "seo/title", "settings/seo/title":
		return "slotSeoTitle"
	case "seo/description", "settings/seo/description":
		return "slotSeoDesc"
	case "seo/ogImage", "settings/seo/ogImage":
		return "slotSeoImg"
	case "route/slug":
		return "slotSlug"
	case "route":
		return "slotRoute"
	case "path":
		return "slotPath"
	case "url":
		return "slotUrl"
	default:
		return ""
	}
}

// slotKindKey 把槽位字段类型映射成词条 key，未知类型同样返回空 key。
func slotKindKey(kind string) string {
	switch kind {
	case "plain":
		return "slotKindPlain"
	case "text":
		return "slotKindText"
	case "html":
		return "slotKindHtml"
	case "media":
		return "slotKindMedia"
	case "url":
		return "slotKindUrl"
	case "slug":
		return "slotKindSlug"
	default:
		return ""
	}
}

// fieldDescription 保留调用方的描述顺序，再补充本次实际显示的提示和错误。
func fieldDescription(id string, help, message, existing any) string {
	var refs []string
	add := func(ref string) {
		if !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	for _, ref := range strings.Fields(stringify(existing)) {
		add(ref)
	}
	if stringify(help) != "" {
		add(id + "-hint")
	}
	if stringify(message) != "" {
		add(id + "-error")
	}
	return strings.Join(refs, " ")
}
