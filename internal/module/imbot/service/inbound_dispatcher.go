package imbotservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	"go_wp/pkg/clock"
	"go_wp/pkg/im"
	"go_wp/pkg/logger"
)

const (
	shortActionTTL       = 20 * time.Minute
	imReplyChunkRunes    = 3500
	groupReadOnlyIntro   = "[当前处于群聊会话：仅限只读查询与分析，严禁调用任何创建/修改/删除/发布等写操作。]\n"
	bindingReadOnlyIntro = "[当前绑定为只读委托：仅限只读查询与分析，严禁调用任何创建/修改/删除/发布等写操作。]\n"
)

type shortActionEntry struct {
	ActionID  string
	UserID    int64
	ExpiresAt time.Time
}

func (s *Service) handleInboundEvent(ctx context.Context, botID string, ev im.InboundEvent) error {
	if s == nil {
		return nil
	}
	if ev.MessageID != "" && ev.Kind != im.EventCardAction && s.dedup != nil {
		key := fmt.Sprintf("%s:%s:%s", botID, ev.Platform, ev.MessageID)
		if s.dedup.SeenOrAdd(key) {
			return nil
		}
	}

	s.rtMu.RLock()
	sec := s.secondaryInFn
	s.rtMu.RUnlock()
	if sec != nil {
		handled, err := sec(ctx, botID, ev)
		if handled || err != nil {
			return err
		}
	}

	switch ev.Kind {
	case im.EventEnterChat:
		return s.replyInbound(ctx, botID, ev, "欢迎使用 go_wp 智能助手。如已绑定管理员，可直接提问；未绑定请先在后台「IM 机器人」生成绑定码后发送 `/bind 绑定码`。")
	case im.EventCardAction:
		return s.handleCardAction(ctx, botID, ev)
	case im.EventMessage:
		return s.handleInboundMessage(ctx, botID, ev)
	default:
		return nil
	}
}

func (s *Service) handleCardAction(ctx context.Context, botID string, ev im.InboundEvent) error {
	binding, err := s.resolveActiveAdminBinding(ctx, botID, ev.SenderID)
	if err != nil {
		return s.replyInbound(ctx, botID, ev, "请先绑定有效的后台管理员账号后再操作。")
	}
	op, actionID := parseCardAction(ev.ActionID, ev.ActionValue)
	if op == "" || actionID == "" {
		return nil
	}
	if (op == "confirm" || op == "cancel") && !binding.AllowWrite {
		return s.replyInbound(ctx, botID, ev, "当前绑定为只读委托，无权确认或取消写操作。")
	}
	return s.executePendingDecision(ctx, botID, ev, int64(binding.AdminUserID), op, actionID)
}

func (s *Service) handleInboundMessage(ctx context.Context, botID string, ev im.InboundEvent) error {
	// 未命中专属客服群的普通群聊，仅在显式 @机器人 时才触发命令或 AI 助手，避免旧群/普通群内误插话。
	if ev.ChatType == im.TargetChat && !ev.MentionedBot {
		return nil
	}
	text := stripLeadingMention(ev.Text)
	if text == "" {
		return nil
	}
	if cmd, arg := parseCommand(text); cmd != "" {
		return s.handleCommand(ctx, botID, ev, cmd, arg)
	}

	binding, err := s.resolveActiveAdminBinding(ctx, botID, ev.SenderID)
	if err != nil {
		return s.replyInbound(ctx, botID, ev, "当前 IM 账号尚未绑定后台管理员。\n请登录 go_wp 后台「大模型 → IM 机器人」生成一次性绑定码，然后发送：`/bind 绑定码`。")
	}
	if s.assistant == nil {
		return s.replyInbound(ctx, botID, ev, "后台 AI 助手服务暂未就绪，请检查模型配置。")
	}

	baseKey := fmt.Sprintf("%s:%s:%s", botID, ev.ChatID, ev.SenderID)
	lock := s.sessionMutex(baseKey)
	lock.Lock()
	defer lock.Unlock()

	sessionKey := fmt.Sprintf("im:%s:%d:v%d", baseKey, binding.AdminUserID, s.sessionEpoch(baseKey))
	input := text
	isGroup := ev.ChatType == im.TargetChat
	if isGroup {
		input = groupReadOnlyIntro + text
	} else if !binding.AllowWrite {
		input = bindingReadOnlyIntro + text
	}

	reply, err := s.assistant.Ask(ctx, int64(binding.AdminUserID), sessionKey, input)
	if err != nil {
		logger.Scene("imbot").With("botId", botID).With("err", err).Warn("IM 调用 AI 助手失败")
		return s.replyInbound(ctx, botID, ev, "AI 处理失败，请确认后台已启用可用的大模型供应商。")
	}
	answer := strings.TrimSpace(reply.Answer)
	if answer == "" && len(reply.PendingActions) == 0 {
		answer = "已处理，但未生成文本回复。"
	}
	if answer != "" {
		for _, chunk := range im.SplitText(answer, imReplyChunkRunes) {
			if err := s.replyInbound(ctx, botID, ev, chunk); err != nil {
				return err
			}
		}
	}
	if (isGroup || !binding.AllowWrite) && len(reply.PendingActions) > 0 {
		// 群聊或只读委托下严禁残留待确认写操作：主动尝试撤销，阻断 Prompt 注入落盘。
		cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		for _, act := range reply.PendingActions {
			if strings.TrimSpace(act.ActionID) == "" {
				continue
			}
			if _, cerr := s.assistant.CancelAction(cancelCtx, int64(binding.AdminUserID), act.ActionID); cerr != nil {
				logger.Scene("imbot").With("botId", botID).With("actionId", act.ActionID).With("err", cerr).Warn("只读上下文自动撤销待确认写操作失败")
			} else {
				logger.Scene("imbot").With("botId", botID).With("actionId", act.ActionID).Warn("只读上下文已自动撤销 AI 生成的待确认写操作")
			}
		}
		cancel()
	} else if !isGroup && binding.AllowWrite && len(reply.PendingActions) > 0 {
		for _, act := range reply.PendingActions {
			s.sendActionConfirmCard(ctx, botID, ev, int64(binding.AdminUserID), act)
		}
	}
	return nil
}

