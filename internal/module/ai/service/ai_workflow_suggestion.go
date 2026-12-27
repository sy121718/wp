package aiservice

import (
	"context"
	"strconv"
	"strings"
	"unicode"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	json "go_wp/pkg/jsonx"
)

const (
	seoTitleLabel       = "商品 SEO 标题"
	seoDescriptionLabel = "商品 SEO 描述"
	seoSuggestionKind   = "seo_suggestion"
	seoSuggestionPolicy = "用户要商品页 SEO 草案。先简述选词依据，按目标市场语言撰写一组文案，不编造属性。证据不足时只说明缺口。否则以这两行固定中文标签结尾，冒号后写纯文本，不加格式、链接或尾注。标题最多100字符，描述最多320字符。\n" + seoTitleLabel + "：\n" + seoDescriptionLabel + "："
)

func wantsProductSEO(input string) bool {
	line := intentLine(input)
	if mentions(input, "```", "~~~", seoTitleLabel+"：", seoTitleLabel+":") ||
		mentions(line, "解释", "翻译", "举例", "复述", "照抄", "示例", "代码", "how to", "example", "translate") {
		return false
	}
	fields := mentions(line, "标题", "title") && mentions(line, "描述", "description")
	if !fields && mentions(line, "营销", "广告", "活动", "newsletter", "campaign", "marketing") {
		return false
	}
	return mentions(line, "商品", "产品", "product") && mentions(line, "seo", "搜索优化", "搜索引擎优化") &&
		mentions(line, "给", "写", "生成", "拟", "起草", "草案", "草稿", "提供", "优化", "设计", "建议一组", "输出", "制定", "draft", "write", "generate", "suggest", "provide", "create") &&
		(mentions(line, "草案", "草稿", "文案", "copy", "draft") || fields)
}

func plainSEOCopy(text string) bool {
	switch strings.ToLower(text) {
	case "待填写", "待补充", "暂无", "不适用", "无", "未知", "n/a", "tbd", "none", "null":
		return false
	}
	return !strings.ContainsAny(text, "`*{}[]") && !mentions(strings.ToLower(text), "~~~", "://", "javascript:", "data:", "<", ">", "…", "...") &&
		strings.IndexFunc(text, func(r rune) bool {
			return unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)
		}) < 0 &&
		strings.IndexFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) >= 0 &&
		RedactSensitiveText(text) == text
}

// 只读取已授权报告本轮主答末尾的唯一一组纯文本。引用区由程序稍后追加，不参与解析。
func (r *workflowRun) seoSuggestion(reply *aidto.ChatResult) *aidto.WorkbenchSEOSuggestion {
	if r.seoReportID == "" || !r.req.Team || r.req.ResearchID == "" || r.scope.Project == "" || r.scope.Site != "" ||
		r.proposal == "" || !r.reviewed || reply.Incomplete || len(reply.ToolCalls) > 0 {
		return nil
	}
	body := strings.TrimRight(strings.ReplaceAll(reply.Output, "\r\n", "\n"), "\n")
	if mentions(strings.ToLower(body), "```", "~~~", "<pre", "<code", "<!--") ||
		strings.Count(body, seoTitleLabel) != 1 || strings.Count(body, seoDescriptionLabel) != 1 {
		return nil
	}
	lines := strings.Split(body, "\n")
	if len(lines) < 2 {
		return nil
	}
	field := func(line, label string) string {
		value, ok := strings.CutPrefix(line, label+"：")
		if !ok {
			value, ok = strings.CutPrefix(line, label+":")
		}
		if !ok {
			return ""
		}
		return strings.TrimPrefix(strings.TrimRight(value, " "), " ")
	}
	title := field(lines[len(lines)-2], seoTitleLabel)
	description := field(lines[len(lines)-1], seoDescriptionLabel)
	if !validSEOCopy(title, description) || !plainSEOCopy(title) || !plainSEOCopy(description) {
		return nil
	}
	return &aidto.WorkbenchSEOSuggestion{ReportID: r.seoReportID, ProjectID: r.scope.Project, Title: title, Description: description}
}

// 建议与任务完成一并提交。会话事件的正文、可写 meta 和重新投影都不能生成建议。
type turnSEOSuggestion struct {
	SessionID int64                         `json:"-"`
	Seq       int64                         `json:"seq"`
	Value     *aidto.WorkbenchSEOSuggestion `json:"seoSuggestion"`
}

func restoreSEOSuggestions(events []aidto.SessionEventItem, payloads []string) error {
	if len(payloads) == 0 {
		return nil
	}
	bySeq := make(map[int64]*aidto.WorkbenchSEOSuggestion, len(payloads))
	for _, data := range payloads {
		var saved turnSEOSuggestion
		if err := json.Unmarshal([]byte(data), &saved); err != nil {
			return err
		}
		v := saved.Value
		if saved.Seq <= 0 || v == nil || v.ProjectID == "" || !validSEOCopy(v.Title, v.Description) {
			return ErrInvalidParam
		}
		id, err := strconv.ParseInt(v.ReportID, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != v.ReportID {
			return ErrInvalidParam
		}
		bySeq[saved.Seq] = v
	}
	for i := range events {
		if events[i].Kind == string(aienums.EventKindAssistant) {
			events[i].SEOSuggestion = bySeq[events[i].Seq]
		}
	}
	return nil
}

func (s *SessionService) sessionSuggestions(ctx context.Context, session, owner int64, events []aidto.SessionEventItem) error {
	if len(events) == 0 {
		return nil
	}
	rows, err := s.model.SessionTaskPayloads(ctx, session, owner, seoSuggestionKind)
	if err != nil {
		return err
	}
	return restoreSEOSuggestions(events, rows)
}
