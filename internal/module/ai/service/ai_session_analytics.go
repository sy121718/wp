package aiservice

import (
	"cmp"
	"context"
	"fmt"
	admincontract "go_wp/internal/module/admin/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	sessionTrendDaysDefault = 30

	sessionTrendDaysMax = 90
)

func (s *SessionService) ListSessionsFiltered(ctx context.Context, f aidto.SessionQuery, page, size int) (pagination.Result[aidto.Session], error) {
	page, size = pagination.NormalizePageOrDefault(page, size, 20, 100)
	rows, total, err := s.model.ListSessionsFiltered(ctx, sessionQueryOf(f), pagination.ByPage(page, size))
	if err != nil {
		return pagination.Result[aidto.Session]{}, err
	}
	out := make([]aidto.Session, 0, len(rows))
	for i := range rows {
		out = append(out, sessionDTO(&rows[i]))
	}
	return pagination.NewResult(out, total, page, size), nil
}

func (s *SessionService) SessionUsageOf(ctx context.Context, f aidto.SessionQuery) (aidto.SessionUsage, error) {
	raw, err := s.model.SessionUsageOf(ctx, sessionQueryOf(f))
	if err != nil {
		return aidto.SessionUsage{}, err
	}
	out := aidto.SessionUsage{
		Sessions: raw.Sessions,
		Events:   raw.Events,
		Tokens:   raw.Tokens,
		Compacts: raw.Compacts,
	}
	if raw.Sessions > 0 {

		out.AvgTokens = raw.Tokens / raw.Sessions
	}

	out.HitRateReady = raw.CachedInputTokens > 0
	out.HitRatePct = percentage(raw.CachedTokens, raw.CachedInputTokens)
	out.CachedCalls = raw.CachedCalls
	out.UsageReportedCalls = raw.UsageReportedCalls

	out.CompactCostPct = percentage(raw.SummaryTokens, raw.Tokens)
	return out, nil
}

func percentage(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) * 100 / float64(total)
}

func (s *SessionService) SessionFilterOptions(ctx context.Context, ownerID int64) (aidto.SessionFilterOptions, error) {
	facets, err := s.model.SessionFacetsOf(ctx, ownerID)
	if err != nil {
		return aidto.SessionFilterOptions{}, err
	}

	creators := make([]aidto.SessionCreatorOption, 0, len(facets.Creators))
	if len(facets.Creators) > 0 {
		var nameMap map[uint64]admincontract.AdminBasic
		if s.admins != nil {
			uids := make([]uint64, 0, len(facets.Creators))
			for _, id := range facets.Creators {
				if id > 0 {
					uids = append(uids, uint64(id))
				}
			}
			if len(uids) > 0 {
				nameMap, _ = s.admins.AdminsByIDs(ctx, uids)
			}
		}
		for _, id := range facets.Creators {
			label := fmt.Sprintf("#%d", id)
			if id > 0 {
				if info, ok := nameMap[uint64(id)]; ok && strings.TrimSpace(info.DisplayName) != "" {
					label = info.DisplayName
				}
			}
			creators = append(creators, aidto.SessionCreatorOption{
				ID:   id,
				Name: label,
			})
		}
	}

	return aidto.SessionFilterOptions{
		Providers: append([]string{}, facets.Providers...),
		Models:    append([]string{}, facets.Models...),
		Creators:  creators,
	}, nil
}

// trendSeriesMax 是「最多画几条线」的数据侧上限：超过就并成一条「其余」。
// 这是事实侧的收敛（否则一个面板要塞几十条序列），不是画布参数。
// 视图宽高、内边距、配色槽位都属于前端，这里不再有。
const trendSeriesMax = 8

