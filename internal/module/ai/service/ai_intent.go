package aiservice

import (
	"context"
	"go_wp/pkg/enums"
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

// 路由仅分析本轮用户请求的首行，不采纳引文、附件、历史与否定从句。
func intentLine(input string) string {
	text, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(input)), "\n")
	text = negativeClause.ReplaceAllString(quotedPhrases.ReplaceAllString(text, " "), " ")
	return negativeRepositoryClause.ReplaceAllString(text, " ")
}

// 命令有写入、否定或说明性语义时，保留普通对话与已有预演授权链。
func requestedSkills(input string) []string {
	text := intentLine(input)
	if idx := roleMaterial.FindStringIndex(text); idx != nil {
		text = text[:idx[0]]
	}
	if len([]rune(text)) > 420 || mentions(text, "不要", "不用", "不需要", "不必", "别做", "不想", "取消", "请勿", "无需", "不做", "禁止", "别帮", "什么是", "是什么", "有什么", "能不能", "可以吗", "什么意思", "怎么做", "如何做", "举例", "解释", "介绍一下", "技能列表", "你会", "支持吗", "有何区别", "是否", "记住", "忘记", "定时", "每天", "每周", "发布", "上线", "删除", "保存", "创建", "建站", "落地", "新建", "改名", "更新", "修改", "覆盖", "写入", "退款", "发给客户", "执行操作", "导入", "发送", "预览", "复制", "复刻", "抓取", "联网", "打开", "http://", "https://", "`", "「", "『", "“", "：请", "翻译", "复述", "这句话", "做什么", "步骤是什么", "可以帮我吗", "可以做吗", "教我", "do not", "publish", "delete", "send ", "save ", "what is", "how to") {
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

// 只读资料建议允许点名工程技能。新建、写入或导入意图保留原来的权限和确认流程。
func repositoryRequest(input string) string {
	text, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(input)), "\n")
	if len([]rune(text)) > 420 || quotedPhrases.MatchString(text) || negativeClause.MatchString(text) ||
		!mentions(text, "用", "调用", "参考", "根据", "use ", "using ") ||
		!mentions(text, "建议", "推荐", "方案", "查找", "检索", "查一下", "recommend", "suggest", "search ") ||
		mentions(text, "不", "别", "取消", "安装", "导入", "写入", "新建", "创建", "发布", "保存", "改版", "编辑", "删除", "复刻", "提交", "定时", "执行", "http", "publish", "don't", "install", "import", "save ", "create ", "delete ", "update ") {
		return ""
	}
	return normalizedRepositoryName(text)
}

func normalizedRepositoryName(name string) string {
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(name))
}

// 仓库主题只从固定词表识别，不拿第三方名称、描述或引用的检索样本猜工具。
var repositoryTopicAliases = map[string]string{
	"关键词研究":            "seo-keyword-research",
	"keyword research": "seo-keyword-research",
	"关键词排名":            "seo-rankings",
	"排名监测":             "seo-ranking-watchlist",
	"技术 seo 审计":        "seo-technical-page-audit",
	"页面元数据":            "seo-page-metadata",
	"竞品差距分析":           "seo-competitor-gap-analysis",
	"定价策略":             "pricing-strategy",
}

// 仅剔除独立禁止外部接口的从句，保留对仓库和其他目标的否定。
var noExternalAPI = regexp.MustCompile(`(?:^|[，。！；、,;!?？])\s*(?:请)?不(?:调用|使用)\s*外部\s*api\s*(?:[，。！；、,;!?？]|$)`)
var negativeRepositoryClause = regexp.MustCompile(`(?:不调用|不使用|不参考|别用)[^，。！；、,;!?？]*(?:工程仓库|仓库技能|仓库资料)[^，。！；、,;!?？]*`)
var repositoryMarker = regexp.MustCompile(`工程仓库|仓库技能|仓库资料`)
var repositoryLabel = regexp.MustCompile(`(?:工程仓库|仓库技能|仓库资料|主题为|主题是|主题|名为|名称为|技能名)(?:中|里)?(?:的)?[ ：:]*$`)

