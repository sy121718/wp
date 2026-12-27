package aiservice

import (
	"context"
	"crypto/sha256"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/cache"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"strconv"
	"strings"
	"time"
)

type workbenchAccessKey struct{}

// WithWorkbenchAccess 将本次已核验的工作台权限用于隔离对话前缀，不作为工具授权依据。
func WithWorkbenchAccess(ctx context.Context, access WorkbenchAccess) context.Context {
	return context.WithValue(ctx, workbenchAccessKey{}, access)
}

// 只复用已完成轮次的消息结构，绝不缓存业务查询的回答或跳过工具鉴权。
// 当前轮的图片、附件、记忆及团队建议不进入短时前缀。
type prefixKey struct {
	user, session                                int64
	access                                       WorkbenchAccess
	hasAccess                                    bool
	tools                                        [sha256.Size]byte
	projection                                   string
	project, site, provider, model, mode, effort string
}

// 只保存位置和摘要。每次都须重新召回且内容相同，才可在原位置注入。
type contextSlot struct {
	digest [sha256.Size]byte
	before int
}

func (slot contextSlot) resolve(content string, before int) contextSlot {
	if content == "" {
		return contextSlot{}
	}
	digest := sha256.Sum256([]byte(content))
	if slot.digest == digest && slot.before <= before {
		return slot
	}
	return contextSlot{digest: digest, before: before}
}

type prefixPlan struct {
	key            prefixKey
	reusable       bool
	memory, advice contextSlot
}

// 本轮临时上下文只进入向供应商发送的副本。先插入靠后的一段，以保留各自相对历史的位置。
// 工作流证据放在本轮用户指令之后、工具往返之前，不保留内容摘要或位置。
func (plan *prefixPlan) requestMessages(msgs []aidto.ChatMessage, userIndex int, req aidto.SendMessageReq, evidence string) []aidto.ChatMessage {
	rounds := len(msgs) - userIndex - 1
	plan.memory = plan.memory.resolve(req.MemoryContext, userIndex)
	plan.advice = plan.advice.resolve(req.TurnAdvice, userIndex+1)
	if plan.memory.before <= plan.advice.before {
		msgs = withTurnContext(msgs, plan.advice.before, req.TurnAdvice)
		msgs = withTurnContext(msgs, plan.memory.before, req.MemoryContext)
	} else {
		msgs = withTurnContext(msgs, plan.memory.before, req.MemoryContext)
		msgs = withTurnContext(msgs, plan.advice.before, req.TurnAdvice)
	}
	return withTurnContext(msgs, len(msgs)-rounds, evidence)
}

type wirePrefix struct {
	memory, advice contextSlot
	end            int64
	runtimeContext string
	messages       []aidto.ChatMessage
}

func newPrefixes() *cache.LocalCache[prefixKey, wirePrefix] {
	return cache.NewLocalCache(cache.LocalOptions[prefixKey, wirePrefix]{Capacity: 32, TTL: 10 * time.Minute})
}

