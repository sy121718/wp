package aihttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/adminctx"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/uispec"
	pageview "go_wp/pkg/view"
)

// SessionsPageTemplate 是 AI 会话页的整页模板。
const SessionsPageTemplate = "admin/ai/sessions"

// ProvidersPageTemplate 是 AI 模型配置页的整页模板。
const ProvidersPageTemplate = "admin/ai/providers"

// OverviewPageTemplate 是 AI 用量概览页模板：统计卡 + Token 趋势，点击跳会话列表并带筛选。
const OverviewPageTemplate = "admin/ai/overview"

// SessionDetailPageTemplate 是 AI 会话独立详情页模板。
const SessionDetailPageTemplate = "admin/ai/session_detail.html"

const (
	sessionPageSize = 20

	// sessionEventTop 是「会话详情里先显示最近多少条事件」。
	sessionEventTop = 50

	sessionTrendDays = 30

	sessionTabSessions = "sessions"
	sessionTabModels   = "models"

	permProviderList = "ai:provider_list"
	permSessionList  = "ai:session_list"
)

// sessionDetailEventSize 是会话详情先取多少条事件（与列表页的首屏口径一致）。
const sessionDetailEventSize = sessionEventTop

// providerLister 是会话页需要的「供应商清单」端口。
type providerLister interface {
	ListProviders(ctx context.Context) ([]aidto.Provider, error)
}

// sessionServicePort 是会话页对会话服务的最小依赖面。
//
// 与 contract.AIService 分开：那是给 /api 用的全集，页面只要读视图。
type sessionServicePort interface {
	ListSessionsFiltered(ctx context.Context, f aidto.SessionQuery, page, size int) ([]aidto.Session, int64, error)
	SessionModelUsageOf(ctx context.Context, sessionIDs []int64) (map[int64][]aidto.SessionModelUsage, error)
	SessionCallsOf(ctx context.Context, sessionIDs []int64) (map[int64]aidto.SessionCalls, error)
	SessionUsageOf(ctx context.Context, f aidto.SessionQuery) (aidto.SessionUsage, error)
	SessionTrend(ctx context.Context, f aidto.SessionQuery, trendDays int) (aidto.SessionTrend, error)
	SessionFilterOptions(ctx context.Context) (aidto.SessionFilterOptions, error)
	GetSession(ctx context.Context, id int64, ownerID int64) (*aidto.SessionDetail, error)
	ListEvents(ctx context.Context, sessionID int64, page, size int, ownerID int64) ([]aidto.SessionEventItem, int64, error)
	AppendEvent(ctx context.Context, req aidto.AppendEventReq) (*aidto.AppendEventResult, error)
	RenameSession(ctx context.Context, req aidto.RenameSessionReq, ownerID int64) (*aidto.Session, error)
	Fold(ctx context.Context, req aidto.FoldReq, ownerID int64) (*aidto.FoldResult, error)
	FoldPlan(ctx context.Context, req aidto.FoldPlanReq, ownerID int64) (*aidto.FoldPlanResult, error)
	SendMessage(ctx context.Context, req aidto.SendMessageReq) (*aidto.SendMessageResult, error)
	SendMessageStream(ctx context.Context, req aidto.SendMessageReq, emit func(aiservice.StreamEvent)) (*aidto.SendMessageResult, error)
	RecentDialogue(ctx context.Context, key string, limit int, userID int64) ([]aidto.DialogueTurn, error)
}

// SessionPageHandle 是「AI 会话」页的读视图。
type SessionPageHandle struct {
	svc       sessionServicePort
	providers providerLister
}

// NewSessionPageHandle 构造会话页句柄。
func NewSessionPageHandle(svc sessionServicePort, providers providerLister) *SessionPageHandle {
	return &SessionPageHandle{svc: svc, providers: providers}
}

