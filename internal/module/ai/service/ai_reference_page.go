package aiservice

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/httpclient/reference"
	json "go_wp/pkg/jsonx"
)

type referenceInputKey struct{}

func withReferenceInput(ctx context.Context, input string) context.Context {
	return context.WithValue(ctx, referenceInputKey{}, input)
}

func referencePageSpec() aidto.ToolSpec {
	return aidto.ToolSpec{
		Name:        "reference_page",
		Description: "仅在用户要求参考本轮输入的公开 HTTPS 页面时，隔离浏览并读取布局、样式、组件、标签和折叠展开样本，按 mode 和 limit 如实说明降级。传完整原始链接，不接受查询参数、片段、凭据、脚本或操作指令。",
		Parameters:  json.RawMessage(`{"type":"object","required":["url"],"additionalProperties":false,"properties":{"url":{"type":"string","maxLength":2048}}}`),
	}
}

// 必须是用户本轮明确提供的完整链接，不能来自附件、记忆、网页、模型或历史消息。
var explicitPageURL = regexp.MustCompile(`(?:^|[\s（(「“<：:，。])((?:https://)[^\s<>"，。；、！？）)」”]+)`)

func referenceAllowed(input, raw string) bool {
	if raw == "" || len(raw) > 2048 || RedactSensitiveText(raw) != raw {
		return false
	}
	for _, m := range explicitPageURL.FindAllStringSubmatch(input, -1) {
		if m[1] == raw && !strings.Contains(raw[8:], "://") {
			return true
		}
	}
	return false
}

func runReferencePage(ctx context.Context, arguments string) (ToolRunResult, error) {
	var args struct {
		URL string `json:"url"`
	}
	input, _ := ctx.Value(referenceInputKey{}).(string)
	if json.Unmarshal([]byte(arguments), &args, json.RejectUnknownMembers(true)) != nil || !referenceAllowed(input, args.URL) {
		return ToolRunResult{Status: aienums.ToolCallStatusArgsError, Text: "只能参考用户本轮明确提供的完整公开 HTTPS 页面地址，请用户提供链接或截图。"}, nil
	}
	page, err := reference.Page(ctx, args.URL)
	if err != nil {
		return ToolRunResult{Status: aienums.ToolCallStatusFailed, Text: "无法安全读取参考页面结构。请用户提供公开的无参数 HTTPS 直达链接或页面截图，不得推测页面内容。"}, nil
	}
	data, err := json.Marshal(page)
	if err != nil {
		return ToolRunResult{}, err
	}
	return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: WrapUntrustedData("reference_page", string(data))}, nil
}

var privateQuery = regexp.MustCompile(`(?i)(?:[0-9]{7,}|https?://|[@\r\n\x00-\x1f]|(?:密码|口令|密钥|authorization|token|cookie|password)\s*[:：=])`)

// PublicSources 仅检索明确输入的公开词组，不拼入历史、工程、账号或附件。
func (s *Service) PublicSources(ctx context.Context, query string) (*reference.Results, error) {
	q := strings.TrimSpace(query)
	if q == "" || len([]rune(q)) > 128 || privateQuery.MatchString(q) || RedactSensitiveText(q) != q {
		return nil, ErrInvalidParam
	}
	refs, err := reference.Search(ctx, q)
	if err != nil {
		return nil, facing.WithStatus(aienums.Err(aienums.ErrSearchDown), http.StatusServiceUnavailable)
	}
	return refs, nil
}

// 只取公开搜索指令所在的短句，防止相邻的内部业务描述成为查询词。
var publicInstruction = regexp.MustCompile(`(?i)(?:^|[，。；！？,;\n])\s*(?:请|帮我|请帮我|please )?\s*(?:联网(?:搜索|检索|查询|查)|(?:在)?(?:网上|网络|公开网络|网页|公开资料)(?:搜索|检索|查询|查)|搜索公开资料|web search|search the web(?: for)?|look up online)[：:\s]*([^，。；！？,;\n]{1,180})`)

func publicQueryAllowed(input, query string) bool {
	q := strings.TrimSpace(query)
	if q == "" || privateQuery.MatchString(q) || RedactSensitiveText(q) != q {
		return false
	}
	for _, match := range publicInstruction.FindAllStringSubmatch(input, -1) {
		if strings.Contains(match[1], q) && !privateQuery.MatchString(match[1]) && RedactSensitiveText(match[1]) == match[1] {
			return true
		}
	}
	return false
}

// SearchPublicReference 只允许使用本轮用户原文，防止工具自行拼装查询发送客户资料。
func (s *Service) SearchPublicReference(ctx context.Context, query string) (string, error) {
	input, _ := ctx.Value(referenceInputKey{}).(string)
	if !publicQueryAllowed(input, query) {
		return "", ErrInvalidParam
	}
	refs, err := s.PublicSources(ctx, query)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(refs)
	if err != nil {
		return "", err
	}
	note := "已检索公开网页。标注检索服务和逐项来源链接，只依据结果标题和摘要作答，未打开原文。"
	if refs.Degraded {
		note = "通用搜索失败，已降级至维基百科，必须说明降级。逐项标注来源，不得声称已完成通用检索。"
	}
	return note + "\n" + WrapUntrustedData("reference_search", string(raw)), nil
}
