package aihttp

import (
	"context"

	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/uispec"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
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
	ListSessionsFiltered(ctx context.Context, f aidto.SessionQuery, page, size int) (pagination.Result[aidto.Session], error)
	SessionModelUsageOf(ctx context.Context, sessionIDs []int64) (map[int64][]aidto.SessionModelUsage, error)
	SessionCallsOf(ctx context.Context, sessionIDs []int64) (map[int64]aidto.SessionCalls, error)
	SessionUsageOf(ctx context.Context, f aidto.SessionQuery) (aidto.SessionUsage, error)
	SessionTrend(ctx context.Context, f aidto.SessionQuery, trendDays int) (aidto.SessionTrend, error)
	SessionFilterOptions(ctx context.Context, ownerID int64) (aidto.SessionFilterOptions, error)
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

// Handle 是「AI 会话」页的读视图。
// SessionsPage 渲染会话列表页。
func (h *Handle) SessionsPage(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	h.renderSessionsPage(c, "", ownerID, "/admin/ai/sessions", false)
}

// OverviewPage 渲染 AI 用量概览：只取统计与趋势，列表在会话页。
func (h *Handle) OverviewPage(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	req, err := binding.ParseQuery[aidto.SessionListReq](c)
	if err != nil {
		aiPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	filter := aiservice.SessionFilter(req, ownerID)
	view := &aidto.SessionListPageResp{Filter: filter, Keyword: filter.Keyword, Status: filter.Status}
	facts := pageview.PageFacts(c)
	view.CSRFToken = facts.CSRFToken
	if err := h.attachSessionUsage(c.Request().Context(), view, filter, ownerID); err != nil {
		aiPageFail(c, err)
		return
	}
	pageview.RenderPage(c, OverviewPageTemplate, view)
}

// ProvidersPage 渲染 AI 模型配置页：供应商与模型目录。
func (h *Handle) ProvidersPage(c *web.Ctx) {
	ctx := c.Request().Context()
	view := &aidto.SessionListPageResp{}
	facts := pageview.PageFacts(c)
	view.CSRFToken = facts.CSRFToken
	view.CanViewModels = pageview.CanAccess(c, "/api/ai/provider/list", "GET")
	view.CanViewSessions = pageview.CanAccess(c, "/api/ai/session/list", "GET")
	if err := h.attachProviderCards(ctx, view); err != nil {
		aiPageFail(c, err)
		return
	}
	pageview.RenderPage(c, ProvidersPageTemplate, view)
}

// MySessionsPage 渲染当前登录人的会话：服务端强制 CreateBy，查询串里的 user 无效。
func (h *Handle) MySessionsPage(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, true)
	if !ok {
		return
	}

	h.renderSessionsPage(c, "", ownerID, "/admin/my/ai-sessions", true)
}

// SessionDetailPage 按可信身份读取会话及事件。
func (h *Handle) SessionDetailPage(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	h.renderSessionDetailPage(c, ownerID, false)
}

// MySessionDetailPage 渲染当前登录人的会话详情：服务端强制 CreateBy。
func (h *Handle) MySessionDetailPage(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, true)
	if !ok {
		return
	}

	h.renderSessionDetailPage(c, ownerID, true)
}