func explicitRepositoryTopic(input string) (string, bool) {
	first, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(input)), "\n")
	if len([]rune(first)) > 420 {
		return "", false
	}
	text := noExternalAPI.ReplaceAllString(quotedPhrases.ReplaceAllString(first, " "), " ")
	text = negativeClause.ReplaceAllString(text, " ")
	if !repositoryMarker.MatchString(text) || !mentions(text, "调用", "用", "查找", "检索", "参考", "根据", "查询", "分析", "搜索", "推荐", "use ") ||
		mentions(text, "不要", "不用", "别用", "不调用", "不使用", "不参考", "取消", "安装", "导入", "写入", "新建", "创建", "发布", "保存", "编辑", "删除", "提交", "定时", "翻译", "解释", "什么是", "如何", "http", "don't", "install", "import") {
		return "", false
	}
	// 紧跟标签的引号可用于点名，正文里引用的搜索词不参与路由。
	var b strings.Builder
	pos := 0
	for _, loc := range quotedPhrases.FindAllStringIndex(first, -1) {
		b.WriteString(first[pos:loc[0]])
		if repositoryLabel.MatchString(first[:loc[0]]) {
			word := []rune(first[loc[0]:loc[1]])
			name := string(word[1 : len(word)-1])
			if repositoryTopics[name] != "" || repositoryTopicAliases[name] != "" {
				b.WriteString(name)
			}
		}
		b.WriteByte(' ')
		pos = loc[1]
	}
	b.WriteString(first[pos:])
	text = negativeClause.ReplaceAllString(b.String(), " ")
	match := ""
	selectTopic := func(term, slug string) bool {
		before, after, ok := strings.Cut(text, term)
		if !ok {
			return true
		}
		if term == slug {
			const token = "abcdefghijklmnopqrstuvwxyz0123456789_-."
			if len(before) > 0 && strings.Contains(token, before[len(before)-1:]) || len(after) > 0 && strings.Contains(token, after[:1]) {
				return true
			}
		} else if !repositoryLabel.MatchString(before) || after != "" && !strings.HasPrefix(after, "的") && strings.IndexAny(after, " ，。；、,;?!？！") != 0 {
			return true
		}
		if match != "" && match != slug {
			return false
		}
		match = slug
		return true
	}
	for slug, topic := range repositoryTopics {
		if !selectTopic(slug, slug) || !selectTopic(strings.ToLower(topic), slug) {
			return "", true
		}
	}
	for name, slug := range repositoryTopicAliases {
		if !selectTopic(name, slug) {
			return "", true
		}
	}
	// 未识别的仓库名称仍按已启用的工程技能名称匹配。
	return match, match != ""
}

func (s *Service) routeSkills(ctx context.Context, scope workbenchScope, req *aidto.WorkbenchStreamReq) ([]string, error) {
	if req.Workflow != "" || req.AssistMode == "canvas" || req.SkillInput != "" {
		return nil, nil
	}
	topic, explicit := explicitRepositoryTopic(req.Input)
	keys := requestedSkills(req.Input)
	if req.AssistMode == "smart" && smartReviewRequest(roleSubject(req.Input), keys) {
		return nil, nil
	}
	named := repositoryRequest(req.Input)
	if !explicit && len(keys) == 0 && named == "" {
		return nil, nil
	}
	if scope.project == "" || !scope.RunSkills || !scope.ListSkills {
		if explicit || slices.Contains(keys, auditSkill) {
			return nil, enums.AuthError(enums.ErrPermissionDenied)
		}
		return nil, nil
	}
	enabled, err := s.workbenchSkills(ctx, scope)
	if err != nil {
		return nil, err
	}
	var allowed []string
	if explicit {
		for _, item := range enabled {
			if topic != "" && item.Name == topic && repositoryToolPattern.MatchString(item.Key) {
				allowed = append(allowed, item.Key)
			}
		}
		if len(allowed) != 1 {
			return nil, ErrInvalidParam
		}
		return allowed, nil
	}
	if named != "" && (len(keys) == 0 || len(keys) == 1 && keys[0] == "page_design") {
		var match string
		for _, item := range enabled {
			if !repositoryToolPattern.MatchString(item.Key) {
				continue
			}
			name := normalizedRepositoryName(item.Name)
			if len([]rune(name)) < 4 || !strings.Contains(named, name) {
				continue
			}
			if match != "" {
				match = ""
				break
			}
			match = item.Key
		}
		if match != "" {
			allowed = append(allowed, match)
		}
	}
	for _, key := range keys {
		if slices.ContainsFunc(enabled, func(x aidto.WorkbenchSkillItem) bool { return x.Key == key }) {
			allowed = append(allowed, key)
		}
	}
	// 要求审稿的写作不能悄悄降为作者自审，也不能把写作要求当作待审正文。
	if slices.Contains(keys, auditSkill) && (!slices.Contains(allowed, auditSkill) || slices.Contains(keys, writerSkill) && !slices.Contains(allowed, writerSkill)) {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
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
