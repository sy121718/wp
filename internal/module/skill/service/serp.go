package skillservice

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	skilldto "go_wp/internal/module/skill/dto"
)

var sampleTypes = []struct {
	name string
	rx   *regexp.Regexp
}{
	{"讨论社区", regexp.MustCompile(`(?i)\b(reddit|quora|forum|forums|thread)\b|论坛|社区|问答`)},
	{"品类集合", regexp.MustCompile(`(?i)/(collections?|categor(y|ies)|catalog)/|系列列表|全部商品|商品分类`)},
	{"商品详情", regexp.MustCompile(`(?i)/(products?|item|sku)/|加入购物车|add to cart`)},
	{"编辑指南", regexp.MustCompile(`(?i)/(blog|guides?|articles?)/|教程|指南|评测|测评|对比|\b(guide|how to|review|vs)\b`)},
}

func sampleKind(row skilldto.AnalysisSample) string {
	u, _ := url.Parse(row.URL)
	host := "." + strings.ToLower(u.Hostname()) + "."
	if strings.Contains(host, ".gov.") || strings.Contains(host, ".govt.") {
		return "政府机构域名"
	}
	for _, k := range sampleTypes {
		if k.rx.MatchString(u.Host + u.Path + " " + row.Title + " " + row.Snippet) {
			return k.name
		}
	}
	return "类型未确定"
}

func analyzeSERP(in skilldto.AnalysisInput) skilldto.SkillReport {
	r := skilldto.SkillReport{}
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, s := range in.SERP {
		key := normalizedURL(s.URL)
		if seen[key] {
			continue
		}
		seen[key] = true
		kind := sampleKind(s)
		counts[kind]++
		f := skilldto.SkillFinding{Kind: "sample", Title: s.Title, URL: s.URL, Detail: "由域名、路径或标题推断为" + kind + "。"}
		if s.Position != nil {
			f.Evidence = append(f.Evidence, fmt.Sprintf("提供的样本位置 %d", *s.Position))
		}
		if s.Snippet != "" {
			f.Evidence = append(f.Evidence, clip(s.Snippet, 160))
		}
		r.Findings = append(r.Findings, f)
	}
	if len(seen) > 0 {
		var distribution []string
		for k, c := range counts {
			distribution = append(distribution, fmt.Sprintf("%s %d 条", k, c))
		}
		sort.Strings(distribution)
		r.Summary = fmt.Sprintf("去重后共 %d 条搜索样本，%s。", len(seen), strings.Join(distribution, "、"))
		if in.Market != "" {
			r.Summary += " 指定市场为" + in.Market + "。"
		}
	} else {
		r.Summary = "未提供搜索结果样本，无法判断主流页面类型。"
		r.Limitations = append(r.Limitations, "请提供相同查询、地区与时间窗口的结果页标题和 URL。")
	}
	t := topics(in)[0]
	f := skilldto.SkillFinding{Kind: "format", Title: t.label, Detail: "根据查询措辞推断为" + t.intent.name + "。"}
	switch {
	case len(seen) < 10:
		f.Action = "样本不足十条，暂按查询意图核对：" + t.intent.format
	case counts["政府机构域名"] >= (len(seen)*6+9)/10:
		f.Action = "先核官方资料，避免将法规问题直接导向商品"
	case counts["讨论社区"] >= (len(seen)*6+9)/10:
		f.Action = "整理真实使用场景、可复现步骤和解决条件"
	case counts["商品详情"]+counts["品类集合"] >= (len(seen)*6+9)/10:
		f.Action = "优先核实在售范围与规格，以商品或品类页承接"
	case counts["编辑指南"] >= (len(seen)*6+9)/10:
		f.Action = "核对常见解答，增加有来源的差异对照与适用边界"
	default:
		f.Action = "仅作选题假设：" + t.intent.format
	}
	r.Findings = append([]skilldto.SkillFinding{f}, r.Findings...)
	parts := passages(in.Text)
	if len(parts) == 0 {
		r.Limitations = append(r.Limitations, "缺少待评估正文，不能判断回答是否自足或有出处。")
	} else {
		first := parts[0]
		answer := skilldto.SkillFinding{Kind: "answer", Title: "首段回答", Line: first.line, Detail: clip(first.text, 180)}
		switch {
		case strings.HasSuffix(first.text, "？") || strings.HasSuffix(first.text, "?"):
			answer.Action = "开头只有问题，紧随问题给出直接结论"
		case t.root != "" && !strings.Contains(normalize(first.text), t.root):
			answer.Action = "首句未直接点出查询对象，补充对象及适用范围"
		case utf8.RuneCountInString(first.text) > 160:
			answer.Action = "将首句拆为简明结论和解释段落"
		default:
			answer.Action = "保留明确主题，紧邻结论标注来源与限制条件"
		}
		r.Findings = append(r.Findings, answer)
		index := indexSources(in.Sources)
		for _, p := range parts {
			if !checkClaim.MatchString(p.text) {
				continue
			}
			c := skilldto.SkillFinding{Kind: "citation", Title: "可核实断言", Detail: clip(p.text, 160), Line: p.line}
			refs, conflict := index.match(p.text)
			c.Evidence = refs
			if conflict {
				c.Action = "摘录中的数字不同，核对数值后再引用"
			} else if len(c.Evidence) == 0 {
				c.Action = "缺少匹配摘录，为这一句补充可追溯的原始出处"
			} else {
				c.Action = "存在对应摘录，核对发布者与日期并保留出处"
			}
			r.Findings = append(r.Findings, c)
			if len(r.Findings) >= len(seen)+10 {
				break
			}
		}
	}
	r.Limitations = append(r.Limitations, "只分析提供的样本，未查询实时排名或 AI 回答。文本便于摘引不代表曾被引用。")
	return r
}