// renderSessionDetailPage 装配独立详情页：只读事实 + 事件时间线 + 返回列表的筛选上下文。
func (h *Handle) renderSessionDetailPage(c *web.Ctx, ownerID int64, mineOnly bool) {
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
	ctx := c.Request().Context()
	filter := aiservice.SessionFilter(req, ownerID)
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
func (h *Handle) renderSessionsPage(c *web.Ctx, forcedTab string,
	ownerID int64, basePath string, mineOnly bool) {
	req, err := binding.ParseQuery[aidto.SessionListReq](c)
	if err != nil {
		aiPageFail(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	ctx := c.Request().Context()
	filter := aiservice.SessionFilter(req, ownerID)
	result, err := h.sessionPort.ListSessionsFiltered(ctx, filter, req.Page, sessionPageSize)
	if err != nil {
		aiPageFail(c, err)
		return
	}
	view := h.sessionsPageView(c, req, forcedTab, filter, result, ownerID, basePath, mineOnly)
	if view == nil {
		return
	}
	pageview.RenderPage(c, SessionsPageTemplate, view)
}

// sessionsPageView 把一页业务事实装配成模板契约；失败时已写出口并返回 nil。
func (h *Handle) sessionsPageView(c *web.Ctx, req *aidto.SessionListReq,
	forcedTab string, filter aidto.SessionQuery, result pagination.Result[aidto.Session],
	ownerID int64, basePath string, mineOnly bool) *aidto.SessionListPageResp {
	ctx := c.Request().Context()
	canModels := pageview.CanAccess(c, "/api/ai/provider/list", "GET")
	canSessions := pageview.CanAccess(c, "/api/ai/session/list", "GET")
	if mineOnly {
		canModels = false
		canSessions = true
	}
	tab := sessionTabFor(req.Tab, forcedTab, canModels, canSessions)

	view := &aidto.SessionListPageResp{
		Page: result.Page, PageSize: result.Limit, Pagination: result.Paging(),
		Filter:  filter,
		Keyword: filter.Keyword,
		Status:  filter.Status,
		Tab:     tab,

		IsModels:       tab == sessionTabModels,
		MineOnly:       mineOnly,
		SessionsAction: basePath,

		CanViewModels:   canModels,
		CanViewSessions: canSessions,
	}
	if err := h.attachSessionsBlocks(c, ctx, view, result.Items, result.Total, filter, ownerID); err != nil {
		aiPageFail(c, err)
		return nil
	}
	return view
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

// attachSessionsBlocks 逐块补齐列表页事实；任一步失败都交回调用方统一出口。
func (h *Handle) attachSessionsBlocks(c *web.Ctx, ctx context.Context,
	v *aidto.SessionListPageResp, rows []aidto.Session, total int64,
	filter aidto.SessionQuery, ownerID int64) error {
	v.Rows = h.sessionRows(ctx, rows)
	v.Total = total

	facts := pageview.PageFacts(c)
	v.CSRFToken = facts.CSRFToken

	if err := h.attachSessionUsage(ctx, v, filter, ownerID); err != nil {
		return err
	}
	if err := h.attachProviderCards(ctx, v); err != nil {
		return err
	}
	return nil
}

func (h *Handle) sessionRows(ctx context.Context, rows []aidto.Session) []aidto.SessionRowResp {
	out := make([]aidto.SessionRowResp, 0, len(rows))
	if len(rows) == 0 {
		return out
	}
	ids := make([]int64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	usage, err := h.sessionPort.SessionModelUsageOf(ctx, ids)
	if err != nil {
		usage = map[int64][]aidto.SessionModelUsage{}
	}
	calls, cerr := h.sessionPort.SessionCallsOf(ctx, ids)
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

func (h *Handle) attachSessionUsage(ctx context.Context, v *aidto.SessionListPageResp, filter aidto.SessionQuery, ownerID int64) error {
	usage, err := h.sessionPort.SessionUsageOf(ctx, filter)
	if err != nil {
		return err
	}
	v.Usage = usage

	trend, terr := h.sessionPort.SessionTrend(ctx, filter, sessionTrendDays)
	if terr != nil {
		return terr
	}
	v.Trend = trend

	opts, oerr := h.sessionPort.SessionFilterOptions(ctx, ownerID)
	if oerr != nil {
		return oerr
	}
	v.FilterOptions = opts
	return nil
}

func (h *Handle) attachProviderCards(ctx context.Context, v *aidto.SessionListPageResp) error {
	v.Presets = aiservice.BuiltinPresets()
	v.BuiltinKeys = aiservice.BuiltinProviderKeys()
	v.ProtocolOptions = aienums.ProtocolOptions
	v.ProviderCards = []any{}
	return h.attachProviders(ctx, v, true)
}

func (h *Handle) attachProviders(ctx context.Context, v *aidto.SessionListPageResp, withCards bool) error {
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
			CSRFToken: v.CSRFToken,
		}, list[i], aiservice.BuiltinBaseURL(list[i].ProviderKey))))
	}
	v.ProviderCards = cards
	return nil
}

// attachSessionDetail 按查询串里的 id 装配会话详情区块；没有 id 就跳过。
func (h *Handle) attachSessionDetail(c *web.Ctx, ctx context.Context,
	v *aidto.SessionListPageResp, detailID *int64, ownerID int64) error {
	if detailID == nil {
		return nil
	}
	id := *detailID
	if id <= 0 {
		return aienums.Err(aienums.ErrInvalidParam)
	}

	detail, err := h.sessionPort.GetSession(ctx, id, ownerID)
	if err != nil {
		return err
	}
	v.Detail = detail
	v.DetailID = id

	events, _, err := h.sessionPort.ListEvents(ctx, id, 1, sessionDetailEventSize, ownerID)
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
			Views:    utils.AnySlice(views),
			HasViews: len(views) > 0,
			At:       e.CreateTime,

			ViewsCtx: &aidto.FabViewsCtx{Views: utils.AnySlice(views)},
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

// SessionHandle 是会话的 JSON 读写入口。
type SessionHandle struct{ svc *aiservice.SessionService }

// NewSessionHandle 构造会话 JSON 控制器。
func NewSessionHandle(svc *aiservice.SessionService) *SessionHandle { return &SessionHandle{svc: svc} }

// List 返回会话列表。
func (h *SessionHandle) List(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	req, err := binding.ParseQuery[aidto.SessionListReq](c)
	if err != nil {
		aiErrExit(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	result, err := h.svc.ListSessionsFiltered(c.Request().Context(), aiservice.SessionFilter(req, ownerID), req.Page, req.Size)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, map[string]any{"items": result.Items, "total": result.Total, "page": result.Page, "size": result.Limit})
}

// sessionOwnerID 仅在会话身份一致且为超管时允许跨账号。缓存读取失败降为本人。
func sessionOwnerID(c *web.Ctx, mineOnly bool) (int64, bool) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		aiErrExit(c, aienums.Err(aienums.ErrUserRequired))
		return 0, false
	}
	if !mineOnly {
		if sess, err := auth.GetUserSession(c.Request().Context(), uid); err == nil && sess != nil && sess.ID == uid && sess.IsAdmin == 1 {
			return 0, true
		}
	}
	return int64(uid), true
}

// Get 按 id 返回会话详情。
func (h *SessionHandle) Get(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	id, err := bindID(c)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	detail, err := h.svc.GetSession(c.Request().Context(), id, ownerID)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, detail)
}