func (s *Service) handleCommand(ctx context.Context, botID string, ev im.InboundEvent, cmd, arg string) error {
	switch cmd {
	case "bind":
		if ev.ChatType == im.TargetChat {
			return s.replyInbound(ctx, botID, ev, "为保护账号安全，请在与机器人的**私聊**中发送 `/bind 绑定码`。")
		}
		if arg == "" {
			return s.replyInbound(ctx, botID, ev, "用法：`/bind 绑定码`（请在后台「IM 机器人」页面生成）。")
		}
		adminID, err := s.ConsumeBindCodeAndBind(ctx, botID, ev.SenderID, ev.SenderName, arg)
		if err != nil {
			return s.replyInbound(ctx, botID, ev, "绑定失败：绑定码无效或已过期，请在后台重新生成。")
		}
		return s.replyInbound(ctx, botID, ev, fmt.Sprintf("绑定成功！已关联后台管理员 #%d，现在可以直接与 AI 助手对话。", adminID))

	case "unbind":
		if s.bindings == nil {
			return nil
		}
		b, err := s.bindings.GetByExternal(ctx, botID, ev.SenderID)
		if err != nil {
			return s.replyInbound(ctx, botID, ev, "当前账号尚未绑定。")
		}
		if _, derr := s.bindings.DeleteByID(ctx, b.ID); derr != nil {
			return derr
		}
		return s.replyInbound(ctx, botID, ev, "已解除当前 IM 账号与后台管理员的绑定。")

	case "new":
		baseKey := fmt.Sprintf("%s:%s:%s", botID, ev.ChatID, ev.SenderID)
		s.bumpSessionEpoch(baseKey)
		return s.replyInbound(ctx, botID, ev, "已开启全新 AI 对话上下文。")

	case "confirm", "cancel":
		binding, err := s.resolveActiveAdminBinding(ctx, botID, ev.SenderID)
		if err != nil {
			return s.replyInbound(ctx, botID, ev, "请先绑定有效的后台管理员账号。")
		}
		if ev.ChatType == im.TargetChat {
			return s.replyInbound(ctx, botID, ev, "写操作确认仅允许在私聊中进行。")
		}
		if (cmd == "confirm" || cmd == "cancel") && !binding.AllowWrite {
			return s.replyInbound(ctx, botID, ev, "当前绑定为只读委托，无权确认或取消写操作。")
		}
		actionID := s.resolveShortOrActionID(ctx, int64(binding.AdminUserID), arg)
		if actionID == "" {
			return s.replyInbound(ctx, botID, ev, "未找到对应的待确认操作或已过期，请重新发起指令。")
		}
		return s.executePendingDecision(ctx, botID, ev, int64(binding.AdminUserID), cmd, actionID)

	case "help":
		return s.replyInbound(ctx, botID, ev,
			"可用指令：\n- `/bind <绑定码>`：绑定后台管理员\n- `/unbind`：解除绑定\n- `/new`：开启新对话上下文\n- `确认 <短码>` / `取消 <短码>`：确认或取消待执行写操作")
	}
	return nil
}

