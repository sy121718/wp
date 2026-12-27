package skillservice

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"

	skilldto "go_wp/internal/module/skill/dto"
	skillmodel "go_wp/internal/module/skill/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/skillrepo"
)

// 只扩展查询词，不硬编码检索结论。实际风格、时长和色值必须来自当前启用版本。
var repositoryTerms = []struct{ zh, en string }{
	{"悬浮", "hover"},
	{"放大", "scale"},
	{"卡片", "card"},
	{"光影", "glow ambient"},
	{"发光", "glow"},
	{"滚动叙事", "storytelling scrollytelling"},
	{"缩放", "scale"},
	{"键盘", "keyboard"},
	{"设计", "design"},
	{"界面", "ui interface"},
	{"网页", "web website"},
	{"首页", "landing hero"},
	{"落地页", "landing"},
	{"极简", "minimalism minimal"},
	{"简约", "minimal"},
	{"科技", "tech digital"},
	{"深色", "dark"},
	{"暗色", "dark"},
	{"暗黑", "dark"},
	{"浅色", "light"},
	{"高端", "premium luxury"},
	{"奢华", "luxury"},
	{"高级", "premium"},
	{"渐变", "gradient"},
	{"玻璃", "glassmorphism glass"},
	{"霓虹", "neon"},
	{"金属", "metallic"},
	{"清新", "fresh"},
	{"自然", "natural organic"},
	{"风格", "style"},
	{"色彩", "color palette"},
	{"配色", "palette color"},
	{"字体", "font typography"},
	{"排版", "typography"},
	{"图表", "charts"},
	{"动效", "motion animation"},
	{"动画", "motion animation"},
	{"微交互", "micro-interaction hover"},
	{"按钮", "button"},
	{"悬停", "hover"},
	{"滚动", "scroll"},
	{"视差", "parallax"},
	{"入场", "entrance reveal"},
	{"轮播", "carousel"},
	{"缓动", "easing"},
	{"移动", "mobile"},
	{"无障碍", "accessibility"},
	{"减弱", "reduced"},
	{"金融", "fintech finance"},
	{"咖啡", "coffee cafe"},
	{"婚礼", "wedding"},
	{"电商", "ecommerce e-commerce shop"},
	{"商城", "ecommerce shop"},
	{"教育", "education learning"},
	{"医疗", "medical healthcare"},
	{"医院", "hospital medical"},
	{"美妆", "beauty cosmetics"},
	{"护肤", "skincare beauty"},
	{"酒店", "hotel resort"},
	{"餐饮", "restaurant food"},
	{"餐厅", "restaurant"},
	{"健身", "fitness gym"},
	{"游戏", "gaming"},
	{"摄影", "photography"},
	{"服装", "fashion clothing"},
	{"服饰", "fashion"},
	{"产品", "product"},
	{"企业", "enterprise corporate"},
	{"数据", "data"},
	{"仪表盘", "dashboard"},
	{"后台", "dashboard admin"},
	{"汽车", "automotive car"},
	{"运动", "sports"},
	{"数码", "electronics tech"},
	{"电子烟", "vape vaping"},
	{"园艺", "garden gardening"},
	{"建筑", "architecture"},
	{"家居", "furniture home"},
	{"宠物", "pets pet"},
}

func repositoryQuery(input string) []string {
	q := strings.ToLower(input)
	tokens := strings.FieldsFunc(q, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) && c != '-' })
	for _, item := range repositoryTerms {
		if strings.Contains(q, item.zh) {
			tokens = append(tokens, strings.Fields(item.en)...)
		}
	}
	var out []string
	seen := map[string]bool{"the": true, "and": true, "for": true, "with": true, "please": true, "on": true, "in": true, "is": true, "an": true, "to": true, "of": true, "or": true, "at": true, "by": true, "as": true}
	for _, token := range tokens {
		if len(token) < 2 || len(token) > 120 || seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, token)
		if len(out) == 36 {
			break
		}
	}
	return out
}

func repositoryFinding(r skillrepo.Record) skilldto.SkillFinding {
	title, _, _ := strings.Cut(r.Text, " · ")
	return skilldto.SkillFinding{Kind: "repository", Title: fmt.Sprintf("%.100s", title), Detail: r.Text, Evidence: []string{fmt.Sprintf("%s#%d", r.File, r.Line)}}
}

