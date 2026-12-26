package skillservice

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	skilldto "go_wp/internal/module/skill/dto"
	"golang.org/x/net/html"
)

func auditTarget(in skilldto.AnalysisInput) string {
	if strings.TrimSpace(in.Text) != "" {
		return in.Text
	}
	return in.Query
}

type passage struct {
	line int
	text string
}

// 在英文句号分句前剥离行首列表标记，保留换行和项目的实际内容。
// 仅识别短序号，避免把四位年份或 1.8 等小数当作标记。
var orderedListMarker = regexp.MustCompile(`(?m)^[ \t]*[0-9]{1,3}[.)](?:[ \t]+|\r?$)`)

func passages(text string) []passage {
	text = orderedListMarker.ReplaceAllString(text, "")
	var out []passage
	// 行号按输入原文计。只读取可见文字，跳过脚本、样式和模板。
	z := html.NewTokenizer(strings.NewReader(text))
	var buf strings.Builder
	line, start := 1, 1
	flush := func() {
		if part := strings.TrimSpace(buf.String()); part != "" {
			out = append(out, passage{start, part})
		}
		buf.Reset()
	}
	skip := ""
	for {
		typ := z.Next()
		if typ == html.ErrorToken {
			flush()
			break
		}
		raw := string(z.Raw())
		end := line + strings.Count(raw, "\n")
		switch typ {
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			tag, _ := z.TagName()
			name := string(tag)
			if skip != "" {
				if name == skip && typ == html.EndTagToken {
					skip = ""
				}
			} else {
				switch name {
				case "script", "style", "template", "noscript":
					if typ == html.StartTagToken {
						skip = name
					}
				case "h1", "h2", "h3", "p", "div", "li", "br", "tr", "section":
					flush()
				}
			}
		case html.TextToken:
			if skip != "" {
				break
			}
			txt := string(z.Text())
			for index, c := range txt {
				if c == '\n' {
					flush()
					line++
					continue
				}
				if buf.Len() == 0 {
					if unicode.IsSpace(c) {
						continue
					}
					start = line
				}
				buf.WriteRune(c)
				if strings.ContainsRune("。！？；!?", c) || c == '.' && (index+1 == len(txt) || txt[index+1] == ' ') {
					flush()
				}
			}
		}
		line = end
	}
	return out
}

func sourceRef(s skilldto.AnalysisSource) string {
	if s.URL != "" {
		return s.Title + " · " + s.URL
	}
	return s.Title
}

// 数值与单位一并比较。提取出的数字本身不能证明整句属实。
var quantity = regexp.MustCompile(`[0-9]+(?:[.][0-9]+)?`)

type sourceIndex struct {
	exact    map[string]string
	template map[string]string
}

func statement(s string) string {
	return strings.Trim(strings.Join(strings.Fields(s), " "), "。！？；.!?;“”\"")
}

func indexSources(sources []skilldto.AnalysisSource) sourceIndex {
	idx := sourceIndex{exact: map[string]string{}, template: map[string]string{}}
	for _, s := range sources {
		for _, part := range passages(s.Excerpt) {
			v := statement(part.text)
			if len([]rune(v)) < 4 {
				continue
			}
			idx.exact[v] = sourceRef(s)
			if quantity.MatchString(v) {
				idx.template[quantity.ReplaceAllString(v, "#")] = sourceRef(s) + " · " + clip(v, 120)
			}
		}
	}
	return idx
}

func (idx sourceIndex) match(sentence string) (evidence []string, conflict bool) {
	v := statement(sentence)
	if source := idx.exact[v]; source != "" {
		return []string{source}, false
	}
	if quantity.MatchString(v) {
		if source := idx.template[quantity.ReplaceAllString(v, "#")]; source != "" {
			return []string{source}, true
		}
	}
	return nil, false
}

var (
	humanReview   = regexp.MustCompile(`(?i)医疗|治疗|临床|诊断|治愈|用药|疗效|合规|合法|投资回报|保本|\b(cure|treats?|medical|diagnosis|legal|guaranteed returns?)\b`)
	absoluteClaim = regexp.MustCompile(`(?i)保证|绝对|最强|唯一|最好|全国第一|全球第一|排名第一|无风险|零风险|百分之百|100[%％]|\b(always|never|guarantee[ds]?|risk[- ]free|best|only)\b`)
	negativeClaim = regexp.MustCompile(`(?i)(不|无法|不能|并非|没有|不作)(能|可)?(保证|承诺|绝对|唯一|最好|第一|零风险|无风险|100[%％])(100[%％]|绝对|零风险|无风险)?|\b(no|not|cannot|can't|without|does not) (a |be )?guarantee[ds]?\b`)
	timeSensitive = regexp.MustCompile(`(?i)现货|库存|折扣|售价|限时|促销|[¥$€￥]|\d+(元|折)|\b(in stock|available now|price|sale|discount)\b`)
	checkClaim    = regexp.MustCompile(`(?i)\d|数据显示|调研|研究表明|认证|实测|官方|测试表明|支持|符合|\b(certified|proven|tested|research|studies)\b`)
)

