package lighthouse

import (
	"bytes"
	"cmp"
	"errors"
	"math"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"
	"golang.org/x/net/html"
)

// Report 只保留分类分、性能读数和可操作的诊断，不向调用方传递原始 LHR、截图或页面片段。
type Report struct {
	Scores     map[string]int `json:"scores"`
	Incomplete bool           `json:"incomplete"`
	Metrics    Metrics        `json:"metrics"`
	Issues     []Issue        `json:"issues"`
}

// Metrics 除 CLS 是原始偏移分数外，其他值均为毫秒。
type Metrics struct {
	FCP float64 `json:"fcp"`
	LCP float64 `json:"lcp"`
	TBT float64 `json:"tbt"`
	CLS float64 `json:"cls"`
	SI  float64 `json:"si"`
}

type Issue struct {
	Category string  `json:"category"`
	Kind     string  `json:"kind"`
	NodeID   string  `json:"nodeId,omitempty"`
	Resource string  `json:"resource,omitempty"`
	Value    float64 `json:"value,omitempty"`
}

type audit struct {
	Score            *float64
	ScoreDisplayMode string
	NumericValue     *float64
	NumericUnit      string
	// Lighthouse 的表格、嵌套列表、检查清单使用不同的 items 形状。
	Details struct{ Items any }
}

type auditRef struct {
	Group  string
	ID     string
	Weight float64
}

type category struct {
	Score     *float64
	AuditRefs []auditRef
}

var categoryIDs = []string{"performance", "accessibility", "best-practices", "seo"}

type result struct {
	RuntimeError      *struct{}
	ConfigSettings    struct{ FormFactor string }
	FinalDisplayedURL string
	FinalURL          string
	Categories        map[string]category
	Audits            map[string]audit
}

// Parse 读取移动端四分类报告。只信任 Lighthouse 给出的分类分，不用诊断项重算。
func Parse(raw, markup []byte) (Report, error) {
	var lhr result
	if err := json.Unmarshal(raw, &lhr); err != nil || lhr.RuntimeError != nil {
		return Report{}, errors.New("Lighthouse 运行失败或报告格式无效")
	}
	if lhr.ConfigSettings.FormFactor != "mobile" {
		return Report{}, errors.New("Lighthouse 报告缺少移动端检测配置")
	}
	out := Report{Scores: make(map[string]int, len(categoryIDs))}
	for _, id := range categoryIDs {
		score := lhr.Categories[id].Score
		if score == nil || *score < 0 || *score > 1 {
			return Report{}, errors.New("Lighthouse 缺少有效分类分数 " + id)
		}
		out.Scores[id] = int(math.Round(*score * 100))
	}
	m := &out.Metrics
	for _, field := range []struct {
		id, unit string
		dst      *float64
	}{
		{"first-contentful-paint", "millisecond", &m.FCP},
		{"largest-contentful-paint", "millisecond", &m.LCP},
		{"total-blocking-time", "millisecond", &m.TBT},
		{"cumulative-layout-shift", "unitless", &m.CLS},
		{"speed-index", "millisecond", &m.SI},
	} {
		a := lhr.Audits[field.id]
		if a.NumericValue == nil || *a.NumericValue < 0 || a.ScoreDisplayMode == "error" || a.NumericUnit != "" && a.NumericUnit != field.unit {
			return Report{}, errors.New("Lighthouse 缺少有效指标 " + field.id)
		}
		*field.dst = *a.NumericValue
	}
	network := lhr.Audits["network-requests"]
	requests := network.rows()
	if network.ScoreDisplayMode == "error" || !slices.ContainsFunc(requests, mainDocument) {
		return Report{}, errors.New("Lighthouse 报告缺少主文档网络记录")
	}
	root, err := html.Parse(bytes.NewReader(markup))
	if err != nil {
		return Report{}, errors.New("无法解析发布页面")
	}
	base := cmp.Or(lhr.FinalDisplayedURL, lhr.FinalURL)
	if base == "" {
		for _, req := range requests {
			if mainDocument(req) {
				base = text(req, "url")
				break
			}
		}
	}
	loc := newLocator(root, base)
	out.Issues, out.Incomplete = loc.performanceIssues(lhr.Audits, requests, *m)
	for _, id := range categoryIDs[1:] {
		issues, err := loc.categoryIssues(id, lhr.Categories[id].AuditRefs, lhr.Audits)
		if err != nil {
			return Report{}, err
		}
		out.Issues = append(out.Issues, issues...)
	}
	return out, nil
}

