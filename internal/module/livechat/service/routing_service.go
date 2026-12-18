package livechatservice

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatmodel "go_wp/internal/module/livechat/model"
	"go_wp/pkg/clock"
	json "go_wp/pkg/jsonx"
)

func parseTriedAdmins(raw []byte) []uint64 {
	var out []uint64
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func appendUniqueAdmin(ids []uint64, id uint64) []uint64 {
	if id == 0 || slices.Contains(ids, id) {
		return ids
	}
	return append(ids, id)
}

func (s *Service) eligibleAgentsForProject(ctx context.Context, st *livechatdto.SettingsResp, tried []uint64, preferAdminID uint64) (uint64, error) {
	if s.imBridge == nil {
		return 0, nil
	}
	bindings, err := s.imBridge.ListAdminBindings(ctx)
	if err != nil {
		return 0, err
	}
	boundAdmins := make(map[uint64]struct{}, len(bindings))
	for _, b := range bindings {
		if b.Status == 1 && b.AdminUserID > 0 {
			boundAdmins[b.AdminUserID] = struct{}{}
		}
	}
	if len(boundAdmins) == 0 {
		return 0, nil
	}

	var candidateIDs []uint64
	roleCode := strings.TrimSpace(st.RoleCode)
	if roleCode != "" && s.roleMembers != nil {
		roleIDs, rerr := s.roleMembers.ActiveAdminIDsByRoleCode(ctx, roleCode)
		if rerr != nil {
			return 0, rerr
		}
		for _, id := range roleIDs {
			if _, ok := boundAdmins[id]; ok {
				candidateIDs = append(candidateIDs, id)
			}
		}
	} else {
		for id := range boundAdmins {
			candidateIDs = append(candidateIDs, id)
		}
	}
	if len(candidateIDs) == 0 {
		return 0, nil
	}
	sort.Slice(candidateIDs, func(i, j int) bool { return candidateIDs[i] < candidateIDs[j] })

	agentMap, _ := s.agents.ListByAdminIDs(ctx, candidateIDs)
	activeCounts, _ := s.convs.CountActiveByAdmins(ctx, st.ProjectID)

	available := make([]uint64, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		if slices.Contains(tried, id) {
			continue
		}
		ag := agentMap[id]
		presence := livechatenums.PresenceOnline
		capLimit := st.MaxConcurrent
		if ag != nil {
			if strings.TrimSpace(ag.Presence) != "" {
				presence = ag.Presence
			}
			if ag.MaxConcurrent > 0 {
				capLimit = ag.MaxConcurrent
			}
		}
		if presence != livechatenums.PresenceOnline {
			continue
		}
		if capLimit > 0 && activeCounts[id] >= capLimit {
			continue
		}
		available = append(available, id)
	}
	if len(available) == 0 {
		return 0, nil
	}
	if preferAdminID > 0 && slices.Contains(available, preferAdminID) {
		return preferAdminID, nil
	}

	// 按当前在聊负载最少优先，再轮询均分，避免并发访客全涌向同一位销售。
	minLoad := activeCounts[available[0]]
	tied := make([]uint64, 0, len(available))
	for _, id := range available {
		c := activeCounts[id]
		if c < minLoad {
			minLoad = c
			tied = tied[:0]
			tied = append(tied, id)
		} else if c == minLoad {
			tied = append(tied, id)
		}
	}
	s.rrMu.Lock()
	pick := tied[s.rrIndex%len(tied)]
	s.rrIndex++
	s.rrMu.Unlock()
	return pick, nil
}

func (s *Service) handoffInternal(ctx context.Context, st *livechatdto.SettingsResp, conv *livechatmodel.ConversationEntity, fallbackQuestion string, now time.Time, explicitVisitorNotice, alreadyRepliedByAI bool) ([]livechatdto.MessageResp, string, error) {
	tried := parseTriedAdmins(conv.TriedAdminIDsJSON)

	// 查找当前访客是否已有尚未主动解散的专属群，以便回头客优先推给原销售确认接单。
	var roomBotID, roomExtID string
	var prevOwnerID uint64
	if strings.TrimSpace(conv.IMChatID) != "" && strings.TrimSpace(conv.IMBotID) != "" {
		roomBotID, roomExtID = conv.IMBotID, conv.IMExternalUserID
	} else if prevRoom, rerr := s.convs.FindLatestRoomByVisitor(ctx, conv.ProjectID, conv.VisitorKey); rerr == nil && prevRoom != nil {
		roomBotID, roomExtID = prevRoom.IMBotID, prevRoom.IMExternalUserID
	}
	if s.imBridge != nil && roomBotID != "" && roomExtID != "" {
		if b, berr := s.imBridge.FindBindingByExternal(ctx, roomBotID, roomExtID); berr == nil && b != nil && b.AdminUserID > 0 {
			prevOwnerID = b.AdminUserID
		}
	}

	preferAdmin := conv.AssignedAdminID
	if preferAdmin == 0 && prevOwnerID > 0 {
		preferAdmin = prevOwnerID
	}
	picked, err := s.eligibleAgentsForProject(ctx, st, tried, preferAdmin)
	if err != nil {
		return nil, conv.Status, err
	}
	var out []livechatdto.MessageResp
	if picked == 0 {
		return s.fallbackToAIOnUnavailable(ctx, st, conv, fallbackQuestion, now, explicitVisitorNotice, alreadyRepliedByAI)
	}

	tried = appendUniqueAdmin(tried, picked)
	triedRaw, _ := json.Marshal(tried)
	var deadline *time.Time
	if st.FirstReplyTimeoutSec > 0 {
		d := now.Add(time.Duration(st.FirstReplyTimeoutSec) * time.Second)
		deadline = &d
	}

	prevAdminID := conv.AssignedAdminID
	prevBotID := strings.TrimSpace(conv.IMBotID)
	prevExtID := strings.TrimSpace(conv.IMExternalUserID)

	summary := s.buildVisitorSummaryForIM(ctx, conv)
	// 派单阶段仅通过机器人私聊通知候选客服并请求确认（如 `#101 接待`），暂不提前拉群，避免未认领产生垃圾群聊。
	notice := fmt.Sprintf("[新访客待认领 #%d]（AI 已先行接待）\n访客：%s\n%s\n\n确认接待请回复：#%d 接待（或直接回复：#%d 您的首句回复，也可引用本条发「接待」）\n确认后将自动为您拉起专属客户群并切换真人接管（网站 AI 自动静音）。",
		conv.ShortCode, conv.VisitorName, summary, conv.ShortCode, conv.ShortCode)
	botID, extUserID, imMsgID, sendErr := s.imBridge.SendDirectToAdmin(ctx, picked, notice)

	if sendErr != nil {
		// 若当前这位销售 IM 投递失败，记录到已尝试名单并递归/继续找下一位。
		conv.TriedAdminIDsJSON = triedRaw
		_ = s.convs.InProjectTx(ctx, conv.ProjectID, func(tx *gorm.DB) error {
			return s.convs.SaveStateTx(ctx, tx, conv)
		})
		return s.handoffInternal(ctx, st, conv, fallbackQuestion, now, explicitVisitorNotice, alreadyRepliedByAI)
	}

	if prevAdminID > 0 && prevAdminID != picked && prevBotID != "" && prevExtID != "" {
		_, _ = s.imBridge.SendDirectViaBinding(ctx, prevBotID, prevExtID,
			fmt.Sprintf("客户 #%d（%s）因暂未确认已同步推送给其他客服；对方认领前您仍可回复 #%d 接待 接手。",
				conv.ShortCode, conv.VisitorName, conv.ShortCode))
	}

	adminNames := s.resolveAdminNames(ctx, []uint64{picked})
	agentLabel := adminNames[picked]
	if agentLabel == "" {
		agentLabel = fmt.Sprintf("客服 #%d", picked)
	}

	conv.Status = livechatenums.StatusPendingAgent
	conv.AssignedAdminID = picked
	conv.TriedAdminIDsJSON = triedRaw
	conv.AssignDeadlineAt = deadline
	conv.IMBotID = botID
	conv.IMExternalUserID = extUserID
	conv.UpdatedAt = now
	_ = s.convs.InProjectTx(ctx, conv.ProjectID, func(tx *gorm.DB) error {
		return s.convs.SaveStateTx(ctx, tx, conv)
	})

	if explicitVisitorNotice {
		sysText := fmt.Sprintf("已为您呼叫专属客服「%s」，接入前智能客服将继续为您提供解答。", agentLabel)
		if sysMsg, merr := s.appendMessage(ctx, conv.ProjectID, conv.ID, livechatenums.SenderSystem, "system", "系统通知", sysText, botID, imMsgID, now); merr == nil && sysMsg != nil {
			resp := toMessageResp(sysMsg)
			out = append(out, resp)
			s.publishConvEvent(ctx, conv.ProjectID, conv.ID, "message", resp)
		}
	} else if imMsgID != "" {
		// 被动寻人不弹出打扰访客的系统气泡，但仍落一条内部 IM 引用映射以便坐席直接引用私聊消息认领。
		_, _ = s.appendMessage(ctx, conv.ProjectID, conv.ID, livechatenums.SenderSystem, "im_ref", strconv.Itoa(conv.ShortCode), "", botID, imMsgID, now)
	}
	s.publishConvEvent(ctx, conv.ProjectID, conv.ID, "status", map[string]any{
		"sessionId":       conv.ID,
		"status":          conv.Status,
		"assignedAdminId": conv.AssignedAdminID,
	})
	return out, conv.Status, nil
}

func (s *Service) fallbackToAIOnUnavailable(ctx context.Context, st *livechatdto.SettingsResp, conv *livechatmodel.ConversationEntity, fallbackQuestion string, now time.Time, explicitVisitorNotice, alreadyRepliedByAI bool) ([]livechatdto.MessageResp, string, error) {
	var out []livechatdto.MessageResp
	conv.Status = livechatenums.StatusBotAuto
	conv.AssignedAdminID = 0
	conv.AssignDeadlineAt = nil
	conv.TriedAdminIDsJSON, _ = json.Marshal([]uint64{})
	conv.UpdatedAt = now
	_ = s.convs.InProjectTx(ctx, conv.ProjectID, func(tx *gorm.DB) error {
		return s.convs.SaveStateTx(ctx, tx, conv)
	})

	if explicitVisitorNotice {
		if sysMsg, err := s.appendMessage(ctx, conv.ProjectID, conv.ID, livechatenums.SenderSystem, "system", "系统通知", "当前暂无客服在线，智能客服将继续为您解答。", "", "", now); err == nil && sysMsg != nil {
			resp := toMessageResp(sysMsg)
			out = append(out, resp)
			s.publishConvEvent(ctx, conv.ProjectID, conv.ID, "message", resp)
		}
	}
	if !alreadyRepliedByAI {
		q := strings.TrimSpace(fallbackQuestion)
		if q == "" {
			q = s.latestVisitorMessage(ctx, conv.ProjectID, conv.ID)
		}
		if q != "" {
			if aiResp := s.replyWithRestrictedAI(ctx, st, conv, q, now); aiResp != nil {
				out = append(out, *aiResp)
			}
		}
	}
	s.publishConvEvent(ctx, conv.ProjectID, conv.ID, "status", map[string]any{
		"sessionId": conv.ID,
		"status":    conv.Status,
	})
	return out, conv.Status, nil
}

func (s *Service) forwardAIReplyToIMRoom(ctx context.Context, conv *livechatmodel.ConversationEntity, aiText string) {
	if s == nil || s.imBridge == nil || conv == nil {
		return
	}
	aiText = strings.TrimSpace(aiText)
	if aiText == "" || strings.TrimSpace(conv.IMChatID) == "" || strings.TrimSpace(conv.IMBotID) == "" {
		return
	}
	_, _ = s.imBridge.SendToRoom(ctx, conv.IMBotID, conv.IMChatID,
		fmt.Sprintf("[智能客服已先行回复] %s", previewRunes(aiText, 300)))
}

func (s *Service) forwardVisitorMsgToIM(ctx context.Context, conv *livechatmodel.ConversationEntity, text string, now time.Time) {
	if s.imBridge == nil || conv.AssignedAdminID == 0 {
		return
	}
	if conv.Status == livechatenums.StatusHumanHandoff && conv.IMChatID != "" && conv.IMBotID != "" {
		roomMsg := fmt.Sprintf("%s：%s", conv.VisitorName, text)
		if msgID, err := s.imBridge.SendToRoom(ctx, conv.IMBotID, conv.IMChatID, roomMsg); err == nil && msgID != "" {
			_, _ = s.appendMessage(ctx, conv.ProjectID, conv.ID, livechatenums.SenderSystem, "im_ref", strconv.Itoa(conv.ShortCode), "", conv.IMBotID, msgID, now)
		}
		return
	}
	formatted := fmt.Sprintf("[#%d %s] %s\n(回复请引用本条或以 #%d 开头)", conv.ShortCode, conv.VisitorName, text, conv.ShortCode)
	if conv.Status == livechatenums.StatusPendingAgent {
		formatted = fmt.Sprintf("[#%d %s 补充咨询] %s\n(回复 #%d 接待 即可拉群接管，当前仍由 AI 先行回复)",
			conv.ShortCode, conv.VisitorName, text, conv.ShortCode)
	}
	var botID, extID, msgID string
	var err error
	if conv.IMBotID != "" && conv.IMExternalUserID != "" {
		botID = conv.IMBotID
		extID = conv.IMExternalUserID
		msgID, err = s.imBridge.SendDirectViaBinding(ctx, botID, extID, formatted)
	} else {
		botID, extID, msgID, err = s.imBridge.SendDirectToAdmin(ctx, conv.AssignedAdminID, formatted)
	}
	if err == nil && msgID != "" {
		// 写入一条带 IM 引用索引的轻量标记（不展示重复文本给访客，更新最近消息追踪用系统/隐式引用或直接挂到原访客消息？）。
		// 这里写一条不展示冗余的占位？不，为了消息干净，只需在最后一条发送系统轨迹或挂在消息上：
		// 直接补一条系统投递索引记录（若要前端不显示，也可只在收到新回复时记录）。这里记录一条系统投递标识或给最新消息补 im_msg_id。
		// 为保持访客气泡纯净，我们在 appendMessage 前不触发 SSE，只落一条专供 IM 引用匹配的内部系统记录？
		// 更简单的：前后端过滤掉空 content 系统记录？不，直接在 appendMessage 前就已经写过访客消息。
		// 我们在 model 里补充过 CreateTx：这里直接存 IMBotID+IMMsgID，SenderType="system" 且前端不重复渲染空白内容，或简短写明关联。
		// 为了聊天窗口干净，只存一条空文案且 SenderID="im_ref" 的内部关联行，前端只展示非空 content 消息！
		_, _ = s.appendMessage(ctx, conv.ProjectID, conv.ID, livechatenums.SenderSystem, "im_ref", strconv.Itoa(conv.ShortCode), "", botID, msgID, now)
		if conv.IMBotID == "" {
			conv.IMBotID = botID
			conv.IMExternalUserID = extID
			_ = s.convs.InProjectTx(ctx, conv.ProjectID, func(tx *gorm.DB) error {
				return s.convs.SaveStateTx(ctx, tx, conv)
			})
		}
	}
}

func (s *Service) buildVisitorSummaryForIM(ctx context.Context, conv *livechatmodel.ConversationEntity) string {
	rows, _ := s.msgs.ListByConversation(ctx, conv.ProjectID, conv.ID, 50)
	var recent []string
	for i := len(rows) - 1; i >= 0 && len(recent) < 3; i-- {
		r := rows[i]
		if strings.TrimSpace(r.Content) == "" || r.SenderType == livechatenums.SenderSystem {
			continue
		}
		prefix := "访客"
		if r.SenderType == livechatenums.SenderAI {
			prefix = "AI"
		}
		recent = append([]string{prefix + "：" + previewRunes(r.Content, 80)}, recent...)
	}
	if conv.SourceURL != "" {
		return "来源：" + conv.SourceURL + "\n最近对话：\n" + strings.Join(recent, "\n")
	}
	return "最近对话：\n" + strings.Join(recent, "\n")
}

func (s *Service) latestVisitorMessage(ctx context.Context, projectID, convID string) string {
	rows, _ := s.msgs.ListByConversation(ctx, projectID, convID, 100)
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].SenderType == livechatenums.SenderVisitor && strings.TrimSpace(rows[i].Content) != "" {
			return rows[i].Content
		}
	}
	return ""
}