func (s *SessionService) SessionTrend(ctx context.Context, f aidto.SessionQuery, trendDays int) (aidto.SessionTrend, error) {
	q := sessionQueryOf(f)
	span := trendDays
	if span < 1 || span > sessionTrendDaysMax {
		span = sessionTrendDaysDefault
	}

	// 结束日默认取 UTC 的今天，和桶键同一时区。用本地日期会让图表最后一天的
	// 桶和数据库切出来的桶错开一天（库里按 UTC 切，界面按本地取）。
	end := dayStartUTC(time.Now())
	if q.To != nil {
		end = *q.To
	}
	start := end.AddDate(0, 0, -(span - 1))
	if q.From != nil && q.From.After(start) {
		start = *q.From
	}
	if start.After(end) {

		start = end
	}

	rows, err := s.model.SessionTokenTrendBySeries(ctx, q, start, "day")
	if err != nil {
		return aidto.SessionTrend{}, err
	}

	days := make([]time.Time, 0, span)
	for cur := start; !cur.After(end); cur = cur.AddDate(0, 0, 1) {
		days = append(days, cur)
	}
	dayIndex := make(map[string]int, len(days))
	for i := range days {
		dayIndex[days[i].UTC().Format("2006-01-02")] = i
	}

	type bucket struct {
		tokens []int64
		total  int64

		count int
	}
	groups := make(map[string]*bucket)
	order := make([]string, 0)
	for i := range rows {
		key := rows[i].ProviderKey + "\x00" + rows[i].ModelID
		bk := groups[key]
		if bk == nil {
			bk = &bucket{tokens: make([]int64, len(days))}
			groups[key] = bk
			order = append(order, key)
		}

		if di, ok := dayIndex[rows[i].Day.UTC().Format("2006-01-02")]; ok {
			bk.tokens[di] += rows[i].Tokens
			bk.total += rows[i].Tokens
		}
	}

	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(groups[b].total, groups[a].total) })

	if len(order) > trendSeriesMax {
		rest := &bucket{tokens: make([]int64, len(days)), count: len(order) - trendSeriesMax + 1}
		for _, key := range order[trendSeriesMax-1:] {
			bk := groups[key]
			rest.total += bk.total
			for i := range bk.tokens {
				rest.tokens[i] += bk.tokens[i]
			}
		}
		order = append(order[:trendSeriesMax-1], "\x00other")
		groups["\x00other"] = rest
	}

	// Peak 必须在合并尾部序列为 other 之后计算，避免 other 累加值突破峰值溢出图表上界（BUG-381）。
	var peak int64
	for _, key := range order {
		for _, v := range groups[key].tokens {
			if v > peak {
				peak = v
			}
		}
	}

	// 只交事实：窗口（UTC 日）、峰值、每个系列逐日的 token 数组与总量。
	// 折线坐标、点位置、配色、数字缩写都是显示格式 —— 归前端按 values 自己算。
	out := aidto.SessionTrend{
		From:   start.UTC().Format("2006-01-02"),
		To:     end.UTC().Format("2006-01-02"),
		Peak:   peak,
		Series: make([]aidto.TrendSeries, 0, len(order)),
	}
	for _, key := range order {
		bk := groups[key]
		parts := strings.SplitN(key, "\x00", 2)
		values := make([]int64, len(bk.tokens))
		copy(values, bk.tokens)
		out.Series = append(out.Series, aidto.TrendSeries{
			ProviderKey: parts[0],
			ModelID:     parts[1],
			OtherCount:  bk.count,
			Total:       bk.total,
			Values:      values,
		})
	}
	return out, nil
}

func sessionQueryOf(f aidto.SessionQuery) aimodel.SessionQuery {
	providers := utils.MergeTrimmed(f.ProviderKey, f.ProviderKeys)
	models := utils.MergeTrimmed(f.ModelID, f.ModelIDs)
	creators := utils.MergePositive(f.CreateBy, f.CreateBys)
	var pSingle, mSingle string
	var cSingle int64
	if len(providers) == 1 {
		pSingle = providers[0]
	}
	if len(models) == 1 {
		mSingle = models[0]
	}
	if len(creators) == 1 {
		cSingle = creators[0]
	}
	return aimodel.SessionQuery{
		Keyword:      strings.TrimSpace(f.Keyword),
		Status:       f.Status,
		ProviderKey:  pSingle,
		ProviderKeys: providers,
		ModelID:      mSingle,
		ModelIDs:     models,
		CreateBy:     cSingle,
		CreateBys:    creators,
		From:         parseDayStart(f.From),
		To:           parseDayStart(f.To),
	}
}

func parseDayStart(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := utils.ParseDateOnlyUTC(s)
	if err != nil {
		return nil
	}
	return &t
}