var (
	nodeClass     = regexp.MustCompile(`^sky-c-([A-Za-z0-9_-]{1,64})$`)
	backgroundURL = regexp.MustCompile(`(?i)url\(\s*['"]?([^'"()\s]+)['"]?\s*\)`)
	selectorClass = regexp.MustCompile(`\.sky-c-([A-Za-z0-9_-]+)`)
	assetName     = regexp.MustCompile(`(?i)^[a-z0-9_-][a-z0-9._-]{0,119}\.(?:avif|webp|png|jpe?g|gif|svg|ico|js|mjs|css|woff2?|ttf|otf|mp4|webm|mp3|wasm)$`)
)

// locator 只在本次解析期间保留正式产物的节点和资源索引。多处复用同一资源时不能猜测所属节点。
type locator struct {
	root   *html.Node
	base   *url.URL
	known  map[string]bool
	owners map[string]string
}

func classID(classes string) string {
	for _, class := range strings.Fields(classes) {
		if match := nodeClass.FindStringSubmatch(class); match != nil {
			return match[1]
		}
	}
	return ""
}

func newLocator(root *html.Node, base string) *locator {
	l := &locator{root: root, known: make(map[string]bool), owners: make(map[string]string)}
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		l.base = u
	}
	var visit func(*html.Node, string)
	visit = func(n *html.Node, id string) {
		for _, attr := range n.Attr {
			if attr.Key == "class" {
				if own := classID(attr.Val); own != "" {
					id = own
					l.known[id] = true
				}
			}
		}
		if id != "" {
			for _, a := range n.Attr {
				switch a.Key {
				case "href":
					if n.Data == "a" && !strings.HasPrefix(a.Val, "#") {
						l.register(a.Val, id, "link:")
					}
				case "src", "poster", "data-src", "data-bg", "data-bg-video-src":
					l.register(a.Val, id, "")
				case "style":
					for _, ref := range backgroundURL.FindAllStringSubmatch(a.Val, -1) {
						l.register(ref[1], id, "")
					}
				case "srcset", "data-srcset":
					for _, candidate := range strings.Split(a.Val, ",") {
						if fields := strings.Fields(candidate); len(fields) > 0 {
							l.register(fields[0], id, "")
						}
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, id)
		}
	}
	visit(root, "")
	return l
}

func (l *locator) asset(raw string) (key, name string) {
	if raw == "" {
		return "", ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return "", ""
	}
	if l.base != nil {
		u = l.base.ResolveReference(u)
	}
	if u.Path == "/analytics/collect" {
		return "", ""
	}
	key = strings.ToLower(u.Host) + u.EscapedPath()
	name = path.Base(u.EscapedPath())
	if !assetName.MatchString(name) {
		name = ""
	}
	return key, name
}

func (l *locator) register(raw, id, prefix string) {
	key, _ := l.asset(raw)
	if key == "" {
		return
	}
	key = prefix + key
	if old, ok := l.owners[key]; ok && old != id {
		id = ""
	}
	l.owners[key] = id
}

// Lighthouse core/lib/page-functions.js 的 getNodePath 按兄弟序号和节点名成对编码，
// 空白文本不计数，DOCTYPE、注释及非空文本参与。动态 DOM 和产物不一致时放弃路径。
func (l *locator) byPath(raw string) *html.Node {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	if len(parts)%2 != 0 {
		return nil
	}
	n := l.root
	for i := 0; i < len(parts); i += 2 {
		pos, err := strconv.Atoi(parts[i])
		if err != nil || pos < 0 {
			return nil
		}
		child := n.FirstChild
		for ; child != nil; child = child.NextSibling {
			if child.Type == html.TextNode && strings.TrimSpace(child.Data) == "" {
				continue
			}
			if pos == 0 {
				break
			}
			pos--
		}
		if child == nil || child.Type != html.ElementNode || !strings.EqualFold(child.Data, parts[i+1]) {
			return nil
		}
		n = child
	}
	return n
}

type row = map[string]any

func text(r row, key string) string    { v, _ := r[key].(string); return v }
func number(r row, key string) float64 { v, _ := r[key].(float64); return v }

func (l *locator) locate(r row) (id, name string) {
	node, _ := r["node"].(row)
	if node == nil {
		node = r
	}
	raw := text(r, "url")
	if source, ok := r["sourceLocation"].(row); ok && raw == "" {
		raw = text(source, "url")
	}
	target := l.byPath(text(node, "path"))
	for n := target; n != nil; n = n.Parent {
		for _, a := range n.Attr {
			if raw == "" && n == target && a.Key == "src" {
				raw = a.Val
			}
			if a.Key == "class" && id == "" {
				id = classID(a.Val)
			}
		}
	}
	if snippet := text(node, "snippet"); snippet != "" {
		z := html.NewTokenizer(strings.NewReader(snippet))
		if tok := z.Next(); tok == html.StartTagToken || tok == html.SelfClosingTagToken {
			for _, a := range z.Token().Attr {
				if a.Key == "class" && l.known[classID(a.Val)] {
					id = classID(a.Val)
				}
				if raw == "" && a.Key == "src" {
					raw = a.Val
				}
			}
		}
	}
	key, name := l.asset(raw)
	if id == "" {
		id = l.owners[key]
	}
	// link-text 只提供链接目标和原文，按唯一目标定位，不输出链接和文字。
	if href := text(r, "href"); id == "" && href != "" {
		link, _ := l.asset(href)
		id = l.owners["link:"+link]
	}
	if id == "" {
		for _, match := range selectorClass.FindAllStringSubmatch(text(node, "selector"), -1) {
			if l.known[match[1]] {
				id = match[1]
			}
		}
	}
	return id, name
}

func (a audit) rows() []row {
	var out []row
	items, _ := a.Details.Items.([]any)
	for _, item := range items {
		r, ok := item.(row)
		if !ok {
			continue
		}
		if nested, ok := r["items"].([]any); ok {
			for _, entry := range nested {
				if sub, ok := entry.(row); ok {
					out = append(out, sub)
				}
			}
		} else {
			out = append(out, r)
		}
	}
	return out
}

func mainDocument(r row) bool {
	if !strings.EqualFold(text(r, "resourceType"), "document") || text(r, "sessionTargetType") == "iframe" {
		return false
	}
	if main, ok := r["experimentalFromMainFrame"].(bool); ok && !main {
		return false
	}
	u, err := url.Parse(text(r, "url"))
	status, ok := r["statusCode"].(float64)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && ok && (status == -1 || status == 0 || status >= 100 && status <= 599) && status == math.Trunc(status)
}

// 13.4.1 的 NetworkRequest 在未收到响应时保留初始状态 -1，加载失败也可能 finished=true。
func failedResource(r row) bool {
	raw := text(r, "url")
	u, err := url.Parse(raw)
	if err != nil || raw == "" || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" ||
		u.Path == "/analytics/collect" || strings.EqualFold(path.Base(u.Path), "favicon.ico") {
		return false
	}
	switch strings.ToLower(text(r, "resourceType")) {
	case "document":
		if !mainDocument(r) {
			return false
		}
	case "image", "stylesheet", "script", "font":
	default:
		return false
	}
	status, ok := r["statusCode"].(float64)
	finished, hasFinished := r["finished"].(bool)
	failed, _ := r["failed"].(bool)
	return ok && (status <= 0 || status >= 400) || hasFinished && !finished || failed || text(r, "blockedReason") != ""
}

func (l *locator) performanceIssues(audits map[string]audit, requests []row, m Metrics) ([]Issue, bool) {
	type suggestion struct {
		issue  Issue
		impact float64
	}
	var list []suggestion
	add := func(kind string, r row, value, impact float64) {
		id, name := l.locate(r)
		if id != "" {
			impact += 1
		}
		list = append(list, suggestion{Issue{Category: "performance", Kind: kind, NodeID: id, Resource: name, Value: value}, impact})
	}
	incomplete := false
	for _, r := range requests {
		if failedResource(r) {
			incomplete = true
			add("network", r, max(0, number(r, "statusCode")), 100)
		}
	}
	// 仅用于建议排序，不参与分数计算。按每项浪费的量级归一化，优先显示能定位的节点。
	hasLayout := false
	for _, spec := range []struct {
		id, kind, key string
		scale         float64
	}{
		{"image-delivery-insight", "image", "wastedBytes", 50000},
		{"render-blocking-insight", "blocking", "wastedMs", 100},
		{"font-display-insight", "font", "wastedMs", 100},
		{"unused-javascript", "javascript", "wastedBytes", 50000},
		{"unminified-javascript", "javascript", "wastedBytes", 50000},
		{"unused-css-rules", "css", "wastedBytes", 20000},
		{"unminified-css", "css", "wastedBytes", 20000},
		{"cache-insight", "cache", "wastedBytes", 100000},
		{"cls-culprits-insight", "layout", "score", 0.05},
	} {
		a := audits[spec.id]
		if a.Score != nil && *a.Score >= 1 || a.ScoreDisplayMode == "error" {
			continue
		}
		for _, r := range a.rows() {
			if raw := text(r, "url"); raw != "" {
				if key, _ := l.asset(raw); key == "" {
					continue
				}
			}
			value := number(r, spec.key)
			if value <= 0 {
				continue
			}
			if spec.kind == "layout" {
				if id, _ := l.locate(r); id == "" {
					continue
				}
				hasLayout = true
			}
			add(spec.kind, r, value, min(20, value/spec.scale))
		}
	}
	var lcp row
	for _, id := range []string{"lcp-breakdown-insight", "lcp-discovery-insight"} {
		for _, r := range audits[id].rows() {
			if target, res := l.locate(r); target != "" || res != "" {
				lcp = r
				break
			}
		}
		if lcp != nil {
			break
		}
	}
	// Lighthouse 13.4.1 的移动端 p10 与 performance 权重。指标建议按分项损失排序。
	for _, metric := range []struct {
		id, kind                 string
		value, threshold, weight float64
		target                   row
	}{
		{"largest-contentful-paint", "lcp", m.LCP, 2500, 25, lcp},
		{"cumulative-layout-shift", "cls", m.CLS, 0.1, 25, nil},
		{"total-blocking-time", "tbt", m.TBT, 200, 30, nil},
		{"first-contentful-paint", "fcp", m.FCP, 1800, 10, nil},
		{"speed-index", "si", m.SI, 3387, 10, nil},
	} {
		if metric.value > metric.threshold {
			impact := min(20, metric.value/metric.threshold)
			if score := audits[metric.id].Score; score != nil && *score >= 0 && *score <= 1 {
				impact = metric.weight * (1 - *score)
			}
			add(metric.kind, metric.target, metric.value, impact)
		}
	}
	for _, spec := range []struct{ id, kind string }{
		{"total-byte-weight", "payload"}, {"mainthread-work-breakdown", "mainthread"},
	} {
		a := audits[spec.id]
		if a.Score != nil && *a.Score < 0.9 && a.NumericValue != nil && *a.NumericValue > 0 {
			add(spec.kind, nil, *a.NumericValue, 1-*a.Score)
		}
	}
	slices.SortStableFunc(list, func(a, b suggestion) int { return cmp.Compare(b.impact, a.impact) })
	out := make([]Issue, 0, 10)
	seen := map[[3]string]bool{}
	counts := map[string]int{}
	for _, s := range list {
		i := s.issue
		key := [3]string{i.Kind, i.NodeID, i.Resource}
		if seen[key] || counts[i.Kind] >= 3 || i.Kind == "cls" && hasLayout {
			continue
		}
		seen[key] = true
		counts[i.Kind]++
		out = append(out, i)
		if len(out) == 10 {
			break
		}
	}
	return out, incomplete
}