// Events 返回会话事件的一页。
func (h *SessionHandle) Events(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	req, err := binding.ParseQuery[aidto.SessionEventsReq](c)
	if err != nil {
		aiErrExit(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	rows, total, err := h.svc.ListEvents(c.Request().Context(), req.ID, req.Page, req.Size, ownerID)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, map[string]any{"items": rows, "total": total})
}

// Append 往会话追加一条事件。
func (h *SessionHandle) Append(c *web.Ctx) {
	body, err := binding.ParseJSON[aidto.AppendEventReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	body.UserID = userID(c)
	res, err := h.svc.AppendEvent(c.Request().Context(), *body)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionAppended, res)
}

// Send 往已有会话续写一条消息并等模型回复。
func (h *SessionHandle) Send(c *web.Ctx) {
	req, err := binding.ParseForm[aidto.SendMessageReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	req.UserID = userID(c)
	result, err := h.svc.SendMessage(c.Request().Context(), *req)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessMsg(c, facing.Msg{Key: aienums.MsgSessionSent}, result)
}

// Rename 修改会话标题、来源模型或状态。
func (h *SessionHandle) Rename(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	body, err := binding.ParseJSON[aidto.RenameSessionReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	body.UserID = userID(c)
	res, err := h.svc.RenameSession(c.Request().Context(), *body, ownerID)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionRenamed, res)
}

// Archive 归档会话。
func (h *SessionHandle) Archive(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	body, err := binding.ParseJSON[aidto.RenameSessionReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	res, err := h.svc.ArchiveSession(c.Request().Context(), body.ID, body.Version, userID(c), ownerID)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionRenamed, res)
}

// FoldPlan 计算折叠方案。
func (h *SessionHandle) FoldPlan(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	body, err := binding.ParseJSON[aidto.FoldPlanReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	plan, err := h.svc.FoldPlan(c.Request().Context(), *body, ownerID)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, plan)
}

// Fold 执行折叠。
func (h *SessionHandle) Fold(c *web.Ctx) {
	ownerID, ok := sessionOwnerID(c, false)
	if !ok {
		return
	}

	body, err := binding.ParseJSON[aidto.FoldReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	body.UserID = userID(c)
	res, err := h.svc.Fold(c.Request().Context(), *body, ownerID)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgSessionFolded, res)
}
