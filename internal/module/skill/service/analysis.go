package skillservice

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"unicode/utf8"

	skilldto "go_wp/internal/module/skill/dto"
	skillenums "go_wp/internal/module/skill/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/safepath"
)

type analysisSkill struct {
	key, version, name, description string
	analyze                         func(skilldto.AnalysisInput) skilldto.SkillReport
}

var analyses = []analysisSkill{
	{"page_design", "2.1.0", "行业页面设计", "从行业任务和可用素材规划页面结构与组件，给出差异化、滚动动效和操作评审步骤。", designPage},
	{"on_page_seo_checker", "2.0.0", "页面 SEO 规则检查", "离线检查所给 HTML 的索引、元数据、标题与图片，缺少 HTML 时仅提供检查清单。", checkPage},
	{"seo_keyword_research", "2.0.0", "关键词与意图研究", "对提供的关键词做意图归类、同义合并、需求证据与承接页匹配。", researchKeywords},
	{"seo_content_gap", "2.0.0", "内容缺口分析", "对照站内页面标题和覆盖内容，区分补充、合并、待核实的新选题。", analyzeGaps},
	{"content_brief_writer", "2.0.0", "内容简报与起草", "根据读者、意图与现有摘录组织内容简报、提纲和初稿。", writeBrief},
	{"content_auditor", "2.0.0", "独立只读内容审核", "逐句定位来源缺口、绝对承诺、时效性与需人工复核的断言。", auditContent},
	{"seo_serp_geo_analyzer", "2.0.0", "SERP 与可引用性分析", "根据提供的搜索样本分析页面类型和内容差异，核对正文是否便于引用。", analyzeSERP},
}

func lookupAnalysis(key string) *analysisSkill {
	for i := range analyses {
		if analyses[i].key == key {
			return &analyses[i]
		}
	}
	return nil
}

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func analysisURL(raw string, absolute bool) (*url.URL, bool) {
	if !bounded(raw, 512, true) || strings.ContainsAny(raw, " \\") || safepath.HasControlRune(raw) {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || safepath.HasControlRune(u.Path) || strings.Contains(u.Path, "\\") {
		return nil, false
	}
	if u.IsAbs() {
		return u, (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
	}
	return u, !absolute && u.Host == "" && safepath.IsSameOriginPath(u.Path)
}

func bounded(s string, max int, required bool) bool {
	return (!required || strings.TrimSpace(s) != "") && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, '\x00')
}

// 只解码白名单字段，不读取文件、网络或其他工程。没有明确来源的数字不参与优先级计算。
func parseAnalysis(raw string) (skilldto.AnalysisInput, error) {
	var in skilldto.AnalysisInput
	bad := skillenums.Err(skillenums.ErrSkillParams)
	if !utf8.ValidString(raw) || !bounded(raw, 32000, true) {
		return in, bad
	}
	raw = strings.TrimSpace(raw)
	switch raw[0] {
	case '{':
		if !json.Valid([]byte(raw)) || json.Unmarshal([]byte(raw), &in, json.RejectUnknownMembers(true)) != nil {
			return in, bad
		}
	case '"':
		if json.Unmarshal([]byte(raw), &in.Query) != nil {
			return in, bad
		}
	case '[':
		return in, bad
	default:
		if raw == "null" || raw == "false" || raw == "true" {
			return in, bad
		}
		in.Query = raw
	}
	if !bounded(in.Query, 12000, true) || !bounded(in.Text, 12000, false) || !bounded(in.Audience, 120, false) || !bounded(in.Market, 120, false) ||
		len(in.Keywords) > 60 || len(in.Pages) > 40 || len(in.Sources) > 20 || len(in.SERP) > 20 || len(in.Metrics) > 60 || in.Limit < 0 || in.Limit > 50 {
		return in, bad
	}
	for _, k := range in.Keywords {
		if !bounded(k, 160, true) {
			return in, bad
		}
	}
	var host string
	for _, p := range in.Pages {
		u, ok := analysisURL(p.URL, false)
		if !ok || !bounded(p.Title, 200, true) || !bounded(p.Coverage, 1600, false) {
			return in, bad
		}
		if u.Host != "" {
			if host != "" && !strings.EqualFold(host, u.Host) {
				return in, bad
			}
			host = u.Host
		}
	}
	for _, s := range in.Sources {
		if !bounded(s.Title, 200, true) || !bounded(s.Excerpt, 1600, true) {
			return in, bad
		}
		if s.URL != "" {
			if _, ok := analysisURL(s.URL, false); !ok {
				return in, bad
			}
		}
	}
	for _, s := range in.SERP {
		if _, ok := analysisURL(s.URL, true); !ok || !bounded(s.Title, 200, true) || !bounded(s.Snippet, 1600, false) || s.Position != nil && (*s.Position < 1 || *s.Position > 100) {
			return in, bad
		}
	}
	for _, m := range in.Metrics {
		if !bounded(m.Source, 120, true) || !bounded(m.Keyword, 160, true) ||
			(m.Volume == nil && m.Difficulty == nil && m.Impressions == nil && m.Clicks == nil) ||
			m.Difficulty != nil && (*m.Difficulty < 0 || *m.Difficulty > 100) ||
			m.Volume != nil && *m.Volume < 0 || m.Clicks != nil && *m.Clicks < 0 || m.Impressions != nil && *m.Impressions < 0 ||
			m.Clicks != nil && m.Impressions != nil && *m.Clicks > *m.Impressions {
			return in, bad
		}
	}
	return in, nil
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func (a analysisSkill) run(in skilldto.AnalysisInput) *skilldto.SkillReport {
	report := a.analyze(in)
	report.Kind = a.key
	if in.Limit > 0 && len(report.Findings) > in.Limit {
		report.Findings = report.Findings[:in.Limit]
		report.Limitations = append(report.Limitations, "仅展示按请求条数截取的分析明细。")
	}
	return &report
}
