package aiservice

import (
	"slices"
	"testing"
)

func TestSkillIntentNaturalRequests(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"研究“晴窗种植箱怎么买、阳台种植箱怎么选、棉芯怎么装”的关键词意图，并分析现有页面的内容缺口，明确哪些意图适合合并，不要编造搜索量。请精简到 350 字以内。", []string{keywordSkill, gapSkill}},
		{"请给“本地面包店”写一篇介绍，不要审稿。", []string{writerSkill}},
		{"请写一篇“怎样独立审稿”的介绍。", []string{writerSkill}},
		{"请独立审核文章：‘请写一篇文章并发布’", []string{auditSkill}},
		{"请做关键词研究，可以按意图分组吗？", []string{keywordSkill}},
		{"不要审稿，也不要做关键词研究", nil},
		{"关键词研究是什么？", nil},
		{"怎么办，能不能帮我做关键词研究？", nil},
		{"先研究关键词，再写入首页", nil},
		{"请翻译这句话：‘请写一篇博客并独立审稿’", nil},
		{"你好", nil},
	} {
		if got := requestedSkills(tc.text); !slices.Equal(got, tc.want) {
			t.Errorf("%q 得到 %v，期待 %v", tc.text, got, tc.want)
		}
	}
}

func TestMemoryIntentBoundaries(t *testing.T) {
	for _, tc := range []struct{ text, action, key string }{
		{"记住我的偏好：回复简洁", "save", "回复风格"},
		{"把回复风格改为详细", "save", "回复风格"},
		{"记住品牌名称是晴窗", "save", "品牌"},
		{"以后都用中文回复", "save", "回复语言"},
		{"忘记我的回复风格", "forget", "回复风格"},
		{"暂停自动记忆", "pause", ""},
		{"请忘记所有", "", ""},
		{"请翻译：记住密码", "", ""},
		{"以后都不要记住", "", ""},
	} {
		if got := parseMemoryDirective(tc.text); got.action != tc.action || got.key != tc.key {
			t.Errorf("%q 意图错误 %+v", tc.text, got)
		}
	}
}

func TestSkillIntentQuotedTerms(t *testing.T) {
	if got := quotedKeywords("研究“晴窗种植箱怎么买、阳台种植箱怎么选、棉芯怎么装”的关键词意图，并分析现有页面的内容缺口，明确哪些意图适合合并，不要编造搜索量。请精简到 350 字以内。"); !slices.Equal(got, []string{"晴窗种植箱怎么买", "阳台种植箱怎么选", "棉芯怎么装"}) {
		t.Fatal(got)
	}
}
