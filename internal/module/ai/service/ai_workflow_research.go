package aiservice

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	aicontract "go_wp/internal/module/ai/contract"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"net/http"
)

type researchSelectionKey struct{}

const researchRoute = "/api/v1/seo/research"

const researchPolicy = "本轮只读历史报告。系统会附上编号、时间、市场和单位，正文无需重复。仅按现有列判断，设备为空表示未细分；cost 是历史接口费（USD），缺失值不是零。指出影响结论的数据缺口，不承诺效果。"

// 原报告不进入前缀，但回复、摘要与推理可能引用指标。回看、导出、压缩和续聊需重验当前权限。
func (s *SessionService) checkResearchSession(ctx context.Context, session, owner int64, continuing bool) error {
	var svc *Service
	if p, ok := s.tools.(*OpenAPIToolProvider); ok {
		svc = p.getAssistant()
	}
	current, scoped := ctx.Value(overviewKey{}).(overviewScope)
	if !scoped && !continuing {
		return svc.researchHistoryAccess(ctx, s.model, session, owner, nil)
	}
	return svc.researchHistoryAccess(ctx, s.model, session, owner, &current)
}

func (s *Service) researchHistoryAccess(ctx context.Context, model *aimodel.SessionModel, session, owner int64, current *overviewScope) error {
	scopes, err := model.WorkflowSessionScopes(ctx, session, workflowStepKind, "seo_research")
	if err != nil || len(scopes) == 0 {
		return err
	}
	denied := enums.AuthError(enums.ErrPermissionDenied)
	k := scopes[0]
	if len(scopes) != 1 || owner <= 0 || k.OwnerID != owner || k.ProjectID == "" || k.SiteID != "" || s == nil || s.pages.CanAccess == nil {
		return denied
	}
	if current != nil && (current.Owner != owner || current.Project != k.ProjectID || current.Site != "") {
		return denied
	}
	if err := s.ValidateWorkbenchScope(ctx, owner, k.ProjectID, ""); err != nil {
		return err
	}
	allowed, err := s.pages.CanAccess(ctx, owner, "/admin/traffic/keywords", http.MethodGet)
	if err != nil {
		return err
	}
	if !allowed {
		return denied
	}
	return nil
}

func (r *workflowRun) readTeamSource(ctx context.Context, source string) workflowFinding {
	failed := workflowFinding{status: "failed"}
	if r.scope.Project == "" || r.scope.Site != "" || r.scope.Owner != r.req.UserID || r.scope.Owner <= 0 {
		return workflowFinding{status: "forbidden"}
	}
	path := operationInventory
	var query map[string]any
	if source == "seo_research" {
		path = researchRoute
		ctx = context.WithValue(ctx, researchSelectionKey{}, r.req.ResearchID)
		if r.req.ResearchID != "latest" {
			query = map[string]any{"id": r.req.ResearchID}
		}
	}
	readCtx := WithToolExecutionMode(WithToolSessionID(ctx, r.session), ExecModeReadOnly)
	res, err := readOperation(readCtx, r.sessions.tools, r.scope, path, query)
	if err != nil {
		return failed
	}
	if res.Status == aienums.ToolCallStatusForbidden {
		return workflowFinding{status: "forbidden"}
	}
	if res.Status != aienums.ToolCallStatusOK {
		return failed
	}
	if source == "seo_research" {
		evidence, citation, guide, reportID := researchEvidence(res, r.scope.Project, r.req.ResearchID, r.req.UserText, r.specialist("planner"))
		if evidence == "" {
			return failed
		}
		r.researchCitation = citation
		r.researchGuide = guide
		if r.req.Team && wantsProductSEO(r.req.UserText) {
			r.seoReportID = reportID
		}
		return workflowFinding{"success", evidence}
	}
	var a stockAlert
	if !decodeOperation(res, &a) || !a.valid(r.scope.Project) {
		return failed
	}
	if *a.Total == 0 {
		return workflowFinding{status: "empty"}
	}
	return workflowFinding{"success", fmt.Sprintf("库存行数 %d，缺货行 %d，低库存行 %d。", *a.Total, *a.Out, *a.Low)}
}

// 按码点计数，避免在启动时为每个可选位置重复编译 Unicode 字符表。
func validMarketField(s string) bool {
	count := 0
	for _, r := range s {
		count++
		if count > 64 {
			return false
		}
		if unicode.IsLetter(r) || unicode.IsMark(r) || ('0' <= r && r <= '9') || strings.ContainsRune(" .,()'-", r) {
			continue
		}
		return false
	}
	return count != 0
}