func auditContent(in skilldto.AnalysisInput) skilldto.SkillReport {
	parts := passages(auditTarget(in))
	index := indexSources(in.Sources)
	r := skilldto.SkillReport{}
	claims, linked := 0, 0
	for _, p := range parts {
		claim := p.text
		f := skilldto.SkillFinding{Title: clip(claim, 180), Line: p.line}
		switch {
		case humanReview.MatchString(claim):
			f.Kind = "review"
			f.Detail = "涉及健康、法律或投资等高风险判断。"
			f.Action = "由具有相关资质的人员核对适用条件与原始出处"
		case absoluteClaim.MatchString(negativeClaim.ReplaceAllString(claim, " ")):
			f.Kind = "absolute"
			f.Detail = "含绝对承诺或排他表述。"
			f.Action = "删除无法证明的承诺，改为有条件且可验证的描述"
		case timeSensitive.MatchString(claim):
			f.Kind = "freshness"
			f.Detail = "涉及可能变化的价格、促销或库存。"
			f.Action = "发布前核对同一市场的当前记录与有效期"
		case checkClaim.MatchString(claim):
			f.Kind = "claim"
			f.Detail = "含可核实的数字、规格或归因。"
			f.Action = "逐项核对适用对象、单位、时间与来源"
		default:
			continue
		}
		claims++
		refs, conflict := index.match(claim)
		f.Evidence = refs
		if conflict {
			f.Detail += "所给摘录有相同表述但数字不同，需核对数值与版本。"
			if f.Kind == "claim" {
				f.Kind = "conflict"
			}
		} else if len(f.Evidence) > 0 {
			linked++
			f.Detail += "摘录存在相同原句，出处真实性仍需核实。"
		} else {
			f.Detail += "所给材料中没有找到相同原句。"
		}
		if len(r.Findings) < 50 {
			r.Findings = append(r.Findings, f)
		}
	}
	r.Summary = fmt.Sprintf("检查 %d 个文本片段，标出 %d 处需核对的表述，其中 %d 处可定位至所给摘录。", len(parts), claims, linked)
	if claims == 0 {
		r.Findings = append(r.Findings, skilldto.SkillFinding{Kind: "scope", Title: "审核范围", Detail: "未命中数字、承诺、时效或高风险规则。", Action: "人工检查语境、遗漏事实与引用准确性"})
	}
	if claims > len(r.Findings) {
		r.Limitations = append(r.Limitations, "仅列出前 50 处风险位置。")
	}
	r.Limitations = append(r.Limitations, "按原文行号定位。原句匹配不验证事实真伪，未命中不等于审核通过。")
	return r
}