func (s *Service) executePendingDecision(ctx context.Context, botID string, ev im.InboundEvent, userID int64, op, actionID string) error {
	if s.assistant == nil {
		return s.replyInbound(ctx, botID, ev, "后台 AI 助手服务不可用。")
	}
	var (
		res *aicontract.PendingActionConfirmResp
		err error
	)
	if op == "confirm" {
		res, err = s.assistant.ConfirmAction(ctx, userID, actionID)
	} else {
		res, err = s.assistant.CancelAction(ctx, userID, actionID)
	}
	if err != nil {
		return s.replyInbound(ctx, botID, ev, fmt.Sprintf("操作处理失败：%v", err))
	}
	if op == "cancel" {
		return s.replyInbound(ctx, botID, ev, fmt.Sprintf("已取消待执行操作（`%s`）。", res.ActionID))
	}
	if res.Status == "executed" {
		return s.replyInbound(ctx, botID, ev, fmt.Sprintf("操作已确认执行成功（HTTP %d）。\n```json\n%s\n```", res.StatusCode, string(res.Result)))
	}
	return s.replyInbound(ctx, botID, ev, fmt.Sprintf("操作已执行但返回非成功状态（%s / HTTP %d）：\n```json\n%s\n```", res.Status, res.StatusCode, string(res.Result)))
}

func (s *Service) sendActionConfirmCard(ctx context.Context, botID string, ev im.InboundEvent, userID int64, act aicontract.ActionConfirmCardResp) {
	shortCode := s.registerShortAction(ctx, userID, act.ActionID)
	var md strings.Builder
	fmt.Fprintf(&md, "**接口**：`%s %s`\n", act.Method, act.Path)
	if strings.TrimSpace(act.Summary) != "" {
		fmt.Fprintf(&md, "**变更摘要**：%s\n", strings.TrimSpace(act.Summary))
	}
	if act.WouldAffectCount > 0 {
		fmt.Fprintf(&md, "**预计影响**：%d 条\n", act.WouldAffectCount)
	}
	for _, w := range act.Warnings {
		if strings.TrimSpace(w) != "" {
			fmt.Fprintf(&md, "- 注意：%s\n", strings.TrimSpace(w))
		}
	}
	fmt.Fprintf(&md, "\n短码：`%s`（也可以直接回复：`确认 %s` 或 `取消 %s`）", shortCode, shortCode, shortCode)

	card := im.CardMessage{
		TargetType:   ev.ChatType,
		TargetID:     ev.ChatID,
		Title:        "AI 写操作待确认",
		Markdown:     md.String(),
		ReplyToMsgID: ev.MessageID,
		ThreadRootID: ev.ThreadRootID,
		ReplyToken:   ev.ReplyToken,
		CallbackID:   act.ActionID,
		Buttons: []im.CardActionButton{
			{ID: "confirm:" + act.ActionID, Label: "确认执行", Value: act.ActionID, Style: "primary"},
			{ID: "cancel:" + act.ActionID, Label: "取消", Value: act.ActionID, Style: "danger"},
		},
	}
	if _, err := s.sendCardWithBot(ctx, botID, card); err != nil {
		// 若平台/当前消息不支持卡片，自动降级为纯文本提示
		if rerr := s.replyInbound(ctx, botID, ev, md.String()); rerr != nil {
			logger.Scene("imbot").With("botId", botID).With("msgId", ev.MessageID).With("card_err", err).
				Error(rerr, "卡片发送失败后降级纯文本回复也失败")
		}
	}
}

func (s *Service) resolveActiveAdminBinding(ctx context.Context, botID, externalUserID string) (*imbotmodel.AdminBindingEntity, error) {
	if s.bindings == nil || strings.TrimSpace(externalUserID) == "" {
		return nil, imbotenums.Err(imbotenums.ErrImNotFound)
	}
	b, err := s.bindings.GetByExternal(ctx, botID, externalUserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil, err
	}
	if s.adminStates != nil {
		active, aerr := s.adminStates.AdminActive(ctx, b.AdminUserID)
		if aerr != nil || !active {
			return nil, imbotenums.Err(imbotenums.ErrImBindBad)
		}
	}
	return b, nil
}

func (s *Service) replyInbound(ctx context.Context, botID string, ev im.InboundEvent, text string) error {
	_, err := s.sendMessageWithBot(ctx, botID, im.OutboundMessage{
		TargetType:   ev.ChatType,
		TargetID:     ev.ChatID,
		Markdown:     text,
		Text:         text,
		ReplyToMsgID: ev.MessageID,
		ThreadRootID: ev.ThreadRootID,
		ReplyToken:   ev.ReplyToken,
	})
	return err
}