func repositoryMatches(records []skillrepo.Record, input string, limit int) []skilldto.SkillFinding {
	tokens := repositoryQuery(input)
	type match struct {
		row   skillrepo.Record
		score int
	}
	var matches []match
	for _, row := range records {
		file := strings.ToLower(path.Base(row.File))
		text := strings.ToLower(row.Text)
		primary, rest, _ := strings.Cut(text, " · ")
		_, value, _ := strings.Cut(primary, "=")
		if value == "" {
			value = primary
		}
		score := 0
		_, keywords, _ := strings.Cut(rest, "keywords=")
		keywords, _, _ = strings.Cut(keywords, " · ")
		for _, token := range tokens {
			switch {
			case value == token:
				score += 30
			case strings.Contains(value, token):
				score += 10
			case strings.Contains(keywords, token):
				score += 8
			case strings.Contains(rest, token):
				score += 3
			case strings.Contains(file, token):
				score += 1
			}
			if (file == "motion.csv" && (token == "motion" || token == "hover" || token == "animation")) || (file == "colors.csv" && token == "palette") || (file == "styles.csv" && token == "style") || (file == "typography.csv" && token == "typography") {
				score += 10
			}
		}
		if file == "motion.csv" && score > 0 {
			// 优先命中具体触发场景，避免只按通用词召回简单悬停或淡入。
			for _, term := range []string{"hover", "scroll", "glow", "parallax", "storytelling", "scale", "carousel", "reveal"} {
				if slices.Contains(tokens, term) && (strings.Contains(value, term) || strings.Contains(keywords, term)) {
					score += 14
					if term == "glow" || term == "storytelling" {
						score += 18
					}
				}
			}
		}
		if score > 0 {
			matches = append(matches, match{row, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	result := []skilldto.SkillFinding{}
	// 多种动效共存时先为不同交互各保留一条，再按文件分散其余证据。
	motion := slices.ContainsFunc(tokens, func(token string) bool {
		return slices.Contains([]string{"motion", "animation", "hover", "scroll", "glow", "parallax", "storytelling", "scale", "carousel", "reveal"}, token)
	})
	picked := make(map[int]bool)
	sections := map[string]bool{}
	if motion {
		for i, m := range matches {
			if path.Base(m.row.File) != "motion.csv" {
				continue
			}
			category, _, _ := strings.Cut(m.row.Text, " · ")
			if sections[category] {
				continue
			}
			sections[category] = true
			picked[i] = true
			result = append(result, repositoryFinding(m.row))
			if len(result) >= min(3, limit) {
				break
			}
		}
	}
	for pass := 0; pass < limit && len(result) < limit; pass++ {
		seen := map[string]bool{}
		for i, m := range matches {
			if picked[i] || seen[m.row.File] || pass == 0 && motion && path.Base(m.row.File) == "motion.csv" {
				continue
			}
			seen[m.row.File] = true
			picked[i] = true
			result = append(result, repositoryFinding(m.row))
			if len(result) == limit {
				break
			}
		}
	}
	return result
}

func repositoryReport(row *skillmodel.RepositoryVersion, input skilldto.AnalysisInput) (*skilldto.SkillReport, error) {
	var records []skillrepo.Record
	if err := json.Unmarshal(row.Records, &records); err != nil {
		return nil, err
	}
	limit := input.Limit
	if limit < 1 || limit > 8 {
		limit = 6
	}
	hits := repositoryMatches(records, strings.Join([]string{input.Query, input.Audience, input.Market, strings.Join(input.Keywords, " ")}, " "), limit)
	source := "GitHub"
	if row.Offline {
		source = "上传 ZIP，来源未核验"
	}
	r := &skilldto.SkillReport{Kind: row.SkillKey, Summary: fmt.Sprintf("%s · %s · %s · SHA-256 %s · %d 条相关资料", source, row.Repository, row.Entry, row.ContentHash, len(hits)), Findings: hits}
	if len(hits) == 0 {
		r.Limitations = []string{"未找到相关资料，请改用更具体的行业、界面、风格或交互关键词。"}
	}
	return r, nil
}
