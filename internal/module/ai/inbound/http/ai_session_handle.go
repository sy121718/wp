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
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/uispec"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// SessionsPageTemplate 是 AI 会话页的整页模板。
const SessionsPageTemplate = "admin/ai/sessions.html"

// ProvidersPageTemplate 是 AI 模型配置页的整页模板。
const ProvidersPageTemplate = "admin/ai/providers.html"

// OverviewPageTemplate 是 AI 用量概览页模板：统计卡 + Token 趋势，点击跳会话列表并带筛选。
const OverviewPageTemplate = "admin/ai/overview.html"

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
func (h *Handle) SessionsPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	view, err := h.loadSessionsPage(c, "", ownerID, "/admin/ai/sessions", false)
	if err != nil {
		return nil, err
	}

	return view, nil
}

// OverviewPage 渲染 AI 用量概览：只取统计与趋势，列表在会话页。
func (h *Handle) OverviewPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	req, err := binding.Query[aidto.SessionListReq](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}

	ctx := c.Request().Context()
	filter := aiservice.SessionFilter(req, ownerID)
	view := &aidto.SessionListPageResp{Filter: filter, Keyword: filter.Keyword, Status: filter.Status}
	facts := pageview.PageFacts(c)
	view.CSRFToken = facts.CSRFToken

	err = h.attachSessionUsage(ctx, view, filter, ownerID)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return view, nil
}

// ProvidersPage 渲染 AI 模型配置页：供应商与模型目录。
func (h *Handle) ProvidersPage(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	view := &aidto.SessionListPageResp{}
	facts := pageview.PageFacts(c)
	view.CSRFToken = facts.CSRFToken
	view.CanViewModels = pageview.CanAccess(c, "/api/ai/provider/list", "GET")
	view.CanViewSessions = pageview.CanAccess(c, "/api/ai/session/list", "GET")

	err := h.attachProviderCards(ctx, view)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return view, nil
}

// MySessionsPage 渲染当前登录人的会话：服务端强制 CreateBy，查询串里的 user 无效。
func (h *Handle) MySessionsPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, true)
	if err != nil {
		return nil, aiErrFact(err)
	}

	view, err := h.loadSessionsPage(c, "", ownerID, "/admin/my/ai-sessions", true)
	if err != nil {
		return nil, err
	}

	return view, nil
}

// SessionDetailPage 按可信身份读取会话及事件。
func (h *Handle) SessionDetailPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	view, err := h.loadSessionDetailPage(c, ownerID, false)
	if err != nil {
		return nil, err
	}

	return view, nil
}

// MySessionDetailPage 渲染当前登录人的会话详情：服务端强制 CreateBy。
func (h *Handle) MySessionDetailPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, true)
	if err != nil {
		return nil, aiErrFact(err)
	}

	view, err := h.loadSessionDetailPage(c, ownerID, true)
	if err != nil {
		return nil, err
	}

	return view, nil
}

// loadSessionDetailPage 装配独立详情页：只读事实 + 事件时间线 + 返回列表的筛选上下文。
func (h *Handle) loadSessionDetailPage(c *web.Ctx, ownerID int64, mineOnly bool) (*aidto.SessionDetailPageResp, error) {
	req, err := binding.Query[aidto.SessionListReq](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}
	id, idErr := sessionDetailIDOf(req.ID)
	if idErr != nil || id == nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}
	ctx := c.Request().Context()
	filter := aiservice.SessionFilter(req, ownerID)
	detailView := &aidto.SessionListPageResp{}
	if err := h.attachSessionDetail(c, ctx, detailView, id, ownerID); err != nil {
		return nil, aiErrFact(err)
	}
	return &aidto.SessionDetailPageResp{
		Detail:   detailView.Detail,
		Events:   detailView.Events,
		Filter:   filter,
		MineOnly: mineOnly,
	}, nil
}

// loadSessionsPage 是整页装配入口：绑定查询 → 取业务事实。
func (h *Handle) loadSessionsPage(c *web.Ctx, forcedTab string,
	ownerID int64, basePath string, mineOnly bool) (*aidto.SessionListPageResp, error) {
	req, err := binding.Query[aidto.SessionListReq](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}
	ctx := c.Request().Context()
	filter := aiservice.SessionFilter(req, ownerID)
	result, err := h.sessionPort.ListSessionsFiltered(ctx, filter, req.Page, sessionPageSize)
	if err != nil {
		return nil, aiErrFact(err)
	}
	view, err := h.sessionsPageView(c, req, forcedTab, filter, result, ownerID, basePath, mineOnly)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return view, nil
}

