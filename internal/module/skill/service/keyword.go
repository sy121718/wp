package skillservice

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	skilldto "go_wp/internal/module/skill/dto"
)

type intent struct {
	name, format string
	weight       int
	pattern      *regexp.Regexp
}

// 仅以给出的动词、修饰语推断意图，不把没有修饰语的品类词直接当作购买需求。
var intents = []intent{
	{"故障排查", "按症状分支的排查说明", 1, regexp.MustCompile(`(?i)故障|失灵|排查|不工作|无法启动|打不开|开不了机|无法|怎么办|维修|\b(troubleshoot(ing)?|fix|repair|not working)\b`)},
	{"比较选型", "同口径对比与选择指南", 2, regexp.MustCompile(`(?i)区别|对比|比较|哪个好|怎么选择|如何选择|怎么选|如何选|选购|推荐|测评|评测|\b(vs\.?|versus|best|compar(e|ison)|reviews?|buying guide)\b`)},
	{"交易", "商品详情或品类页", 3, regexp.MustCompile(`(?i)怎么买|如何买|在哪买|哪里购买|如何购买|怎么购买|购买|下单|价格|多少钱|报价|优惠|批发|哪里买|\b(buy|prices?|pricing|order|discount|shop|wholesale|for sale)\b`)},
	{"导航", "品牌或服务入口", 1, regexp.MustCompile(`(?i)官网|登录|门店|地址|\b(official|login|near me|store locator)\b`)},
	{"使用方法", "分步操作说明", 1, regexp.MustCompile(`(?i)怎么|如何|教程|指南|方法|步骤|\b(how to|guide|tutorial|instructions?)\b`)},
	{"了解信息", "概念解答与适用条件", 1, regexp.MustCompile(`(?i)什么是|是什么|为什么|原理|定义|\b(what is|why|definition)\b`)},
}
var general = intent{name: "主题待细分", format: "优先核对现有主题页", weight: 1}

func intentOf(text string) intent {
	for _, item := range intents {
		if item.pattern.MatchString(text) {
			return item
		}
	}
	return general
}

var termBreak = regexp.MustCompile(`[\n,，、;；|]+`)
var ignoredWords = regexp.MustCompile(`(?i)请帮我|请分析|分析一下|关键词研究|关键词|关于|介绍一下|撰写|\b(a|an|and|the|of|to|in|for|is|are|please)\b`)

func normalize(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}

type topic struct {
	label, root string
	terms       []string
	intent      intent
	metrics     []skilldto.AnalysisMetric
}

