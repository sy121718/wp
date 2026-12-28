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
	"go_wp/pkg/uispec"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

const sessionDetailEventSize = 50

// providerLister 是供应商配置页的读取端口。
type providerLister interface {
	ListProviders(ctx context.Context) ([]aidto.Provider, error)
}

// sessionServicePort 是会话页对会话服务的最小依赖面。
//
// 与 contract.AIService 分开：那是给 /api 用的全集，页面只要读视图。
type sessionServicePort interface {
	aiservice.SessionListReader
	SessionUsageOf(ctx context.Context, f aidto.SessionQuery) (aidto.SessionUsage, error)
	SessionTrend(ctx context.Context, f aidto.SessionQuery, trendDays int) (aidto.SessionTrend, error)
	GetSession(ctx context.Context, id int64, ownerID int64) (*aidto.SessionDetail, error)
	ListEvents(ctx context.Context, sessionID int64, page, size int, ownerID int64) ([]aidto.SessionEventItem, int64, error)
	AppendEvent(ctx context.Context, req aidto.AppendEventReq) (*aidto.AppendEventResult, error)
	RenameSession(ctx context.Context, req aidto.RenameSessionReq, ownerID int64) (*aidto.Session, error)
	Fold(ctx context.Context, req aidto.FoldReq, ownerID int64) (*aidto.FoldResult, error)
	FoldPlan(ctx context.Context, req aidto.FoldPlanReq, ownerID int64) (*aidto.FoldPlanResult, error)
	SendMessage(ctx context.Context, req aidto.SendMessageReq) (*aidto.SendMessageResult, error)
}

// Handle 是「AI 会话」页的读视图。
// SessionsPage 渲染会话列表页。
func (h *Handle) SessionsPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	return h.loadSessionsPage(c, ownerID, false)
}

// OverviewPage 渲染 AI 用量概览：只取统计与趋势，列表在会话页。
func (h *Handle) OverviewPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	req, err := binding.Query[aidto.SessionListReq](c)
	if err != nil {
		return nil, err
	}

	filter := aiservice.SessionFilter(req, ownerID)
	usage, err := h.sessionPort.SessionUsageOf(c.Context(), filter)
	if err != nil {
		return nil, err
	}
	trend, err := h.sessionPort.SessionTrend(c.Context(), filter, 30)
	if err != nil {
		return nil, err
	}
	return &aidto.SessionOverviewPageResp{Filter: filter, Usage: usage, Trend: trend}, nil
}

// ProvidersPage 仅模型配置页读取供应商目录。
func (h *Handle) ProvidersPage(c *web.Ctx) (any, error) {
	list, err := h.providers.ListProviders(c.Context())
	if err != nil {
		return nil, err
	}
	data := &aidto.ProvidersPageResp{Presets: aiservice.BuiltinPresets(), ProtocolOptions: aienums.ProtocolOptions, ProviderCards: make([]aidto.ProviderCardResp, len(list))}
	for i, provider := range list {
		data.ProviderCards[i] = cardData(provider)
	}
	return data, nil
}

// MySessionsPage 渲染当前登录人的会话：服务端强制 CreateBy，查询串里的 user 无效。
func (h *Handle) MySessionsPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, true)
	if err != nil {
		return nil, err
	}

	return h.loadSessionsPage(c, ownerID, true)
}

// SessionDetailPage 按可信身份读取会话及事件。
func (h *Handle) SessionDetailPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	return h.loadSessionDetailPage(c, ownerID, false)
}

// MySessionDetailPage 渲染当前登录人的会话详情：服务端强制 CreateBy。
func (h *Handle) MySessionDetailPage(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, true)
	if err != nil {
		return nil, err
	}

	return h.loadSessionDetailPage(c, ownerID, true)
}

