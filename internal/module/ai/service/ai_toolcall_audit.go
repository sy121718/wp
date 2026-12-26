package aiservice

import (
	"context"
	"strings"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
)

const (
	// ToolCallPageSizeDefault / ToolCallPageSizeMax 是审计列表的页大小档位。
	ToolCallPageSizeDefault = pagination.DefaultPageSize
	ToolCallPageSizeMax     = 100

	toolCallToolNameMaxLen = 64
)

// ErrToolCallUserRequired 表示没有可信身份：审计只能看自己的流水，缺身份一律拒绝。
var ErrToolCallUserRequired = aienums.Err(aienums.ErrUserRequired)

// ToolCallLogReader 是工具调用审计所需的只读端口。
//
// 实现必须按 filter.UserID 强制过滤；本端口不提供「查全部」的形态。
type ToolCallLogReader interface {
	ListPage(ctx context.Context, f aimodel.ToolCallLogFilter, resolve pagination.Range) ([]aimodel.AIToolCallLogEntity, int64, error)
}

// ToolCallsOf 返回当前用户的一页工具调用流水。
//
// 身份只从调用方传入的可信 user id 来（controller 取认证上下文）；筛选结构里没有
// user_id 字段，模型层仍按 UserID 强制过滤 —— 两处都过滤，缺一处就等于把别人的
// 流水交出去。错误沿用 ai 域已声明的 key，页面与 JSON 出口因此拿到真实状态码。
func (s *SessionService) ToolCallsOf(ctx context.Context, userID int64, q aidto.ToolCallQuery,
	page, size int) (pagination.Result[aidto.ToolCallRow], error) {
	// userID = 0 仅用于超管全站审计，其他查询按可信身份限定本人。
	if s == nil || s.toolLog == nil {
		return pagination.Result[aidto.ToolCallRow]{}, aienums.Err(aienums.ErrInternal)
	}
	paging := pagination.NormalizePaging(page, size, ToolCallPageSizeDefault, ToolCallPageSizeMax)
	filter, err := toolCallFilterOf(userID, q)
	if err != nil {
		return pagination.Result[aidto.ToolCallRow]{}, err
	}
	rows, total, err := s.toolLog.ListPage(ctx, filter, pagination.ByPage(paging.Page, paging.Size))
	if err != nil {
		return pagination.Result[aidto.ToolCallRow]{}, err
	}
	out := make([]aidto.ToolCallRow, 0, len(rows))
	for i := range rows {
		out = append(out, toolCallRowOf(&rows[i]))
	}
	return pagination.NewResult(out, total, paging.Page, paging.Size), nil
}

// toolCallFilterOf 校验并归一筛选条件；非法输入按参数错拒绝，不静默退回「全部」。
func toolCallFilterOf(userID int64, q aidto.ToolCallQuery) (aimodel.ToolCallLogFilter, error) {
	if userID < 0 {
		return aimodel.ToolCallLogFilter{}, ErrToolCallUserRequired
	}
	f := aimodel.ToolCallLogFilter{UserID: userID}

	if tool := strings.TrimSpace(q.Tool); tool != "" {
		if len(tool) > toolCallToolNameMaxLen || !validToolName(tool) {
			return aimodel.ToolCallLogFilter{}, aienums.Err(aienums.ErrInvalidParam)
		}
		f.Tool = tool
	}

	statuses := utils.MergeTrimmed(q.Status, q.Statuses)
	for _, st := range statuses {
		if !aienums.IsValidToolCallStatus(aienums.ToolCallStatus(st)) {
			return aimodel.ToolCallLogFilter{}, aienums.Err(aienums.ErrInvalidParam)
		}
	}
	f.Statuses = statuses
	if len(statuses) == 1 {
		f.Status = statuses[0]
	}

	if q.Session < 0 {
		return aimodel.ToolCallLogFilter{}, aienums.Err(aienums.ErrInvalidParam)
	}
	f.SessionID = q.Session

	from, err := toolCallDate(q.From)
	if err != nil {
		return aimodel.ToolCallLogFilter{}, err
	}
	to, err := toolCallDate(q.To)
	if err != nil {
		return aimodel.ToolCallLogFilter{}, err
	}
	f.From = from
	if !to.IsZero() {
		// 结束日期按**含当天**理解：界面上选到某天，就该包含那天的全部流水。
		f.To = to.AddDate(0, 0, 1)
	}
	if !f.From.IsZero() && !f.To.IsZero() && !f.From.Before(f.To) {
		return aimodel.ToolCallLogFilter{}, aienums.Err(aienums.ErrInvalidParam)
	}
	return f, nil
}

// toolCallDate 按**站点时区**解释日期：筛选区间要和页面展示的时间一致，
// 进程时区与站点时区不同时（容器 UTC、站点东八区）按 time.Local 解析会整整错一天。
func toolCallDate(raw string) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return time.Time{}, nil
	}
	at, err := sitetz.ParseDay(raw)
	if err != nil {
		return time.Time{}, aienums.Err(aienums.ErrInvalidParam)
	}
	return at, nil
}

func validToolName(name string) bool {
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-' || r == '.' || r == ':':
		default:
			return false
		}
	}
	return name != ""
}

func toolCallRowOf(e *aimodel.AIToolCallLogEntity) aidto.ToolCallRow {
	return aidto.ToolCallRow{
		ID:               e.ID,
		SessionID:        e.SessionID,
		ToolName:         e.ToolName,
		Status:           e.Status,
		LatencyMs:        e.LatencyMs,
		ResultLen:        e.ResultLen,
		Truncated:        e.Truncated,
		ArgumentsSummary: e.ArgumentsSummary,
		ResultSummary:    e.ResultSummary,
		CreateTime:       utils.NewJSONTime(e.CreateTime),
	}
}

// ToolCallFilter 把绑定结构转成服务层筛选事实；身份不在其中。
func ToolCallFilter(req *aidto.ToolCallListReq) (aidto.ToolCallQuery, bool) {
	statuses := utils.MergeTrimmed(req.Status, req.Statuses)
	single := ""
	if len(statuses) == 1 {
		single = statuses[0]
	}
	q := aidto.ToolCallQuery{
		Tool:     strings.TrimSpace(req.Tool),
		Status:   single,
		Statuses: statuses,
		Session:  req.Session,
		From:     strings.TrimSpace(req.From),
		To:       strings.TrimSpace(req.To),
	}

	return q, q.From != "" || q.To != "" || q.Tool != "" || len(q.Statuses) > 0 || q.Session > 0
}