func (s *Service) activeOrBuiltDriver(ctx context.Context, botID string) (im.Driver, error) {
	s.rtMu.RLock()
	mb := s.managed[botID]
	s.rtMu.RUnlock()
	if mb != nil && mb.driver != nil {
		return mb.driver, nil
	}
	bot, err := s.bots.Get(ctx, botID)
	if err != nil {
		return nil, err
	}
	if bot.Status != imbotenums.StatusEnabled {
		return nil, imbotenums.Err(imbotenums.ErrImBotOff)
	}
	return s.buildDriver(bot)
}

func (s *Service) sendMessageWithBot(ctx context.Context, botID string, msg im.OutboundMessage) (im.SendResult, error) {
	drv, err := s.activeOrBuiltDriver(ctx, botID)
	if err != nil {
		return im.SendResult{}, err
	}
	return drv.Send(ctx, msg)
}

func (s *Service) sendCardWithBot(ctx context.Context, botID string, card im.CardMessage) (im.SendResult, error) {
	drv, err := s.activeOrBuiltDriver(ctx, botID)
	if err != nil {
		return im.SendResult{}, err
	}
	return drv.SendCard(ctx, card)
}

var sessionStripes [256]sync.Mutex

func (s *Service) sessionMutex(key string) *sync.Mutex {
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return &sessionStripes[h&255]
}

func (s *Service) sessionEpoch(key string) int {
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	return s.sessionEpochs[key]
}

func (s *Service) bumpSessionEpoch(key string) {
	s.sessMu.Lock()
	if len(s.sessionEpochs) >= 4096 {
		for k := range s.sessionEpochs {
			if k != key {
				delete(s.sessionEpochs, k)
				if len(s.sessionEpochs) < 2048 {
					break
				}
			}
		}
	}
	s.sessionEpochs[key]++
	s.sessMu.Unlock()
}

const maxShortActions = 4096

func (s *Service) registerShortAction(ctx context.Context, userID int64, actionID string) string {
	code, err := generateReadableCode(6)
	if err != nil {
		code = actionID
	}
	now := clock.Now(ctx)
	s.shortMu.Lock()
	for k, v := range s.shortActions {
		if !v.ExpiresAt.After(now) {
			delete(s.shortActions, k)
		}
	}
	if len(s.shortActions) >= maxShortActions {
		oldestKey := ""
		var oldestExp time.Time
		for k, v := range s.shortActions {
			if k == code {
				continue
			}
			if oldestKey == "" || v.ExpiresAt.Before(oldestExp) {
				oldestKey = k
				oldestExp = v.ExpiresAt
			}
		}
		if oldestKey != "" {
			delete(s.shortActions, oldestKey)
		}
	}
	s.shortActions[code] = shortActionEntry{
		ActionID:  actionID,
		UserID:    userID,
		ExpiresAt: now.Add(shortActionTTL),
	}
	s.shortMu.Unlock()
	return code
}

func (s *Service) resolveShortOrActionID(ctx context.Context, userID int64, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	upper := strings.ToUpper(raw)
	now := clock.Now(ctx)
	s.shortMu.Lock()
	entry, ok := s.shortActions[upper]
	if ok && (!entry.ExpiresAt.After(now) || entry.UserID != userID) {
		ok = false
	}
	s.shortMu.Unlock()
	if ok {
		return entry.ActionID
	}
	return raw
}

func stripLeadingMention(text string) string {
	s := strings.TrimSpace(text)
	for strings.HasPrefix(s, "@") {
		idx := strings.IndexAny(s, " \t\n")
		if idx < 0 {
			return ""
		}
		s = strings.TrimSpace(s[idx+1:])
	}
	return s
}

func parseCommand(text string) (cmd, arg string) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return "", ""
	}
	head := strings.ToLower(fields[0])
	rest := ""
	if len(fields) > 1 {
		rest = strings.TrimSpace(strings.Join(fields[1:], " "))
	}
	switch head {
	case "/bind", "绑定":
		return "bind", rest
	case "/unbind", "解绑":
		return "unbind", rest
	case "/new", "/reset", "新对话", "重置":
		return "new", rest
	case "/confirm", "确认":
		return "confirm", rest
	case "/cancel", "取消":
		return "cancel", rest
	case "/help", "帮助":
		return "help", rest
	default:
		return "", ""
	}
}

func parseCardAction(actionID, actionValue string) (op, id string) {
	actionID = strings.TrimSpace(actionID)
	actionValue = strings.TrimSpace(actionValue)
	if strings.HasPrefix(actionID, "confirm:") {
		return "confirm", strings.TrimPrefix(actionID, "confirm:")
	}
	if strings.HasPrefix(actionID, "cancel:") {
		return "cancel", strings.TrimPrefix(actionID, "cancel:")
	}
	if (actionID == "confirm" || actionID == "cancel") && actionValue != "" {
		return actionID, actionValue
	}
	return "", ""
}