// dayStartUTC 取一个时刻所在 UTC 日期的零点。
//
// 趋势图的桶键、查询边界、显示的起止日期全部按 UTC —— 和数据库里
// 「date_trunc(... AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'」切出来的桶同一口径。
// 混用本地日期会让最后一天的桶和库里对不上（跨时区时整条曲线错位一天）。
func dayStartUTC(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *SessionService) SessionModelUsageOf(ctx context.Context, sessionIDs []int64) (out map[int64][]aidto.SessionModelUsage, err error) {
	out = make(map[int64][]aidto.SessionModelUsage, len(sessionIDs))
	rows, err := s.model.SessionModelUsageOf(ctx, sessionIDs)
	if err != nil {
		return out, err
	}
	for i := range rows {
		pk := strings.TrimSpace(rows[i].ProviderKey)
		mid := strings.TrimSpace(rows[i].ModelID)
		out[rows[i].SessionID] = append(out[rows[i].SessionID], aidto.SessionModelUsage{
			ProviderKey: pk,
			ModelID:     mid,
			Events:      rows[i].Events,
			Tokens:      rows[i].Tokens,
			Unrecorded:  pk == "" && mid == "",
		})
	}
	return out, nil
}

const (
	toolResultLimit = 4000

	// 开放 API 能力清单包含完整参数与动作说明（如 pages 域超过 8000 字），放宽裁剪上限避免丢失 /build、/publish。
	discoverToolResultLimit = 16000

	toolLogSummaryLimit = 400

	toolCallLogTimeout = 5 * time.Second
)

type ToolCallLogWriter interface {
	Insert(ctx context.Context, e *aimodel.AIToolCallLogEntity) error
}

type ToolCallRecorder struct {
	w ToolCallLogWriter
}

func NewToolCallRecorder(w ToolCallLogWriter) *ToolCallRecorder { return &ToolCallRecorder{w: w} }

// ToolCallRecord 是一次工具调用的记录事实（调用方不构造 model 实体）。
type ToolCallRecord struct {
	SessionID        int64
	UserID           int64
	ToolName         string
	ArgumentsSummary string
	ResultSummary    string
	ResultLen        int64
	Status           string
	ErrorKey         string
	LatencyMs        int64
}

// RecordCall 记录一次工具调用；字段到表实体的映射归记录器。
func (r *ToolCallRecorder) RecordCall(ctx context.Context, rec ToolCallRecord) {
	r.Record(ctx, &aimodel.AIToolCallLogEntity{
		SessionID:        rec.SessionID,
		UserID:           rec.UserID,
		ToolName:         rec.ToolName,
		ArgumentsSummary: rec.ArgumentsSummary,
		ResultSummary:    rec.ResultSummary,
		ResultLen:        rec.ResultLen,
		Status:           rec.Status,
		ErrorKey:         rec.ErrorKey,
		LatencyMs:        rec.LatencyMs,
	})
}

func (r *ToolCallRecorder) Record(ctx context.Context, e *aimodel.AIToolCallLogEntity) {
	if r == nil || r.w == nil || e == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	base := context.WithoutCancel(ctx)
	writer := r.w
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Scene("ai").With("session", e.SessionID).With("panic", rec).
					Error(nil, "AI 工具调用流水写入协程发生 panic，已忽略")
			}
		}()
		wctx, cancel := context.WithTimeout(base, toolCallLogTimeout)
		defer cancel()
		if err := writer.Insert(wctx, e); err != nil {
			logger.Scene("ai").With("session", e.SessionID).With("tool", e.ToolName).
				Error(err, "AI 工具调用流水写入失败，已忽略")
		}
	}()
}

func NewToolCallEntry(sessionID, userID int64, toolName string, args string, latency time.Duration) *aimodel.AIToolCallLogEntity {
	return &aimodel.AIToolCallLogEntity{
		SessionID:        sessionID,
		UserID:           userID,
		ToolName:         strings.TrimSpace(toolName),
		ArgumentsSummary: SummarizeForLog(args),
		LatencyMs:        latency.Milliseconds(),
	}
}

func SummarizeForLog(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", " "), "\n", " "))
	return truncateRunes(s, toolLogSummaryLimit)
}

func PruneToolResult(text string) (string, bool) {
	return PruneToolResultWithLimit(text, toolResultLimit)
}

func PruneToolResultWithLimit(text string, limit int) (string, bool) {
	if limit <= 0 {
		limit = toolResultLimit
	}
	if r := []rune(text); len(r) > limit {
		return string(r[:limit]) + truncationNotice(len(r), limit), true
	}
	return text, false
}