// 仅当报告的国家和语种都匹配时，才向地区预设提供该报告。
func researchMarketMatches(role, country, language string) bool {
	lang, _, ok := aicontract.MarketRole(role)
	if !ok || lang == "" {
		return true
	}
	if !strings.EqualFold(lang, strings.TrimSpace(language)) {
		return false
	}
	area := strings.ToLower(strings.TrimSpace(country))
	switch role {
	case "market_us":
		return area == "united states" || area == "us"
	case "market_gb":
		return area == "united kingdom" || area == "gb" || area == "uk"
	case "market_jp":
		return area == "japan" || area == "jp"
	case "market_de":
		return area == "germany" || area == "de"
	}
	return false
}

// 仅消费已授权的单个报告。二次白名单阻止上游日后增加的原始载荷或凭据进入模型。
func researchEvidence(res ToolRunResult, project, id, question, role string) (string, string, string, string) {
	var data struct {
		ID         int64               `json:"id"`
		ProjectID  string              `json:"projectId,omitempty"`
		Action     string              `json:"action"`
		Status     string              `json:"status"`
		Country    string              `json:"country"`
		Language   string              `json:"language"`
		Device     string              `json:"device"`
		ObservedAt string              `json:"observedAt"`
		Cost       string              `json:"cost,omitempty"`
		CostKnown  bool                `json:"costKnown"`
		Currency   string              `json:"currency"`
		Total      *int                `json:"total"`
		Truncated  bool                `json:"truncated"`
		Rows       []map[string]string `json:"rows,omitempty"`
	}
	if !decodeOperation(res, &data) || data.ID <= 0 || id != "latest" && strconv.FormatInt(data.ID, 10) != id || data.ProjectID != project || project == "" ||
		data.Status != "completed" && data.Status != "partial" || data.Action == "" || data.Total == nil || *data.Total < len(data.Rows) || len(data.Rows) > 20 || data.Currency != "USD" ||
		!researchMarketMatches(role, data.Country, data.Language) {
		return "", "", "", ""
	}
	observed, err := time.Parse(time.RFC3339, data.ObservedAt)
	if err != nil {
		return "", "", "", ""
	}
	data.ProjectID = ""
	if !data.CostKnown {
		data.Cost = ""
	}
	for _, row := range data.Rows {
		for field, value := range row {
			switch field {
			case "keyword", "volume", "difficulty", "cpc", "intent", "competition", "seed", "position", "title", "url", "domain", "intersections", "organic_keywords", "organic_etv", "avg_position", "updated":
				row[field] = fmt.Sprintf("%.200s", value)
			default:
				delete(row, field)
			}
		}
	}
	received, apiTruncated := len(data.Rows), data.Truncated
	var facts []string
	var filtered bool
	if data.Action == "keyword_metrics" {
		facts, filtered = keywordFacts(data.Rows, question)
		data.Rows = nil
	}
	// 两位顾问与主报告共用同一批完整行，关键词事实按原报告顺序逐条呈现。
	var raw []byte
	for {
		raw, err = json.MarshalSign(data)
		if err != nil {
			return "", "", "", ""
		}
		if len(raw) <= 5400 {
			break
		}
		if len(data.Rows) == 0 {
			return "", "", "", ""
		}
		data.Rows = data.Rows[:len(data.Rows)-1]
		data.Truncated = true
	}
	market := func(v string) string {
		if !validMarketField(v) {
			return "—"
		}
		return v
	}
	area := market(data.Country) + " / " + market(data.Language)
	if data.Device != "" {
		area += " / " + market(data.Device)
	}
	citation := fmt.Sprintf("SEO #%d · %s UTC · %s · %s · %d/%d", data.ID, observed.UTC().Format("2006-01-02 15:04:05"), area, data.Status, len(data.Rows)+len(facts), *data.Total)
	var guide string
	switch data.Action {
	case "keyword_metrics", "keyword_ideas":
		guide = "引用关键词逐条核对，区分原数据更新时间 updated 和报告查询时间。volume 是月搜索量，不是本站访问，近义词可能共享数据，禁止直接相加。competition 是广告竞争，不是自然搜索难度 difficulty。CPC 是广告点击单价，与接口费用分开。"
		citation += " · volume/月 · CPC USD/点击"
	case "ranked_keywords":
		guide = "区分排名、页面和月搜索量，不把搜索量当本站访问或直接相加。"
		citation += " · position/名 · volume/月"
	case "serp":
		guide = "按查询市场与设备对照页面、域名和搜索结果位置，不把单次快照当趋势。"
		citation += " · position/名"
	case "competitors":
		guide = "区分交集词数、自然关键词数和平均排名。organic_etv 是流量估计，不代表本站真实访问。"
		citation += " · intersections/词 · avg_position/名"
	default:
		return "", "", "", ""
	}
	// 只有完成取证且确有关键词的报告能成为商品文案来源，编号来自接口响应。
	var reportID string
	if data.Status == "completed" {
		if len(facts) > 0 {
			reportID = strconv.FormatInt(data.ID, 10)
		}
		if data.Action == "keyword_ideas" || data.Action == "ranked_keywords" {
			for _, row := range data.Rows {
				if strings.TrimSpace(row["keyword"]) != "" {
					reportID = strconv.FormatInt(data.ID, 10)
					break
				}
			}
		}
	}
	if data.Action == "keyword_metrics" {
		guide += metricWritingPolicy
		guide += fmt.Sprintf("原报告 total 为 %d 行，接口交付 %d 行，本轮取证 %d 行。", *data.Total, received, len(facts))
		if filtered {
			guide += "本轮仅选用户点名命中的关键词行。其他行未展示是主动筛选，不代表供应商数据缺失。"
		}
		if apiTruncated {
			guide += "接口返回存在截断，和本轮按关键词筛选分开说明。"
		} else {
			guide += "接口未截断，不把筛选当缺失或截断。"
		}
		if len(facts) == 0 {
			return string(raw) + "\n无可用关键词行。", citation, guide, reportID
		}
		rendered := strings.Join(facts, "\n")
		return string(raw) + "\n" + rendered, citation + "\n\n```text\n" + rendered + "\n```", guide, reportID
	}
	return string(raw), citation, guide, reportID
}

