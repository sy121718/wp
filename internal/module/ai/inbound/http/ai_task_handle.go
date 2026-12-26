package aihttp

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"
	aidto "go_wp/internal/module/ai/dto"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

type aiTaskHandle struct {
	tasks *aiservice.TaskService
}

func (h *aiTaskHandle) Create(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	req, err := binding.JSON[aidto.TaskCreateReq](c)
	if err != nil {
		return nil, err
	}
	return h.tasks.CreateWorkbenchTask(c.Request().Context(), uid, req)
}

func (h *aiTaskHandle) List(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	q, err := binding.Query[aidto.TaskListQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.tasks.ListWithCounts(c.Request().Context(), uid, strings.TrimSpace(q.ProjectID), strings.TrimSpace(q.SiteID), strings.TrimSpace(q.Status), strings.TrimSpace(q.Archived), q.Limit)
}

func (h *aiTaskHandle) Archive(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	req, err := binding.JSON[aidto.TaskArchiveReq](c)
	if err != nil {
		return nil, err
	}
	archived := true
	if req != nil && req.Archived != nil {
		archived = *req.Archived
	}
	return h.tasks.SetArchived(c.Request().Context(), uid, c.Param("id"), archived)
}

func (h *aiTaskHandle) Get(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	return h.tasks.Get(c.Request().Context(), uid, c.Param("id"))
}

func (h *aiTaskHandle) Control(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	req, err := binding.JSON[aidto.TaskControlReq](c)
	if err != nil {
		return nil, err
	}
	return h.tasks.Control(c.Request().Context(), uid, c.Param("id"), req)
}

func (h *aiTaskHandle) SideQuestion(c *web.Ctx) (any, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	req, err := binding.JSON[aidto.TaskSideQuestionReq](c)
	if err != nil {
		return nil, err
	}
	return h.tasks.SideQuestion(c.Request().Context(), uid, c.Param("id"), req)
}

func (h *aiTaskHandle) Metrics(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.TaskMetricsQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.tasks.Metrics(c.Request().Context(), q.ProjectID, q.SiteID)
}

// EventsStream 输出单调序号事件流（支持 Last-Event-ID / afterSeq 断点补发与 snapshot 重载，T06）。
func (h *aiTaskHandle) EventsStream(c *web.Ctx) (web.Result, error) {
	uid := int64(builtin.CurrentUserID(c))
	if uid <= 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidToken), http.StatusUnauthorized)
	}
	q, err := binding.Query[aidto.TaskEventsQueryReq](c)
	if err != nil {
		return nil, err
	}
	taskID := strings.TrimSpace(c.Param("id"))
	task, err := h.tasks.Get(c.Request().Context(), uid, taskID)
	if err != nil {
		return nil, err
	}
	afterSeq := q.AfterSeq
	if afterRaw := strings.TrimSpace(c.GetHeader("Last-Event-ID")); afterRaw != "" {
		if parsed, perr := strconv.ParseInt(afterRaw, 10, 64); perr == nil {
			afterSeq = parsed
		}
	}

	events, err := h.tasks.EventsAfter(c.Request().Context(), uid, taskID, afterSeq, 100)
	if err != nil {
		return nil, err
	}

	c.SetHeader("Content-Type", "text/event-stream")
	c.SetHeader("Cache-Control", "no-cache")
	c.SetHeader("X-Accel-Buffering", "no")
	w := c.Writer()
	flusher, _ := w.(http.Flusher)

	// 如果客户端游标过旧（如事件已被清理或大于当前最新 seq），下发 snapshot 重载当前真实状态。
	if afterSeq > task.NextSeq || (len(events) > 0 && afterSeq > 0 && events[0].Seq > afterSeq+1) {
		snap, _ := json.Marshal(map[string]any{"reason": "cursor_gap", "task": task})
		_, _ = fmt.Fprintf(w, "id: %d\nevent: snapshot\ndata: %s\n\n", task.NextSeq-1, string(snap))
	} else {
		for _, ev := range events {
			raw, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Kind, string(raw))
		}
	}
	if flusher != nil {
		flusher.Flush()
	}
	// 短等待心跳保持连接整洁收口（非阻塞长连可由客户端按 Last-Event-ID 续传）。
	if q.Stream == "1" {
		select {
		case <-c.Request().Context().Done():
		case <-time.After(50 * time.Millisecond):
		}
	}
	return nil, nil
}