// ProcessTimeouts 定时巡检首次响应超时的待接单会话：累计坐席超时自动下线，并重派或由 AI 兜底。
func (s *Service) ProcessTimeouts(ctx context.Context) error {
	if s == nil || s.projects == nil {
		return nil
	}
	pids, err := s.projects.ListProjectIDs(ctx)
	if err != nil {
		return err
	}
	now := clock.Now(ctx)
	for _, pid := range pids {
		expired, lerr := s.convs.ListExpiredPending(ctx, pid, now)
		if lerr != nil || len(expired) == 0 {
			continue
		}
		st, serr := s.GetSettings(ctx, pid)
		if serr != nil {
			continue
		}
		for _, conv := range expired {
			prevAdmin := conv.AssignedAdminID
			if prevAdmin > 0 {
				autoOff, _ := s.agents.RecordTimeout(ctx, prevAdmin, st.MaxConsecutiveTimeouts, now)
				if autoOff && s.imBridge != nil {
					_, _, _, _ = s.imBridge.SendDirectToAdmin(ctx, prevAdmin, "您连续未及时响应访客咨询，系统已自动将您的客服状态切换为「下线」。恢复接单请发送 /online。")
				}
			}
			_, _, _ = s.handoffInternal(ctx, st, conv, "", now, false, true)
		}
	}
	return nil
}
