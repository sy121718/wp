package l10nhttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go_wp/internal/middleware/builtin"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/realtime"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// AIProgressTemplate 是 AI 预译进度片段：按状态计数 + 失败原因 + 最早开始时刻。
const AIProgressTemplate = "admin/l10n/components/ai_progress.html"

// errNoProgressIdentity 表示请求上下文里没有可信的实时身份（会话或工程）。
// 文本只进 SSE 的 401 响应体，不进任何界面（realtime 的 SSE handler 有自己固定的提示语）。
var errNoProgressIdentity = errors.New("l10n progress: no trusted identity")

// progressHandle 是 AI 预译进度的只读出口与实时通道。
//
// 不复用 Handle：进度读口只需要「服务 + 工程读口 + 广播中心」，
// 且 ScopeOf 的工程身份必须来自服务端读口，不与页面的工程下拉共用入参。
type progressHandle struct {
	svc      *l10nservice.Service
	projects func(ctx context.Context, explicit string) (string, error)
	hub      *realtime.Hub
}

func newProgressHandle(svc *l10nservice.Service, projects func(context.Context, string) (string, error),
	hub *realtime.Hub) *progressHandle {
	return &progressHandle{svc: svc, projects: projects, hub: hub}
}

// aiProgressReq 只承载工程号：工程隔离由 ResolveProjectID 的 Exists 校验与
// 下游 rls.InProjectScopeTx 承担，与后台其它页面同一口径。
type aiProgressReq struct {
	ProjectID string `form:"projectId"`
}

// aiProgressView 是进度片段的渲染事实（状态行顺序由 service 定，模板不排序）。
type aiProgressView struct {
	Total    int
	Finished int
	Percent  int
	Rows     []l10nservice.AIProgressRow
	Failed   []l10nservice.AIProgressError
	Oldest   *time.Time
	// HasOldest 让模板只判布尔，不对指针取真值。
	HasOldest bool
}

// AIProgressPanel 返回进度片段；页面首屏加载与轮询降级走同一个出口。
func (h *progressHandle) AIProgressPanel(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseQuery[aiProgressReq](c)
	if err != nil {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, err)
		return
	}
	projectID, err := h.projects(c.Request().Context(), req.ProjectID)
	if err != nil || projectID == "" {
		view.FailStatus(c, http.StatusBadRequest, translationErrScene, errNoProgressIdentity)
		return
	}
	progress, err := h.svc.Progress(c.Request().Context(), projectID)
	if err != nil {
		view.FailStatus(c, http.StatusInternalServerError, translationErrScene, err)
		return
	}
	view.RenderFragment(c, AIProgressTemplate, aiProgressView{
		Total: progress.Total, Finished: progress.Finished, Percent: progress.Percent,
		Rows: progress.Rows, Failed: progress.Failed, Oldest: progress.Oldest,
		HasOldest: progress.Oldest != nil,
	})
}

// AIProgressStream 是 SSE 端点：帧体是进度快照，前端进度条只读 percent。
//
// 身份由 scopeOf 从可信请求上下文取；频道固定，工程命名空间由 Scope.ProjectID 补。
func (h *progressHandle) AIProgressStream(c *web.Ctx) web.Result {
	stream := realtime.NewSSEHandler(realtime.StreamConfig{
		Hub:       h.hub,
		ScopeOf: func(r *http.Request) (realtime.Scope, error) {
			return h.scopeOf(c, r.URL.Query().Get("projectId"))
		},
		ChannelOf: func(*http.Request) (string, error) { return l10nservice.AIProgressChannel, nil },
		Heartbeat: realtime.DefaultHeartbeat,
	})
	stream.ServeHTTP(c.Writer(), c.Request())
	return nil
}

// scopeOf 组装实时通道身份。
//
// 用户来自会话中间件写入的请求上下文，工程来自服务端工程读口——
// 都不读 query 参数：工程号是身份，不是客户端可选的入参。
func (h *progressHandle) scopeOf(c *web.Ctx, explicitProjectID string) (realtime.Scope, error) {
	userID := builtin.CurrentUserIDText(c)
	if userID == "" {
		return realtime.Scope{}, errNoProgressIdentity
	}
	projectID, err := h.projects(c.Request().Context(), explicitProjectID)
	if err != nil || projectID == "" {
		return realtime.Scope{}, errNoProgressIdentity
	}
	return realtime.Scope{ProjectID: projectID, UserID: userID}, nil
}