func truncationNotice(fullLen, limit int) string {
	return "\n\n[结果过长已截断：完整结果共 " + strconv.Itoa(fullLen) + " 字，以上为前 " + strconv.Itoa(limit) + " 字。需要更多请缩小查询范围后重新调用]"
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + "…"
}

func ToolErrorKeyOf(status aienums.ToolCallStatus) string {
	switch status {
	case aienums.ToolCallStatusForbidden:
		return aienums.ErrToolForbidden
	case aienums.ToolCallStatusFailed:
		return aienums.ErrToolRunFailed
	}
	return ""
}

// SessionFilter 把查询串 DTO 转成页码与筛选事实；缺省状态为「全部」。
func SessionFilter(req *aidto.SessionListReq, ownerID int64) aidto.SessionQuery {
	providers := utils.MergeTrimmed(req.Provider, req.Providers)
	models := utils.MergeTrimmed(req.Model, req.Models)
	creators := []int64{ownerID}
	if ownerID == 0 {
		creators = utils.MergePositive(req.User, req.Users)
	}
	var pSingle, mSingle string
	var cSingle int64
	if len(providers) == 1 {
		pSingle = providers[0]
	}
	if len(models) == 1 {
		mSingle = models[0]
	}
	if len(creators) == 1 {
		cSingle = creators[0]
	}
	return aidto.SessionQuery{
		Keyword:      strings.TrimSpace(req.Keyword),
		Status:       sessionStatusOf(req.Status),
		ProviderKey:  pSingle,
		ProviderKeys: providers,
		ModelID:      mSingle,
		ModelIDs:     models,
		CreateBy:     cSingle,
		CreateBys:    creators,
		From:         strings.TrimSpace(req.From),
		To:           strings.TrimSpace(req.To),
	}
}

// sessionStatusOf 把可选的会话状态转成服务层口径：未给即 -1（全部）。
func sessionStatusOf(v *int) int {
	if v == nil {
		return -1
	}
	return *v
}

// HasSessionFilter 忽略“我的会话”中按身份固定的创建人。
func HasSessionFilter(q aidto.SessionQuery, mineOnly bool) bool {
	return q.From != "" || q.To != "" || q.Keyword != "" || q.Status != -1 || len(q.ProviderKeys) > 0 || len(q.ModelIDs) > 0 || (!mineOnly && len(q.CreateBys) > 0)
}

// SessionListReader 限定列表可读取的数据，避免将供应商配置或全量趋势带入会话列表。
type SessionListReader interface {
	ListSessionsFiltered(ctx context.Context, f aidto.SessionQuery, page, size int) (pagination.Result[aidto.Session], error)
	SessionModelUsageOf(ctx context.Context, sessionIDs []int64) (map[int64][]aidto.SessionModelUsage, error)
	SessionCallsOf(ctx context.Context, sessionIDs []int64) (map[int64]aidto.SessionCalls, error)
	SessionFilterOptions(ctx context.Context, ownerID int64) (aidto.SessionFilterOptions, error)
}

// SessionListPage 先按可信身份确定行范围，再批量补齐本页统计。查询失败不能伪装成零调用。
func SessionListPage(ctx context.Context, reader SessionListReader, req *aidto.SessionListReq, ownerID int64, mineOnly bool) (*aidto.SessionListPageResp, error) {
	filter := SessionFilter(req, ownerID)
	result, err := reader.ListSessionsFiltered(ctx, filter, req.Page, 20)
	if err != nil {
		return nil, err
	}
	opts, err := reader.SessionFilterOptions(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	data := &aidto.SessionListPageResp{Filter: filter, FilterOptions: opts, HasFilter: HasSessionFilter(filter, mineOnly), MineOnly: mineOnly, Total: result.Total, Pagination: result.Paging(), Rows: make([]aidto.SessionRowResp, len(result.Items))}
	if len(result.Items) == 0 {
		return data, nil
	}
	ids := make([]int64, len(result.Items))
	for i, r := range result.Items {
		ids[i] = r.ID
	}
	usage, err := reader.SessionModelUsageOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	calls, err := reader.SessionCallsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, r := range result.Items {
		data.Rows[i] = aidto.SessionRowResp{Session: r, Usage: usage[r.ID], Calls: calls[r.ID]}
	}
	return data, nil
}