const metricWritingPolicy = "程序将原样附上关键词数值对照。你只按词名给定性比较、取舍理由和验证建议，不抄写指标数字，不自行重排或补充数据。不得推断未展示行的数值。"

var researchNumber = regexp.MustCompile(`^[0-9]{1,16}([.][0-9]{1,12})?$`)
var researchUpdated = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}([T ][0-9:.+ -]+Z?)?$`)
var researchIntent = regexp.MustCompile(`^[a-zA-Z_ -]{1,35}$`)

// 仅识别完整词组，避免用 planter 命中 planters。中英文混排保留相邻汉字作为语句边界。
func mentionsKeyword(text, term string) bool {
	word := func(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_' }
	if term == "" {
		return false
	}
	for {
		before, after, ok := strings.Cut(text, term)
		if !ok {
			return false
		}
		if (len(before) == 0 || !word(before[len(before)-1]) || !word(term[0])) &&
			(len(after) == 0 || !word(after[0]) || !word(term[len(term)-1])) {
			return true
		}
		text = after
	}
}

// 外部词名只作为单行带引号的数据，不能插入代码围栏、换行、双向覆盖或伪造列分隔符。
func keywordFacts(rows []map[string]string, question string) ([]string, bool) {
	normalize := func(v string) string { return strings.Join(strings.Fields(strings.ToLower(v)), " ") }
	question = normalize(question)
	var all, matched []string
	for _, row := range rows {
		keyword := strings.TrimSpace(row["keyword"])
		if keyword == "" {
			continue
		}
		clean := strings.Map(func(r rune) rune {
			switch r {
			case '`':
				return '｀'
			case '<':
				return '＜'
			case '>':
				return '＞'
			case '|':
				return '｜'
			}
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.IsSpace(r) {
				return ' '
			}
			return r
		}, RedactSensitiveText(keyword))
		number := func(key string) string {
			if researchNumber.MatchString(row[key]) {
				return row[key]
			}
			return "—"
		}
		line := fmt.Sprintf("%q | 月搜索量 %s 次 | 自然难度 %s | 广告竞争 %s | CPC %s USD/点击", clean, number("volume"), number("difficulty"), number("competition"), number("cpc"))
		if researchIntent.MatchString(row["intent"]) {
			line += " | 意图 " + row["intent"]
		}
		if researchUpdated.MatchString(row["updated"]) {
			line += " | 数据更新 " + row["updated"]
		}
		all = append(all, line)
		if mentionsKeyword(question, normalize(keyword)) {
			matched = append(matched, line)
		}
	}
	if len(matched) > 0 {
		return matched, len(matched) < len(all)
	}
	return all, false
}