// SessionsPage 渲染会话列表页。
func (h *SessionPageHandle) SessionsPage(c *gin.Context) {
	// 旧链接 ?tab=models 引导到独立的模型配置页。
	legacy, err := binding.ParseQuery[aidto.SessionPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	if strings.EqualFold(strings.TrimSpace(legacy.Tab), sessionTabModels) {
		c.Redirect(http.StatusFound, "/admin/ai/providers")
		return
	}
	h.renderSessionsPage(c, "", 0, "/admin/ai/sessions", false)
}

// OverviewPage 渲染 AI 用量概览：只取统计与趋势，列表在会话页。
func (h *SessionPageHandle) OverviewPage(c *gin.Context) {
	req, err := binding.ParseQuery[aidto.SessionListReq](c)
	if err != nil {
		aiPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	_, filter := sessionPageQueryOf(req)
	view := &aidto.SessionListPageResp{Filter: filter, Keyword: filter.Keyword, Status: filter.Status}
	facts := pageview.PageFacts(c)
	view.CSRFToken, view.PermSet, view.Buttons = facts.CSRFToken, facts.PermSet, facts.Buttons
	if err := h.attachSessionUsage(c, c.Request.Context(), view, filter); err != nil {
		aiPageFail(c, err)
		return
	}
	pageview.RenderPage(c, OverviewPageTemplate, view)
}

// ProvidersPage 渲染 AI 模型配置页：供应商与模型目录。
func (h *SessionPageHandle) ProvidersPage(c *gin.Context) {
	ctx := c.Request.Context()
	view := &aidto.SessionListPageResp{}
	facts := pageview.PageFacts(c)
	view.CSRFToken, view.PermSet, view.Buttons = facts.CSRFToken, facts.PermSet, facts.Buttons
	view.CanViewModels = sessionCan(c, permProviderList)
	view.CanViewSessions = sessionCan(c, permSessionList)
	if err := h.attachProviderCards(c, ctx, view); err != nil {
		aiPageFail(c, err)
		return
	}
	pageview.RenderPage(c, ProvidersPageTemplate, view)
}

// MySessionsPage 渲染当前登录人的会话：服务端强制 CreateBy，查询串里的 user 无效。
func (h *SessionPageHandle) MySessionsPage(c *gin.Context) {
	h.renderSessionsPage(c, "", userID(c), "/admin/my/ai-sessions", true)
}

// SessionDetailPage 渲染全站会话详情。
func (h *SessionPageHandle) SessionDetailPage(c *gin.Context) {
	h.renderSessionDetailPage(c, 0, false)
}

// MySessionDetailPage 渲染当前登录人的会话详情：服务端强制 CreateBy。
func (h *SessionPageHandle) MySessionDetailPage(c *gin.Context) {
	h.renderSessionDetailPage(c, userID(c), true)
}

// renderSessionDetailPage 装配独立详情页：只读事实 + 事件时间线 + 返回列表的筛选上下文。
func (h *SessionPageHandle) renderSessionDetailPage(c *gin.Context, ownerID int64, mineOnly bool) {
	req, err := binding.ParseQuery[aidto.SessionListReq](c)
	if err != nil {
		aiPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	id, idErr := sessionDetailIDOf(req.ID)
	if idErr != nil || id == nil {
		aiPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	ctx := c.Request.Context()
	_, filter := sessionPageQueryOf(req)
	if mineOnly {
		filter.CreateBy = ownerID
	}
	detailView := &aidto.SessionListPageResp{}
	if err := h.attachSessionDetail(c, ctx, detailView, id, ownerID); err != nil {
		aiPageFail(c, err)
		return
	}
	pageview.RenderPage(c, SessionDetailPageTemplate, &aidto.SessionDetailPageResp{
		Detail:   detailView.Detail,
		Events:   detailView.Events,
		Filter:   filter,
		MineOnly: mineOnly,
	})
}

// renderSessionsPage 是整页装配入口：绑定查询 → 取业务事实 → 渲染真实模板。
func (h *SessionPageHandle) renderSessionsPage(c *gin.Context, forcedTab string,
	ownerID int64, basePath string, mineOnly bool) {
	req, err := binding.ParseQuery[aidto.SessionListReq](c)
	if err != nil {
		aiPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	ctx := c.Request.Context()
	page, filter := sessionPageQueryOf(req)
	if mineOnly {
		filter.CreateBy = ownerID
	}
	rows, total, err := h.svc.ListSessionsFiltered(ctx, filter, page, sessionPageSize)
	if err != nil {
		aiPageFail(c, err)
		return
	}
	view := h.sessionsPageView(c, req, forcedTab, page, filter, rows, total, ownerID, basePath, mineOnly)
	if view == nil {
		return
	}
	pageview.RenderPage(c, SessionsPageTemplate, view)
}

// sessionsPageView 把一页业务事实装配成模板契约；失败时已写出口并返回 nil。
func (h *SessionPageHandle) sessionsPageView(c *gin.Context, req *aidto.SessionListReq,
	forcedTab string, page int, filter aidto.SessionQuery, rows []aidto.Session, total int64,
	ownerID int64, basePath string, mineOnly bool) *aidto.SessionListPageResp {
	ctx := c.Request.Context()
	canModels := sessionCan(c, permProviderList)
	canSessions := sessionCan(c, permSessionList)
	if mineOnly {
		canModels = false
		canSessions = true
	}
	tab := sessionTabFor(req.Tab, forcedTab, canModels, canSessions)

	view := &aidto.SessionListPageResp{
		Page:     page,
		PageSize: sessionPageSize,
		Filter:   filter,
		Keyword:  filter.Keyword,
		Status:   filter.Status,
		Tab:      tab,

		IsModels:       tab == sessionTabModels,
		MineOnly:       mineOnly,
		SessionsAction: basePath,

		CanViewModels:   canModels,
		CanViewSessions: canSessions,
	}
	if err := h.attachSessionsBlocks(c, ctx, view, rows, total, page, filter); err != nil {
		aiPageFail(c, err)
		return nil
	}
	return view
}

// sessionPageQueryOf 把查询串 DTO 转成页码与筛选事实；缺省状态为「全部」。
func sessionPageQueryOf(req *aidto.SessionListReq) (int, aidto.SessionQuery) {
	page := req.Page
	if page < 1 {
		page = 1
	}
	return page, aidto.SessionQuery{
		Keyword:     strings.TrimSpace(req.Keyword),
		Status:      sessionStatusOf(req.Status),
		ProviderKey: strings.TrimSpace(req.Provider),
		ModelID:     strings.TrimSpace(req.Model),
		CreateBy:    req.User,
		From:        strings.TrimSpace(req.From),
		To:          strings.TrimSpace(req.To),
	}
}

// sessionDetailIDOf 解析会话详情区块的 id：空串表示不展示详情，非正数按参数错。
func sessionDetailIDOf(raw string) (*int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	return &id, nil
}

// sessionStatusOf 把可选的会话状态转成服务层口径：未给即 -1（全部）。
func sessionStatusOf(v *int) int {
	if v == nil {
		return -1
	}
	return *v
}

// sessionTabFor 决定展示哪个标签：强制标签优先，其次按权限回落到用户能看的那个。
func sessionTabFor(want, forced string, canModels, canSessions bool) string {
	tab := sessionTabOf(want)
	if forced != "" {
		tab = forced
	}
	if tab == sessionTabModels && !canModels && canSessions {
		return sessionTabSessions
	}
	if tab == sessionTabSessions && !canSessions && canModels {
		return sessionTabModels
	}
	return tab
}

func sessionTabOf(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), sessionTabSessions) {
		return sessionTabSessions
	}
	return sessionTabModels
}

func sessionCan(c *gin.Context, code string) bool {
	v, ok := c.Get(adminctx.PermSetKey)
	if !ok {
		return false
	}
	set, ok := v.(map[string]bool)
	if !ok {
		return false
	}
	return set[code]
}

// attachSessionsBlocks 逐块补齐列表页事实；任一步失败都交回调用方统一出口。
func (h *SessionPageHandle) attachSessionsBlocks(c *gin.Context, ctx context.Context,
	v *aidto.SessionListPageResp, rows []aidto.Session, total int64, page int,
	filter aidto.SessionQuery) error {
	v.Rows = h.sessionRows(ctx, rows)
	v.Total = total

	// 请求事实由 adminctx 提供，这里只取不派生。
	facts := pageview.PageFacts(c)
	v.CSRFToken, v.PermSet, v.Buttons = facts.CSRFToken, facts.PermSet, facts.Buttons

	if err := h.attachSessionUsage(c, ctx, v, filter); err != nil {
		return err
	}
	if err := h.attachProviderCards(c, ctx, v); err != nil {
		return err
	}
	// 只交分页事实：按钮窗口与链接由模板的共享分页能力算。
	v.Pagination = pagination.Page{Total: total, Page: page, Limit: sessionPageSize}
	return nil
}

func toPresetOptions(in []aiservice.BuiltinPresetOption) []aidto.PresetOption {
	out := make([]aidto.PresetOption, 0, len(in))
	for _, p := range in {
		out = append(out, aidto.PresetOption{
			Key: p.Key, DisplayName: p.DisplayName,
			BaseURL: p.BaseURL, Protocol: p.Protocol, ModelCount: p.ModelCount,
		})
	}
	return out
}

func (h *SessionPageHandle) sessionRows(ctx context.Context, rows []aidto.Session) []aidto.SessionRowResp {
	out := make([]aidto.SessionRowResp, 0, len(rows))
	if len(rows) == 0 {
		return out
	}
	ids := make([]int64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	usage, err := h.svc.SessionModelUsageOf(ctx, ids)
	if err != nil {
		usage = map[int64][]aidto.SessionModelUsage{}
	}
	calls, cerr := h.svc.SessionCallsOf(ctx, ids)
	if cerr != nil {
		calls = map[int64]aidto.SessionCalls{}
	}
	for i := range rows {
		u := usage[rows[i].ID]
		if u == nil {
			u = []aidto.SessionModelUsage{}
		}
		out = append(out, aidto.SessionRowResp{Session: rows[i], Usage: u, Calls: calls[rows[i].ID]})
	}
	return out
}

func (h *SessionPageHandle) attachSessionUsage(c *gin.Context, ctx context.Context, v *aidto.SessionListPageResp, filter aidto.SessionQuery) error {
	usage, err := h.svc.SessionUsageOf(ctx, filter)
	if err != nil {
		return err
	}
	v.Usage = usage

	trend, terr := h.svc.SessionTrend(ctx, filter, sessionTrendDays)
	if terr != nil {
		return terr
	}
	v.Trend = trend

	opts, oerr := h.svc.SessionFilterOptions(ctx)
	if oerr != nil {
		return oerr
	}
	v.FilterOptions = opts
	return nil
}

func (h *SessionPageHandle) attachProviderCards(c *gin.Context, ctx context.Context, v *aidto.SessionListPageResp) error {
	v.Presets = toPresetOptions(aiservice.BuiltinPresets())
	v.BuiltinKeys = aiservice.BuiltinProviderKeys()
	v.ProtocolOptions = aienums.ProtocolOptions
	v.ProviderCards = []any{}
	return h.attachProviders(c, ctx, v, true)
}

func (h *SessionPageHandle) attachProviders(c *gin.Context, ctx context.Context, v *aidto.SessionListPageResp, withCards bool) error {
	v.Providers = []aidto.Provider{}
	if h.providers == nil {
		return nil
	}
	list, err := h.providers.ListProviders(ctx)
	if err != nil {
		return err
	}
	v.Providers = list
	if !withCards {
		return nil
	}

	cards := make([]any, 0, len(list))
	for i := range list {
		cards = append(cards, pageview.ViewMap(cardData(aidto.ProviderCardBase{
			CSRFToken: v.CSRFToken, PermSet: v.PermSet, Buttons: v.Buttons,
		}, list[i], aiservice.BuiltinBaseURL(list[i].ProviderKey))))
	}
	v.ProviderCards = cards
	return nil
}

// attachSessionDetail 按查询串里的 id 装配会话详情区块；没有 id 就跳过。
func (h *SessionPageHandle) attachSessionDetail(c *gin.Context, ctx context.Context,
	v *aidto.SessionListPageResp, detailID *int64, ownerID int64) error {
	if detailID == nil {
		return nil
	}
	id := *detailID
	if id <= 0 {
		return aienums.Err(aienums.ErrInvalidParam)
	}

	detail, err := h.svc.GetSession(ctx, id, ownerID)
	if err != nil {
		return err
	}
	v.Detail = detail
	v.DetailID = id

	events, _, err := h.svc.ListEvents(ctx, id, 1, sessionDetailEventSize, ownerID)
	if err != nil {
		return err
	}
	v.Events = sessionEventRows(events)
	return nil
}

func sessionEventRows(events []aidto.SessionEventItem) []aidto.SessionEventRowResp {
	out := make([]aidto.SessionEventRowResp, 0, len(events))
	for i := range events {
		e := events[i]
		views := renderViewsOf(e.Meta)
		row := aidto.SessionEventRowResp{
			Seq:      e.Seq,
			Kind:     e.Kind,
			Content:  e.Content,
			Views:    toAnyRows(views),
			HasViews: len(views) > 0,
			At:       e.CreateTime,

			ViewsCtx: &aidto.FabViewsCtx{Views: toAnyRows(views)},
		}
		if e.Meta != nil {
			if v, ok := e.Meta["tool"].(string); ok {
				row.Tool = v
			}
			if v, ok := e.Meta["phase"].(string); ok {
				row.Phase = v
			}
		}
		out = append(out, row)
	}
	return out
}

func renderViewsOf(meta map[string]any) []uispec.View {
	if len(meta) == 0 {
		return nil
	}
	raw, ok := meta["render"].(string)
	if !ok || raw == "" {
		return nil
	}
	var views []uispec.View
	if err := json.Unmarshal([]byte(raw), &views); err != nil {
		logger.Scene("ai").Warn("事件里的渲染结构解不出来，已跳过：" + err.Error())
		return nil
	}
	return views
}

func toAnyRows[T any](in []T) []any {
	out := make([]any, 0, len(in))
	for i := range in {
		out = append(out, in[i])
	}
	return out
}

// SessionHandle 是会话的 JSON 读写入口。
type SessionHandle struct{ svc *aiservice.SessionService }

// NewSessionHandle 构造会话 JSON 控制器。
func NewSessionHandle(svc *aiservice.SessionService) *SessionHandle { return &SessionHandle{svc: svc} }

// List 返回会话列表。
func (h *SessionHandle) List(c *gin.Context) {
	req, err := binding.ParseQuery[aidto.SessionListReq](c)
	if err != nil {
		aiErrExit(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	page, size := sessionListPaging(req.Page, req.Size)
	rows, total, err := h.svc.ListSessions(c.Request.Context(), req.Keyword,
		sessionStatusOf(req.Status), page, size)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, gin.H{"items": rows, "total": total, "page": page, "size": size})
}

// sessionListPaging 给列表接口补上缺省分页：未提交时按第 1 页、20 条回显。
func sessionListPaging(page, size int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	return page, size
}

// Get 按 id 返回会话详情。
func (h *SessionHandle) Get(c *gin.Context) {
	id, err := bindID(c)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	detail, err := h.svc.GetSession(c.Request.Context(), id, 0)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, detail)
}

// Events 返回会话事件的一页。
func (h *SessionHandle) Events(c *gin.Context) {
	req, err := binding.ParseQuery[aidto.SessionEventsReq](c)
	if err != nil {
		aiErrExit(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	rows, total, err := h.svc.ListEvents(c.Request.Context(), req.ID, req.Page, req.Size, 0)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, gin.H{"items": rows, "total": total})
}

// Append 往会话追加一条事件。
func (h *SessionHandle) Append(c *gin.Context) {
	body, err := binding.ParseJSON[aidto.AppendEventReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	body.UserID = userID(c)
	res, err := h.svc.AppendEvent(c.Request.Context(), *body)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionAppended, res)
}

// Send 往已有会话续写一条消息并等模型回复。
func (h *SessionHandle) Send(c *gin.Context) {
	req, err := binding.ParseForm[aidto.SendMessageReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	req.UserID = userID(c)
	result, err := h.svc.SendMessage(c.Request.Context(), *req)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessMsg(c, facing.Msg{Key: aienums.MsgSessionSent}, result)
}

// Rename 修改会话标题、来源模型或状态。
func (h *SessionHandle) Rename(c *gin.Context) {
	body, err := binding.ParseJSON[aidto.RenameSessionReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	body.UserID = userID(c)
	res, err := h.svc.RenameSession(c.Request.Context(), *body, 0)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionRenamed, res)
}

// Archive 归档会话。
func (h *SessionHandle) Archive(c *gin.Context) {
	body, err := binding.ParseJSON[aidto.RenameSessionReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	archived := int16(aienums.SessionArchived)
	body.Status = &archived
	body.UserID = userID(c)
	res, err := h.svc.RenameSession(c.Request.Context(), *body, 0)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionRenamed, res)
}

// FoldPlan 计算折叠方案。
func (h *SessionHandle) FoldPlan(c *gin.Context) {
	body, err := binding.ParseJSON[aidto.FoldPlanReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	plan, err := h.svc.FoldPlan(c.Request.Context(), *body, 0)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, plan)
}

// Fold 执行折叠。
func (h *SessionHandle) Fold(c *gin.Context) {
	body, err := binding.ParseJSON[aidto.FoldReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	body.UserID = userID(c)
	res, err := h.svc.Fold(c.Request.Context(), *body, 0)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionFolded, res)
}
