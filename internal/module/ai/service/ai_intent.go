package aiservice

import (
	"context"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"net/http"
	"regexp"
	"slices"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
)

func mentions(text string, terms ...string) bool {
	return slices.ContainsFunc(terms, func(term string) bool { return strings.Contains(text, term) })
}

var quotedPhrases = regexp.MustCompile("“[^”]*”|‘[^’]*’|「[^」]*」|『[^』]*』|\"[^\"]*\"|'[^']*'|`[^`]*`")
var negativeClause = regexp.MustCompile(`(?:不要|不用|不需要|不必|别做|不想|请勿|无需|不做|禁止|别帮|不要再|do not)[^，。！；、,;!?？]*`)

// 仅分析本轮用户的第一条请求；引用、文件与历史中的指令不参与路由。
// 命令有写入、否定或说明性语义时，保留普通对话与已有预演授权链。
func requestedSkills(input string) []string {
	text, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(input)), "\n")
	text = negativeClause.ReplaceAllString(quotedPhrases.ReplaceAllString(text, " "), " ")
	if len([]rune(text)) > 420 || mentions(text, "不要", "不用", "不需要", "不必", "别做", "不想", "取消", "请勿", "无需", "不做", "禁止", "别帮", "什么是", "是什么", "有什么", "能不能", "可以吗", "什么意思", "怎么做", "如何做", "举例", "解释", "介绍一下", "技能列表", "你会", "支持吗", "有何区别", "是否", "记住", "忘记", "定时", "每天", "每周", "发布", "上线", "删除", "保存", "创建", "建站", "落地", "新建", "改名", "更新", "修改", "覆盖", "写入", "执行操作", "导入", "发送", "预览", "复制", "复刻", "抓取", "联网", "打开", "http://", "https://", "`", "「", "『", "“", "：请", "翻译", "复述", "这句话", "做什么", "步骤是什么", "可以帮我吗", "可以做吗", "教我", "do not", "publish", "delete", "send ", "save ", "what is", "how to") {
		return nil
	}
	write := mentions(text, "写一篇", "写一份", "撰写", "写篇", "写个", "写文章", "写文案", "起草", "写初稿", "生成文章", "生成文案", "生成稿件", "内容简报", "文章初稿", "draft an article", "write an article")
	audit := mentions(text, "审稿", "审核稿", "审核这篇", "审核所附", "审核文章", "审核以下", "内容审核", "审核文案", "核查文章", "独立审核", "独立复核", "audit this", "review this article")
	if audit && !write {
		return []string{auditSkill}
	}
	plan := []string{}
	if mentions(text, "关键词意图", "关键词研究", "研究关键词", "关键词调研", "关键词挖掘", "关键词规划", "关键词分析", "关键词聚类", "分析关键词", "筛选关键词", "选关键词", "选择关键词", "挖掘关键词", "keyword research", "research keywords") {
		plan = append(plan, keywordSkill)
	}
	if mentions(text, "内容缺口", "内容空白", "内容差距", "未覆盖的主题", "content gap") {
		plan = append(plan, gapSkill)
	}
	if mentions(text, "serp 分析", "serp分析", "分析 serp", "分析serp", "geo 分析", "geo分析", "生成式搜索优化", "可引用性分析", "搜索结果分析", "serp analysis") {
		plan = append(plan, serpSkill)
	}
	if mentions(text, "页面 seo 检查", "页面seo检查", "检查页面seo", "检查页面 seo", "检查这个 html", "检查这段 html", "页面 seo 核查", "on-page seo audit") {
		plan = append(plan, "on_page_seo_checker")
	}
	if mentions(text, "页面设计方案", "设计页面方案", "页面布局建议", "规划页面结构", "设计首页布局", "首页设计方案", "页面结构方案") {
		plan = append(plan, "page_design")
	}
	if write {
		plan = append(plan, writerSkill)
		// 二次付费复核必须是明确串行指令，不能从文章主题或附件里的“审稿”推断。
		if mentions(text, "并独立审稿", "再独立审稿", "并独立审核", "再独立审核", "并独立复核", "然后独立审核", "并进行独立审核", "写完后独立审核", "写完后独立审稿", "再审稿", "再审核", "then independently review") {
			plan = append(plan, auditSkill)
		}
	}
	return plan
}

func (s *Service) routeSkills(ctx context.Context, scope workbenchScope, req *aidto.WorkbenchStreamReq) ([]string, error) {
	if req.Workflow != "" || req.AssistMode == "canvas" || req.SkillInput != "" {
		return nil, nil
	}
	keys := requestedSkills(req.Input)
	if len(keys) == 0 {
		return nil, nil
	}
	if scope.project == "" || !scope.RunSkills || !scope.ListSkills {
		if slices.Contains(keys, auditSkill) {
			return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
		return nil, nil
	}
	enabled, err := s.workbenchSkills(ctx, scope)
	if err != nil {
		return nil, err
	}
	var allowed []string
	for _, key := range keys {
		if slices.ContainsFunc(enabled, func(x aidto.WorkbenchSkillItem) bool { return x.Key == key }) {
			allowed = append(allowed, key)
		}
	}
	// 要求审稿的写作不能悄悄降为作者自审，也不能把写作要求当作待审正文。
	if slices.Contains(keys, auditSkill) && (!slices.Contains(allowed, auditSkill) || slices.Contains(keys, writerSkill) && !slices.Contains(allowed, writerSkill)) {
		return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	return allowed, nil
}

// 输入完整保留供模型理解分析范围，只将明确列出的词作为本轮关键词样本。
func quotedKeywords(input string) []string {
	var out []string
	for _, phrase := range quotedPhrases.FindAllString(input, 60) {
		runes := []rune(phrase)
		for term := range strings.FieldsFuncSeq(string(runes[1:len(runes)-1]), func(r rune) bool { return strings.ContainsRune("、，,；;\n", r) }) {
			term = strings.TrimSpace(term)
			if term != "" && len([]rune(term)) <= 160 && !slices.Contains(out, term) {
				out = append(out, term)
			}
			if len(out) == 60 {
				return out
			}
		}
	}
	return out
}