// sessionsPageView 把一页业务事实装配成模板契约。
func (h *Handle) sessionsPageView(c *web.Ctx, req *aidto.SessionListReq,
	forcedTab string, filter aidto.SessionQuery, result pagination.Result[aidto.Session],
	ownerID int64, basePath string, mineOnly bool) (*aidto.SessionListPageResp, error) {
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
		return nil, err
	}
	return view, nil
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
func (h *SessionHandle) List(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	req, err := binding.Query[aidto.SessionListReq](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}

	ctx := c.Request().Context()

	result, err := h.svc.ListSessionsFiltered(ctx, aiservice.SessionFilter(req, ownerID), req.Page, req.Size)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return map[string]any{"items": result.Items, "total": result.Total, "page": result.Page, "size": result.Limit}, nil
}

// sessionOwnerID 仅在会话身份一致且为超管时允许跨账号。缓存读取失败降为本人。
func sessionOwnerID(c *web.Ctx, mineOnly bool) (int64, error) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return 0, aienums.Err(aienums.ErrUserRequired)
	}
	if !mineOnly {
		if sess, err := auth.GetUserSession(c.Request().Context(), uid); err == nil && sess != nil && sess.ID == uid && sess.IsAdmin == 1 {
			return 0, nil
		}
	}
	return int64(uid), nil
}

// Get 按 id 返回会话详情。
func (h *SessionHandle) Get(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	id, err := bindID(c)
	if err != nil {
		return nil, aiErrFact(err)
	}

	ctx := c.Request().Context()

	detail, err := h.svc.GetSession(ctx, id, ownerID)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return detail, nil
}

// Events 返回会话事件的一页。
func (h *SessionHandle) Events(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	req, err := binding.Query[aidto.SessionEventsReq](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}

	ctx := c.Request().Context()

	rows, total, err := h.svc.ListEvents(ctx, req.ID, req.Page, req.Size, ownerID)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return map[string]any{"items": rows, "total": total}, nil
}

// Append 往会话追加一条事件。
func (h *SessionHandle) Append(c *web.Ctx) (web.Result, error) {
	body, err := binding.JSON[aidto.AppendEventReq](c)
	if err != nil {
		return nil, err
	}
	body.UserID = userID(c)
	res, err := h.svc.AppendEvent(c.Request().Context(), *body)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return web.OKMsg(aienums.MsgSessionAppended, res), nil
}

// Send 往已有会话续写一条消息并等模型回复。
func (h *SessionHandle) Send(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[aidto.SendMessageReq](c)
	if err != nil {
		return nil, err
	}
	req.UserID = userID(c)
	result, err := h.svc.SendMessage(c.Request().Context(), *req)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return web.OKMsg(aienums.MsgSessionSent, result), nil
}

// Rename 修改会话标题、来源模型或状态。
func (h *SessionHandle) Rename(c *web.Ctx) (web.Result, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	body, err := binding.JSON[aidto.RenameSessionReq](c)
	if err != nil {
		return nil, err
	}
	body.UserID = userID(c)
	res, err := h.svc.RenameSession(c.Request().Context(), *body, ownerID)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return web.OKMsg(aienums.MsgSessionRenamed, res), nil
}

// Archive 归档会话。
func (h *SessionHandle) Archive(c *web.Ctx) (web.Result, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	body, err := binding.JSON[aidto.RenameSessionReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ArchiveSession(c.Request().Context(), body.ID, body.Version, userID(c), ownerID)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return web.OKMsg(aienums.MsgSessionRenamed, res), nil
}

// FoldPlan 计算折叠方案。
func (h *SessionHandle) FoldPlan(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	body, err := binding.JSON[aidto.FoldPlanReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	plan, err := h.svc.FoldPlan(ctx, *body, ownerID)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return plan, nil
}

// Fold 执行折叠。
func (h *SessionHandle) Fold(c *web.Ctx) (web.Result, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, aiErrFact(err)
	}

	body, err := binding.JSON[aidto.FoldReq](c)
	if err != nil {
		return nil, err
	}
	body.UserID = userID(c)
	res, err := h.svc.Fold(c.Request().Context(), *body, ownerID)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return web.OKMsg(aienums.MsgSessionFolded, res), nil
}