// loadSessionDetailPage 装配独立详情页：只读事实 + 事件时间线 + 返回列表的筛选上下文。
func (h *Handle) loadSessionDetailPage(c *web.Ctx, ownerID int64, mineOnly bool) (*aidto.SessionDetailPageResp, error) {
	req, err := binding.Query[aidto.SessionListReq](c)
	if err != nil {
		return nil, err
	}
	id, err := strconv.ParseInt(strings.TrimSpace(req.ID), 10, 64)
	if err != nil || id <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	detail, err := h.sessionPort.GetSession(c.Context(), id, ownerID)
	if err != nil {
		return nil, err
	}
	events, _, err := h.sessionPort.ListEvents(c.Context(), id, 1, sessionDetailEventSize, ownerID)
	if err != nil {
		return nil, err
	}
	return &aidto.SessionDetailPageResp{Detail: detail, Events: sessionEventRows(events), Filter: aiservice.SessionFilter(req, ownerID), MineOnly: mineOnly}, nil
}

func (h *Handle) loadSessionsPage(c *web.Ctx, ownerID int64, mineOnly bool) (*aidto.SessionListPageResp, error) {
	req, err := binding.Query[aidto.SessionListReq](c)
	if err != nil {
		return nil, err
	}
	return aiservice.SessionListPage(c.Context(), h.sessionPort, req, ownerID, mineOnly)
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

// sessionOwnerID 仅在会话身份一致且为超管时允许跨账号。缓存读取失败降为本人。
func sessionOwnerID(c *web.Ctx, mineOnly bool) (int64, error) {
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return 0, aienums.Err(aienums.ErrUserRequired)
	}
	if !mineOnly {
		if sess, err := auth.GetUserSession(c.Context(), uid); err == nil && sess != nil && sess.ID == uid && sess.IsAdmin == 1 {
			return 0, nil
		}
	}
	return int64(uid), nil
}

// Get 按 id 返回会话详情。
func (h *SessionHandle) Get(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	q, err := binding.Query[aidto.IDQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.GetSession(c.Context(), q.ID, ownerID)
}

// Events 返回会话事件的一页。
func (h *SessionHandle) Events(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	req, err := binding.Query[aidto.SessionEventsReq](c)
	if err != nil {
		return nil, err
	}

	rows, total, err := h.svc.ListEvents(c.Context(), req.ID, req.Page, req.Size, ownerID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"items": rows, "total": total}, nil
}

// Append 往会话追加一条事件。
func (h *SessionHandle) Append(c *web.Ctx) (any, error) {
	body, err := binding.JSON[aidto.AppendEventReq](c)
	if err != nil {
		return nil, err
	}
	body.UserID = userID(c)
	return h.svc.AppendEvent(c.Context(), *body)
}

// Send 往已有会话续写一条消息并等模型回复。
func (h *SessionHandle) Send(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.SendMessageReq](c)
	if err != nil {
		return nil, err
	}
	req.UserID = userID(c)
	return h.svc.SendMessage(c.Context(), *req)
}

// Rename 修改会话标题、来源模型或状态。
func (h *SessionHandle) Rename(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	body, err := binding.JSON[aidto.RenameSessionReq](c)
	if err != nil {
		return nil, err
	}
	body.UserID = userID(c)
	return h.svc.RenameSession(c.Context(), *body, ownerID)
}

// Archive 归档会话。
func (h *SessionHandle) Archive(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	body, err := binding.JSON[aidto.RenameSessionReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ArchiveSession(c.Context(), body.ID, body.Version, userID(c), ownerID)
}

// FoldPlan 计算折叠方案。
func (h *SessionHandle) FoldPlan(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	body, err := binding.JSON[aidto.FoldPlanReq](c)
	if err != nil {
		return nil, err
	}

	return h.svc.FoldPlan(c.Context(), *body, ownerID)
}

// Fold 执行折叠。
func (h *SessionHandle) Fold(c *web.Ctx) (any, error) {
	ownerID, err := sessionOwnerID(c, false)
	if err != nil {
		return nil, err
	}

	body, err := binding.JSON[aidto.FoldReq](c)
	if err != nil {
		return nil, err
	}
	body.UserID = userID(c)
	return h.svc.Fold(c.Context(), *body, ownerID)
}