func subject(text string) string {
	clean := ignoredWords.ReplaceAllString(text, " ")
	for _, i := range intents {
		clean = i.pattern.ReplaceAllString(clean, " ")
	}
	parts := strings.FieldsFunc(strings.ToLower(clean), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	slices.Sort(parts)
	if len(parts) == 0 {
		return normalize(text)
	}
	return strings.Join(parts, "")
}

func topics(in skilldto.AnalysisInput) []topic {
	var groups []topic
	add := func(word string, m *skilldto.AnalysisMetric) {
		word = strings.TrimSpace(word)
		if word == "" {
			return
		}
		i := intentOf(word)
		root := subject(word)
		idx := slices.IndexFunc(groups, func(g topic) bool { return g.intent.name == i.name && g.root == root })
		if idx < 0 {
			idx = len(groups)
			groups = append(groups, topic{label: word, root: root, intent: i})
		}
		g := &groups[idx]
		if !slices.Contains(g.terms, word) {
			g.terms = append(g.terms, word)
		}
		if m != nil {
			g.metrics = append(g.metrics, *m)
		}
	}
	for _, k := range in.Keywords {
		add(k, nil)
	}
	for _, m := range in.Metrics {
		add(m.Keyword, &m)
	}
	if len(groups) == 0 {
		for _, k := range termBreak.Split(in.Query, 61) {
			if len(groups) == 60 {
				break
			}
			add(clip(k, 160), nil)
		}
	}
	if len(groups) == 0 {
		add(clip(in.Query, 160), nil)
	}
	return groups
}

func metricEvidence(t topic) []string {
	var rows []string
	for _, m := range t.metrics {
		var facts []string
		if m.Impressions != nil {
			facts = append(facts, fmt.Sprintf("展示 %d", *m.Impressions))
		}
		if m.Clicks != nil {
			facts = append(facts, fmt.Sprintf("点击 %d", *m.Clicks))
		}
		if m.Clicks != nil && m.Impressions != nil && *m.Impressions > 0 {
			facts = append(facts, fmt.Sprintf("由点击和展示计算点击率 %.2f%%", 100*float64(*m.Clicks)/float64(*m.Impressions)))
		}
		if m.Volume != nil {
			facts = append(facts, fmt.Sprintf("估算搜索量 %d", *m.Volume))
		}
		if m.Difficulty != nil {
			facts = append(facts, fmt.Sprintf("难度 %g", *m.Difficulty))
		}
		if m.Volume != nil && m.Difficulty != nil && *m.Difficulty > 0 && t.intent.name != general.name && !math.IsInf(float64(*m.Volume)*float64(t.intent.weight) / *m.Difficulty, 0) {
			facts = append(facts, fmt.Sprintf("按搜索量 × %d ÷ 难度计算优先值 %.1f", t.intent.weight, float64(*m.Volume)*float64(t.intent.weight) / *m.Difficulty))
		}
		rows = append(rows, fmt.Sprintf("%s〔%s〕%s", m.Keyword, m.Source, strings.Join(facts, "，")))
	}
	return rows
}

func normalizedURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	q := u.Query()
	for key := range q {
		if strings.HasPrefix(strings.ToLower(key), "utm_") {
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode()
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimSuffix(u.Path, "/")
	return u.String()
}

type match struct {
	owners, related, blocked []skilldto.AnalysisPage
}

type indexedSection struct {
	intent, normalized, subject string
}
type indexedPage struct {
	page     skilldto.AnalysisPage
	sections []indexedSection
	blocked  bool
}

var unavailablePage = regexp.MustCompile(`(?i)\b(noindex|redirect|draft|archived|unpublished)\b|已下架|已归档|待发布|未发布|已重定向|状态[：:]?草稿`)

// 同一批 URL 只拆词一次。去掉跟踪参数和锚点，不把重复引用计成多个页面。
func indexPages(pages []skilldto.AnalysisPage) []indexedPage {
	out := make([]indexedPage, 0, len(pages))
	seen := map[string]bool{}
	for _, p := range pages {
		u, _ := url.Parse(p.URL)
		u.Scheme, u.Host = "", ""
		key := normalizedURL(u.String())
		if seen[key] {
			continue
		}
		seen[key] = true
		page := indexedPage{page: p, blocked: unavailablePage.MatchString(p.Coverage)}
		for _, section := range append([]string{p.Title}, termBreak.Split(p.Coverage, -1)...) {
			if strings.TrimSpace(section) == "" {
				continue
			}
			page.sections = append(page.sections, indexedSection{intentOf(section).name, normalize(section), subject(section)})
		}
		out = append(out, page)
	}
	return out
}

func pageMatches(t topic, pages []indexedPage) match {
	var out match
	var terms []string
	for _, word := range t.terms {
		if n := normalize(word); n != "" {
			terms = append(terms, n)
		}
	}
	for _, page := range pages {
		owner, related := false, false
		for _, section := range page.sections {
			full := slices.ContainsFunc(terms, func(term string) bool { return strings.Contains(section.normalized, term) })
			if !full && (t.root == "" || !strings.Contains(section.normalized, t.root) && !strings.Contains(section.subject, t.root)) {
				continue
			}
			if section.intent == t.intent.name || full && t.intent.name == general.name {
				owner = true
				break
			}
			related = true
		}
		if page.blocked && (owner || related) {
			out.blocked = append(out.blocked, page.page)
		} else if owner {
			out.owners = append(out.owners, page.page)
		} else if related {
			out.related = append(out.related, page.page)
		}
	}
	return out
}

func (m match) evidence() []string {
	var rows []string
	for _, page := range append(append(m.owners, m.related...), m.blocked...) {
		if len(rows) == 4 {
			break
		}
		rows = append(rows, page.Title+" · "+page.URL)
	}
	return rows
}

func researchKeywords(in skilldto.AnalysisInput) skilldto.SkillReport {
	groups := topics(in)
	pages := indexPages(in.Pages)
	total := 0
	var r skilldto.SkillReport
	for _, g := range groups {
		total += len(g.terms)
		m := pageMatches(g, pages)
		f := skilldto.SkillFinding{Kind: "intent", Title: g.label, Detail: fmt.Sprintf("意图推断为%s。建议形式为%s。", g.intent.name, g.intent.format)}
		if len(g.terms) > 1 {
			f.Detail += " 合并相同意图的写法：" + strings.Join(g.terms[1:], "、") + "。"
		}
		switch len(m.owners) {
		case 0:
			f.Action = "核对承接页后再安排内容"
		case 1:
			f.URL = m.owners[0].URL
			f.Action = "沿用已有承接页"
		default:
			f.Action = "核对多个相同意图页面的分工，避免新增竞争页"
		}
		f.Evidence = append(metricEvidence(g), m.evidence()...)
		r.Findings = append(r.Findings, f)
	}
	r.Summary = fmt.Sprintf("按词形与意图将 %d 个候选词归为 %d 组。", total, len(groups))
	if in.Market != "" {
		r.Summary += " 指定市场为" + in.Market + "。"
	} else {
		r.Limitations = append(r.Limitations, "未指定市场，不跨地区比较需求。")
	}
	if len(in.Metrics) == 0 {
		r.Limitations = append(r.Limitations, "没有来源明确的需求指标，不能推断搜索量、排名或难度。")
	}
	r.Limitations = append(r.Limitations, "词形分组只用于初筛，未验证搜索结果重合或真实库存。")
	return r
}

func analyzeGaps(in skilldto.AnalysisInput) skilldto.SkillReport {
	groups := topics(in)
	pages := indexPages(in.Pages)
	var r skilldto.SkillReport
	for _, g := range groups {
		m := pageMatches(g, pages)
		f := skilldto.SkillFinding{Title: g.label, Detail: "目标意图为" + g.intent.name + "。", Evidence: append(m.evidence(), metricEvidence(g)...)}
		switch {
		case len(m.owners) > 1:
			f.Kind = "consolidate"
			f.Action = "合并同意图内容或区分页面职责"
			f.Detail += fmt.Sprintf("有 %d 个页面可能承接同一问题，先确定主页面，避免再建一页。", len(m.owners))
		case len(m.owners) == 1:
			f.Kind = "update"
			f.URL = m.owners[0].URL
			f.Action = "更新现有页面"
			f.Detail += "现有内容命中该意图，优先补充最新依据和未回答的细节。"
		case len(m.blocked) > 0:
			f.Kind = "review"
			f.Action = "先核对草稿、下架、重定向或禁止索引状态"
			f.Detail += "相关记录存在可用性风险，暂不安排新建或复用。"
		case len(in.Pages) == 0:
			f.Kind = "unverified"
			f.Action = "补充本站标题、URL 与覆盖范围"
			f.Detail += "没有页面清单，无法判定缺失。"
		case len(m.related) > 0:
			f.Kind = "extend"
			f.URL = m.related[0].URL
			f.Action = "先检查相关页能否增加独立小节"
			f.Detail += "主题已出现，但未命中该意图。需独立解答时才安排" + g.intent.format + "并关联原页。"
		default:
			f.Kind = "create_candidate"
			f.Action = "核实需求和全站覆盖后考虑新建"
			f.Detail += "本次样本未匹配。建议形式为" + g.intent.format + "。"
		}
		r.Findings = append(r.Findings, f)
	}
	r.Summary = fmt.Sprintf("将 %d 组问题与提供的 %d 条页面记录对照。", len(groups), len(in.Pages))
	r.Limitations = []string{"标题和覆盖摘要只代表本次样本，不能据此认定全站缺页、排名竞争或商品在售。"}
	return r
}
