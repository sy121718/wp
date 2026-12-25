package aiservice

import (
	"context"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/cache"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"
	"time"
)

// 只复用已完成轮次的消息结构，绝不缓存业务查询的回答或跳过工具鉴权。
// 当前轮的图片、附件、记忆及团队建议不进入短时前缀。
type prefixKey struct {
	user, session                                int64
	project, site, provider, model, mode, effort string
}
type wirePrefix struct {
	end      int64
	messages []aidto.ChatMessage
}

func newPrefixes() *cache.LocalCache[prefixKey, wirePrefix] {
	return cache.NewLocalCache(cache.LocalOptions[prefixKey, wirePrefix]{Capacity: 32, TTL: 10 * time.Minute})
}
func prefixIdentity(ctx context.Context, req aidto.SendMessageReq, session int64, items []aidto.SessionItem) (prefixKey, bool) {
	scope, _ := ctx.Value(overviewKey{}).(overviewScope)
	if session <= 0 || req.UserID <= 0 || !strings.Contains(strings.ToLower(req.Model), "deepseek") || len(req.Images) != 0 || req.TurnAdvice != "" || len(items) == 0 {
		return prefixKey{}, false
	}
	for i, it := range items {
		if it.Folded || it.Seq != int64(i+1) || strings.Contains(it.Content, `source="file"`) {
			return prefixKey{}, false
		}
	}
	return prefixKey{req.UserID, session, scope.Project, scope.Site, req.ProviderKey, req.Model, req.ExecutionMode, req.ReasoningEffort}, true
}
func (s *SessionService) rememberPrefix(key prefixKey, end int64, msgs []aidto.ChatMessage, reply *aidto.ChatResult) {
	if s.prefixes == nil {
		return
	}
	all := append(msgs[:len(msgs):len(msgs)], aidto.ChatMessage{Role: roleAssistant, Content: reply.Output, ReasoningContent: reply.Reasoning})
	if raw, err := json.Marshal(all); err != nil || len(raw) > 128<<10 {
		return
	}
	s.prefixes.Set(key, wirePrefix{end, all})
}

// 保留原工具回复的前缀，在当前问题前追加确认卡的真实状态。
func (s *SessionService) withActionStates(ctx context.Context, user, session int64, items []aidto.SessionItem, msgs []aidto.ChatMessage) ([]aidto.ChatMessage, error) {
	var ids []string
	for _, it := range items {
		if it.Folded || it.Kind != string(aienums.EventKindTool) || !strings.HasPrefix(it.Content, "ACTION_PENDING_CONFIRM ") {
			continue
		}
		_, raw, ok := strings.Cut(it.Content, ": ")
		var card aidto.ActionConfirmCardResp
		if ok && json.Unmarshal([]byte(raw), &card) == nil && card.ActionID != "" {
			ids = append(ids, card.ActionID)
		}
	}
	if len(ids) == 0 {
		return msgs, nil
	}
	rows, err := s.model.ActionStates(ctx, user, session, ids)
	if err != nil {
		return nil, err
	}
	var states strings.Builder
	states.WriteString("历史预演卡最新状态，以此覆盖旧的待确认提示。仅 pending 可确认，cancelled 已取消，executed 已执行，failed 失败，expired 已过期。")
	now := time.Now()
	for _, row := range rows {
		status := row.Status
		if status == "pending" && row.ExpiresAt != nil && !row.ExpiresAt.After(now) {
			status = "expired"
		}
		states.WriteString("\n" + row.ActionUID + " " + status)
		if status == "executed" && row.Created != nil {
			if n, e := strconv.Atoi(*row.Created); e == nil && n > 0 {
				states.WriteString(" created=" + strconv.Itoa(n))
			}
		}
	}
	note := states.String()
	for i := len(msgs) - 2; i >= 0; i-- {
		if msgs[i].Role == roleUser && strings.HasPrefix(msgs[i].Content, "历史预演卡最新状态，") {
			if msgs[i].Content == note {
				return msgs, nil
			}
			break
		}
	}
	n := len(msgs) - 1
	return append(msgs[:n:n], aidto.ChatMessage{Role: roleUser, Content: note}, msgs[n]), nil
}