func prefixIdentity(ctx context.Context, req aidto.SendMessageReq, session int64, items []aidto.SessionItem, tools []aidto.ToolSpec) (prefixKey, bool) {
	scope, scoped := ctx.Value(overviewKey{}).(overviewScope)
	if session <= 0 || req.UserID <= 0 || (scoped && scope.Owner != req.UserID) || req.ProviderKey == "" || req.Model == "" ||
		len(req.Images) != 0 || len(req.ImageLabels) != 0 || len(items) == 0 {
		return prefixKey{}, false
	}
	// 事件只追加。记住投影的断点与折叠范围，允许重建后的连续轮次重新开始复用。
	var projection strings.Builder
	var last int64
	for i, it := range items {
		if it.Seq != last+1 || it.Folded {
			projection.WriteString(strconv.Itoa(i) + ":" + strconv.FormatInt(it.Seq, 10) + "/" + strconv.FormatInt(it.FoldedFrom, 10) + "-" + strconv.FormatInt(it.FoldedTo, 10) + ":" + strconv.FormatBool(it.Folded) + ";")
		}
		last = it.Seq
		// 附件所在历史始终隔离。已结束的私有工具轮由 sessionPrefix 去除资料后重建。
		if strings.Contains(it.Content, `source="file"`) || strings.Contains(it.Content, `source="csv_skus"`) ||
			(i == len(items)-1 && (hasPrivateContext(it.Content) || (it.Kind == roleTool && isPrivateToolCall(it.Content)))) {
			return prefixKey{}, false
		}
	}
	raw, err := json.Marshal(tools)
	if err != nil {
		logger.SceneCtx("ai", ctx).Error(err, "工具定义无法序列化，跳过前缀复用")
		return prefixKey{}, false
	}
	access, hasAccess := ctx.Value(workbenchAccessKey{}).(WorkbenchAccess)
	return prefixKey{
		user: req.UserID, session: session, project: scope.Project, site: scope.Site,
		provider: req.ProviderKey, model: req.Model, mode: req.ExecutionMode, effort: req.ReasoningEffort,
		access: access, hasAccess: hasAccess, tools: sha256.Sum256(raw), projection: projection.String(),
	}, true
}

func hasPrivateContext(text string) bool {
	return strings.Contains(text, `source="personal_memory"`) || strings.Contains(text, `source="knowledge_search"`)
}

func isPrivateTool(name string) bool {
	name = strings.TrimSpace(name)
	return transientTool(name) || name == "personal_memory" || name == "knowledge_search"
}

func isPrivateToolCall(text string) bool {
	return strings.HasPrefix(text, "调用 browser_tab") || strings.HasPrefix(text, "调用 my_") || strings.HasPrefix(text, "调用 repo_") || strings.HasPrefix(text, "调用 personal_memory") || strings.HasPrefix(text, "调用 knowledge_search")
}

func (s *SessionService) turnHistory(ctx context.Context, req aidto.SendMessageReq, id, seq int64, items []aidto.SessionItem, tools []aidto.ToolSpec) ([]aidto.ChatMessage, prefixPlan) {
	key, reusable := prefixIdentity(ctx, req, id, items, tools)
	reusable = reusable && s.prefixes != nil && seq == items[len(items)-1].Seq && items[len(items)-1].Kind == roleUser
	plan := prefixPlan{key: key, reusable: reusable}
	input := strings.TrimSpace(req.Input)
	if reusable {
		if prev, ok := s.prefixes.Get(key); ok && prev.end+1 == seq {
			if req.RuntimeContext != "" && prev.runtimeContext == req.RuntimeContext {
				// 只移除服务端确定的首段，用户重复输入的同名文本仍原样发送。
				input = strings.TrimPrefix(input, req.RuntimeContext)
			}
			msgs := append(prev.messages[:len(prev.messages):len(prev.messages)], aidto.ChatMessage{Role: roleUser, Content: input})
			plan.memory, plan.advice = prev.memory, prev.advice
			return msgs, plan
		}
	}
	return sessionPrefix(items, input, req.Images), plan
}

func (s *SessionService) rememberPrefix(plan prefixPlan, end int64, runtimeContext string, msgs []aidto.ChatMessage, reply *aidto.ChatResult) {
	if s.prefixes == nil {
		return
	}
	for _, msg := range msgs {
		if (msg.Role == roleTool && isPrivateTool(msg.Name)) || hasPrivateContext(msg.Content) {
			return
		}
	}
	all := append(msgs[:len(msgs):len(msgs)], aidto.ChatMessage{Role: roleAssistant, Content: reply.Output, ReasoningContent: reply.Reasoning})
	raw, err := json.Marshal(all)
	if err != nil {
		logger.Scene("ai").Error(err, "会话消息无法序列化，跳过前缀复用")
		return
	}
	if len(raw) > 128<<10 {
		return
	}
	s.prefixes.Set(plan.key, wirePrefix{memory: plan.memory, advice: plan.advice, end: end, runtimeContext: runtimeContext, messages: all})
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