func writeBrief(in skilldto.AnalysisInput) skilldto.SkillReport {
	t := topics(in)[0]
	m := pageMatches(t, indexPages(in.Pages))
	title := clip(t.label, 120)
	reader := strings.TrimSpace(in.Audience)
	if reader == "" {
		reader = "首次了解该主题的读者"
	}
	format := t.intent.format
	if t.intent.name == general.name {
		format = "主题说明"
	}
	r := skilldto.SkillReport{Summary: fmt.Sprintf("面向%s，围绕“%s”组织%s。", reader, title, format)}
	if in.Market != "" {
		r.Summary += " 目标市场为" + in.Market + "。"
	}
	r.Findings = append(r.Findings, skilldto.SkillFinding{Kind: "brief", Title: title, Detail: "读者任务：" + clip(in.Query, 220) + "。意图推断为" + t.intent.name + "。", Action: t.intent.format, Evidence: metricEvidence(t)})
	if len(m.owners) > 0 {
		r.Findings = append(r.Findings, skilldto.SkillFinding{Kind: "reuse", Title: m.owners[0].Title, URL: m.owners[0].URL, Detail: "现有页面已承接同类问题，优先检查可更新段落。", Evidence: m.evidence()})
	}
	var opening, focus, next string
	switch t.intent.name {
	case "交易":
		opening = "先确认需要的规格和交付地区，再核对可选版本、实际总价与退换条件。"
		focus = "哪些条件会改变实际费用"
		next = "下单前核对版本、配送与售后"
	case "比较选型":
		opening = "先列出使用场景中不可缺少的条件，把不满足条件的选项排除，再按同一单位比较剩余选项。"
		focus = "相同条件下有哪些差异"
		next = "按使用场景与限制条件选择"
	case "故障排查":
		opening = "先记录出现问题时的环境和具体表现。每次只改变一个条件，再看同一问题是否复现。"
		focus = "如何区分症状与原因"
		next = "保留复现步骤与异常记录"
	case "使用方法":
		opening = "先明确希望得到的结果，并核对开始前需要的条件。按步骤执行，每一步都确认结果后再继续。"
		focus = "开始前需要什么"
		next = "检查最终结果与异常情况"
	default:
		opening = "先明确讨论的对象和适用范围。判断一项说法是否适用于自己，要核对资料中的对象、时间和条件是否一致。"
		focus = "哪些信息有依据"
		next = "哪些条件仍需确认"
	}
	r.Outline = []string{title, focus, next}
	if len(in.Keywords) > 1 {
		for _, sub := range topics(in)[1:] {
			if len(r.Outline) >= 6 {
				break
			}
			r.Outline = append(r.Outline[:len(r.Outline)-1], sub.label, next)
		}
	}
	if humanReview.MatchString(title + " " + in.Query + " " + in.Text) {
		r.Limitations = append(r.Limitations, "选题涉及需人工复核的高风险事项，草稿不能替代专业意见。")
	}
	var body strings.Builder
	fmt.Fprintf(&body, "%s\n\n%s\n\n%s\n", title, opening, focus)
	var facts []string
	for _, s := range in.Sources {
		parts := passages(s.Excerpt)
		if len(parts) == 0 {
			continue
		}
		part := parts[0]
		for _, p := range parts {
			if t.root != "" && strings.Contains(normalize(p.text), t.root) {
				part = p
				break
			}
		}
		if humanReview.MatchString(part.text) || absoluteClaim.MatchString(part.text) {
			continue
		}
		facts = append(facts, fmt.Sprintf("《%s》提到：“%s”", clip(s.Title, 80), clip(part.text, 190)))
		r.Findings = append(r.Findings, skilldto.SkillFinding{Kind: "source", Title: s.Title, URL: s.URL, Detail: clip(part.text, 190), Action: "核对原文、发布日期和适用市场"})
		if len(facts) == 3 {
			break
		}
	}
	if len(facts) == 0 {
		for _, p := range passages(in.Text) {
			if !humanReview.MatchString(p.text) && !absoluteClaim.MatchString(p.text) {
				facts = append(facts, "现有材料提到：“"+clip(p.text, 190)+"”。该表述仍需核对原始出处。")
				break
			}
		}
		r.Limitations = append(r.Limitations, "没有可直接引用的普通来源。初稿不补写未经证实的性能、价格或效果。")
	}
	if len(facts) == 0 {
		facts = append(facts, "目前没有足够的原始材料支持具体结论。请先确认所讨论的对象，并查阅与之对应的正式说明。")
	}
	body.WriteString(strings.Join(facts, "\n\n"))
	for _, sub := range r.Outline[2 : len(r.Outline)-1] {
		fmt.Fprintf(&body, "\n\n%s\n%s", sub, readerQuestion(intentOf(sub)))
	}
	fmt.Fprintf(&body, "\n\n%s\n如果材料中的条件和你的实际情况不同，先确认这些差异会怎样影响结论，再作决定。", next)
	r.Draft = body.String()
	r.Limitations = append(r.Limitations, "这是基于所给材料的工作初稿，尚未独立审核或发布。")
	return r
}

func readerQuestion(i intent) string {
	switch i.name {
	case "故障排查":
		return "能否稳定复现？记录触发前的操作、环境变化与出现频率。"
	case "交易":
		return "报价对应哪个版本？核对清单里包含的配件、服务与运费。"
	case "比较选型":
		return "对比双方的测试条件是否一致？不要把不同条件下的数字直接排序。"
	case "使用方法":
		return "先查明所需工具和前置条件，再逐步核对结果。"
	default:
		return "优先查看原始说明里对这个问题的定义和适用范围。"
	}
}
