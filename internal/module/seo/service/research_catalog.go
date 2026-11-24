package seoservice

import seodto "go_wp/internal/module/seo/dto"

const (
	researchActionKeywordMetrics = "keyword_metrics"
	researchActionRankedKeywords = "ranked_keywords"
	researchActionSerp           = "serp"
	researchActionCompetitors    = "competitors"
	researchActionKeywordIdeas   = "keyword_ideas"
)

var researchCatalog = []seodto.ResearchActionCard{
	{
		ID: researchActionKeywordMetrics, TitleKey: "kwActionMetrics", TitleFallback: "关键词指标",
		DescKey: "kwMetricsDesc", DescFallback: "查询关键词的搜索量、CPC、竞争度与难度。",
		NeedsKeywords: true,
	},
	{
		ID: researchActionRankedKeywords, TitleKey: "kwActionRanked", TitleFallback: "排名关键词",
		DescKey: "kwRankedDesc", DescFallback: "查询目标站点或页面当前有排名的关键词。",
		NeedsTarget: true,
	},
	{
		ID: researchActionSerp, TitleKey: "kwActionSerp", TitleFallback: "SERP 结果",
		DescKey: "kwSerpDesc", DescFallback: "读取关键词的 Google 自然结果排名。",
		NeedsKeywords: true, NeedsDevice: true,
	},
	{
		ID: researchActionCompetitors, TitleKey: "kwActionComp", TitleFallback: "竞品域名",
		DescKey: "kwCompDesc", DescFallback: "查找与目标域名共享关键词的竞品。",
		NeedsTarget: true,
	},
	{
		ID: researchActionKeywordIdeas, TitleKey: "kwActionIdeas", TitleFallback: "关键词建议",
		DescKey: "kwIdeasDesc", DescFallback: "围绕种子词扩展关键词建议。",
		NeedsKeywords: true,
	},
}

func researchCardOf(action string) (seodto.ResearchActionCard, bool) {
	for _, card := range researchCatalog {
		if card.ID == action {
			return card, true
		}
	}
	return seodto.ResearchActionCard{}, false
}
