package livechatservice

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"gorm.io/gorm"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatmodel "go_wp/internal/module/livechat/model"
	"go_wp/pkg/clock"
	"go_wp/pkg/im"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

// SetAgentPresence 切换当前坐席的在线/忙碌/下线状态。
func (s *Service) SetAgentPresence(ctx context.Context, adminUserID uint64, req *livechatdto.PresenceReq) (*livechatdto.AgentStatusResp, error) {
	if req == nil {
		return nil, livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if adminUserID == 0 {
		return nil, livechatenums.Err(livechatenums.ErrLcForbidden)
	}
	p := strings.TrimSpace(req.Presence)
	resetTimeouts := p == livechatenums.PresenceOnline
	if err := s.agents.UpsertPresence(ctx, adminUserID, p, resetTimeouts, clock.Now(ctx)); err != nil {
		return nil, err
	}
	return s.GetAgentStatus(ctx, adminUserID)
}

// GetAgentStatus 读取坐席状态。
func (s *Service) GetAgentStatus(ctx context.Context, adminUserID uint64) (*livechatdto.AgentStatusResp, error) {
	if adminUserID == 0 {
		return &livechatdto.AgentStatusResp{Presence: livechatenums.PresenceOffline}, nil
	}
	ag, err := s.agents.Get(ctx, adminUserID)
	if err != nil {
		return nil, err
	}
	if ag == nil {
		return &livechatdto.AgentStatusResp{
			AdminUserID: adminUserID,
			Presence:    livechatenums.PresenceOnline,
		}, nil
	}
	return &livechatdto.AgentStatusResp{
		AdminUserID:         ag.AdminUserID,
		Presence:            ag.Presence,
		ConsecutiveTimeouts: ag.ConsecutiveTimeouts,
	}, nil
}

// AdminReply 坐席在后台收件箱直接回复访客：自动接管并重置超时状态，同时实时推送到访客与后台 SSE。
func (s *Service) AdminReply(ctx context.Context, adminUserID uint64, req *livechatdto.AgentReplyReq) (*livechatdto.ConversationDetailResp, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if err := s.sendAgentReplyInternal(ctx, pid, adminUserID, req.ConversationID, req.Content); err != nil {
		return nil, err
	}
	return s.GetConversationDetail(ctx, pid, req.ConversationID)
}

func (s *Service) sendAgentReplyInternal(ctx context.Context, projectID string, adminUserID uint64, convID, content string) error {
	if err := validateUUIDParam(convID); err != nil {
		return err
	}
	now := clock.Now(ctx)
	adminNames := s.resolveAdminNames(ctx, []uint64{adminUserID})
	senderName := adminNames[adminUserID]
	if senderName == "" {
		senderName = fmt.Sprintf("客服 #%d", adminUserID)
	}
	content = strings.TrimSpace(content)

	var conv *livechatmodel.ConversationEntity
	var msg *livechatmodel.MessageEntity
	err := s.convs.InProjectTx(ctx, projectID, func(tx *gorm.DB) error {
		cur, gerr := s.convs.GetForUpdateTx(ctx, tx, projectID, convID)
		if gerr != nil {
			return gerr
		}
		if cur == nil {
			return livechatenums.Err(livechatenums.ErrLcNotFound)
		}
		if cur.Status == livechatenums.StatusClosed {
			return livechatenums.Err(livechatenums.ErrLcClosed)
		}
		m := &livechatmodel.MessageEntity{
			ProjectID:      projectID,
			ConversationID: cur.ID,
			SenderType:     livechatenums.SenderAdmin,
			SenderID:       strconv.FormatUint(adminUserID, 10),
			SenderName:     senderName,
			Content:        content,
			CreatedAt:      now,
		}
		if merr := s.msgs.CreateTx(ctx, tx, m); merr != nil {
			return merr
		}
		// 负责客服变更时重置旧 IM 路由字段，避免访客后续消息继续错发给原客服。
		if cur.AssignedAdminID != adminUserID {
			cur.IMBotID = ""
			cur.IMExternalUserID = ""
			cur.IMChatID = ""
		}
		cur.Status = livechatenums.StatusHumanHandoff
		cur.AssignedAdminID = adminUserID
		cur.AssignDeadlineAt = nil
		cur.LastMessagePreview = previewRunes(content, 120)
		cur.LastMessageAt = now
		cur.UpdatedAt = now
		if serr := s.convs.SaveStateTx(ctx, tx, cur); serr != nil {
			return serr
		}
		conv = cur
		msg = m
		return nil
	})
	if err != nil {
		return mapRLSErr(err)
	}
	// 坐席成功回复后清零连续超时计数。
	if ag, gerr := s.agents.Get(ctx, adminUserID); gerr != nil {
		logger.Scene("livechat").With("admin_id", adminUserID).With("err", gerr).Warn("读取坐席状态失败，跳过重置超时计数")
	} else {
		curPresence := livechatenums.PresenceOnline
		if ag != nil && ag.Presence != "" {
			curPresence = ag.Presence
		}
		if uerr := s.agents.UpsertPresence(ctx, adminUserID, curPresence, true, now); uerr != nil {
			logger.Scene("livechat").With("admin_id", adminUserID).With("err", uerr).Warn("更新坐席在线状态并重置超时计数失败")
		}
	}

	s.publishConvEvent(ctx, projectID, conv.ID, "message", toMessageResp(msg))
	s.publishConvEvent(ctx, projectID, conv.ID, "status", map[string]any{
		"sessionId":       conv.ID,
		"status":          conv.Status,
		"assignedAdminId": conv.AssignedAdminID,
	})
	return nil
}

// AdminTakeover 管理员人工接管指定会话。
func (s *Service) AdminTakeover(ctx context.Context, adminUserID uint64, req *livechatdto.ConvActionReq) (*livechatdto.ConversationDetailResp, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	now := clock.Now(ctx)
	adminNames := s.resolveAdminNames(ctx, []uint64{adminUserID})
	name := adminNames[adminUserID]
	if name == "" {
		name = fmt.Sprintf("客服 #%d", adminUserID)
	}
	var conv *livechatmodel.ConversationEntity
	var sysMsg *livechatmodel.MessageEntity
	err = s.convs.InProjectTx(ctx, pid, func(tx *gorm.DB) error {
		cur, gerr := s.convs.GetForUpdateTx(ctx, tx, pid, req.ConversationID)
		if gerr != nil {
			return gerr
		}
		if cur == nil {
			return livechatenums.Err(livechatenums.ErrLcNotFound)
		}
		if cur.Status == livechatenums.StatusClosed {
			return livechatenums.Err(livechatenums.ErrLcClosed)
		}
		// 负责客服变更时重置旧 IM 路由字段，避免访客后续消息继续错发给原客服。
		if cur.AssignedAdminID != adminUserID {
			cur.IMBotID = ""
			cur.IMExternalUserID = ""
			cur.IMChatID = ""
		}
		cur.Status = livechatenums.StatusHumanHandoff
		cur.AssignedAdminID = adminUserID
		cur.AssignDeadlineAt = nil
		cur.UpdatedAt = now
		if serr := s.convs.SaveStateTx(ctx, tx, cur); serr != nil {
			return serr
		}
		sm := &livechatmodel.MessageEntity{
			ProjectID:      pid,
			ConversationID: cur.ID,
			SenderType:     livechatenums.SenderSystem,
			SenderID:       "system",
			SenderName:     "系统通知",
			Content:        fmt.Sprintf("客服「%s」已接入为您服务。", name),
			CreatedAt:      now,
		}
		if merr := s.msgs.CreateTx(ctx, tx, sm); merr == nil {
			sysMsg = sm
		}
		conv = cur
		return nil
	})
	if err != nil {
		return nil, mapRLSErr(err)
	}
	if sysMsg != nil {
		s.publishConvEvent(ctx, pid, conv.ID, "message", toMessageResp(sysMsg))
	}
	s.publishConvEvent(ctx, pid, conv.ID, "status", map[string]any{"sessionId": conv.ID, "status": conv.Status})
	return s.GetConversationDetail(ctx, pid, conv.ID)
}

// AdminReleaseToAI 将会话交回智能客服 AI 托管。
func (s *Service) AdminReleaseToAI(ctx context.Context, req *livechatdto.ConvActionReq) (*livechatdto.ConversationDetailResp, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	now := clock.Now(ctx)
	var conv *livechatmodel.ConversationEntity
	var sysMsg *livechatmodel.MessageEntity
	err = s.convs.InProjectTx(ctx, pid, func(tx *gorm.DB) error {
		cur, gerr := s.convs.GetForUpdateTx(ctx, tx, pid, req.ConversationID)
		if gerr != nil {
			return gerr
		}
		if cur == nil {
			return livechatenums.Err(livechatenums.ErrLcNotFound)
		}
		if cur.Status == livechatenums.StatusClosed {
			return livechatenums.Err(livechatenums.ErrLcClosed)
		}
		cur.Status = livechatenums.StatusBotAuto
		cur.AssignedAdminID = 0
		cur.AssignDeadlineAt = nil
		cur.TriedAdminIDsJSON, _ = json.Marshal([]uint64{})
		cur.UpdatedAt = now
		if serr := s.convs.SaveStateTx(ctx, tx, cur); serr != nil {
			return serr
		}
		sm := &livechatmodel.MessageEntity{
			ProjectID:      pid,
			ConversationID: cur.ID,
			SenderType:     livechatenums.SenderSystem,
			SenderID:       "system",
			SenderName:     "系统通知",
			Content:        "本会话已交回智能客服继续服务。",
			CreatedAt:      now,
		}
		if merr := s.msgs.CreateTx(ctx, tx, sm); merr == nil {
			sysMsg = sm
		}
		conv = cur
		return nil
	})
	if err != nil {
		return nil, mapRLSErr(err)
	}
	if strings.TrimSpace(conv.IMChatID) != "" && strings.TrimSpace(conv.IMBotID) != "" && s.imBridge != nil {
		_, _ = s.imBridge.SendToRoom(ctx, conv.IMBotID, conv.IMChatID, "本会话已交回智能客服托管（专属群已保留，客户再次转人工将继续复用此群；如需解散请发送 /dissolve）。")
	}
	if sysMsg != nil {
		s.publishConvEvent(ctx, pid, conv.ID, "message", toMessageResp(sysMsg))
	}
	s.publishConvEvent(ctx, pid, conv.ID, "status", map[string]any{"sessionId": conv.ID, "status": conv.Status})
	return s.GetConversationDetail(ctx, pid, conv.ID)
}

// AdminClose 结束指定会话（默认保留 IM 专属群聊以便访客后续回访复用，需主动解散才删除群）。
func (s *Service) AdminClose(ctx context.Context, req *livechatdto.ConvActionReq) (*livechatdto.ConversationDetailResp, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	now := clock.Now(ctx)
	var conv *livechatmodel.ConversationEntity
	var sysMsg *livechatmodel.MessageEntity
	err = s.convs.InProjectTx(ctx, pid, func(tx *gorm.DB) error {
		cur, gerr := s.convs.GetForUpdateTx(ctx, tx, pid, req.ConversationID)
		if gerr != nil {
			return gerr
		}
		if cur == nil {
			return livechatenums.Err(livechatenums.ErrLcNotFound)
		}
		cur.Status = livechatenums.StatusClosed
		cur.AssignDeadlineAt = nil
		cur.UpdatedAt = now
		if serr := s.convs.SaveStateTx(ctx, tx, cur); serr != nil {
			return serr
		}
		sm := &livechatmodel.MessageEntity{
			ProjectID:      pid,
			ConversationID: cur.ID,
			SenderType:     livechatenums.SenderSystem,
			SenderID:       "system",
			SenderName:     "系统通知",
			Content:        "本次咨询已结束，如有需要可随时继续发起对话。",
			CreatedAt:      now,
		}
		if merr := s.msgs.CreateTx(ctx, tx, sm); merr == nil {
			sysMsg = sm
		}
		conv = cur
		return nil
	})
	if err != nil {
		return nil, mapRLSErr(err)
	}
	if strings.TrimSpace(conv.IMChatID) != "" && strings.TrimSpace(conv.IMBotID) != "" && s.imBridge != nil {
		_, _ = s.imBridge.SendToRoom(ctx, conv.IMBotID, conv.IMChatID, "本轮咨询已结束（专属群已保留，客户若再次回来提问将继续复用此群；如需彻底清理请发送 /dissolve 或在后台点击「解散专属群」）。")
	}
	if sysMsg != nil {
		s.publishConvEvent(ctx, pid, conv.ID, "message", toMessageResp(sysMsg))
	}
	s.publishConvEvent(ctx, pid, conv.ID, "status", map[string]any{"sessionId": conv.ID, "status": conv.Status})
	return s.GetConversationDetail(ctx, pid, conv.ID)
}

// AdminDissolveRoom 由客服主动解散该会话关联的 IM 专属接待群。
func (s *Service) AdminDissolveRoom(ctx context.Context, req *livechatdto.ConvActionReq) (*livechatdto.ConversationDetailResp, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	conv, err := s.convs.Get(ctx, pid, req.ConversationID)
	if err != nil {
		return nil, err
	}
	if conv == nil {
		return nil, livechatenums.Err(livechatenums.ErrLcNotFound)
	}
	if strings.TrimSpace(conv.IMChatID) != "" && strings.TrimSpace(conv.IMBotID) != "" && s.imBridge != nil {
		if err := s.dissolveSpecificRoom(ctx, pid, conv.ID, conv.IMBotID, conv.IMChatID); err != nil {
			return nil, err
		}
	}
	return s.GetConversationDetail(ctx, pid, conv.ID)
}

func (s *Service) dissolveSpecificRoom(ctx context.Context, projectID, convID, botID, chatID string) error {
	if s.imBridge == nil || strings.TrimSpace(botID) == "" || strings.TrimSpace(chatID) == "" {
		return nil
	}
	if err := s.imBridge.CloseDedicatedRoom(ctx, botID, chatID); err != nil {
		return err
	}
	now := clock.Now(ctx)
	clearedActive := false
	err := s.convs.InProjectTx(ctx, projectID, func(tx *gorm.DB) error {
		if s.rooms != nil {
			if err := s.rooms.DeleteTx(ctx, tx, projectID, botID, chatID); err != nil {
				return err
			}
		}
		cleared, err := s.convs.ClearRoomIfMatchesTx(ctx, tx, projectID, convID, chatID, now)
		if err != nil {
			return err
		}
		clearedActive = cleared
		return nil
	})
	if err != nil {
		return mapRLSErr(err)
	}
	if clearedActive {
		if msg, merr := s.appendMessage(ctx, projectID, convID, livechatenums.SenderSystem, "system", "系统通知", "客服已主动解散该会话的 IM 专属群聊。", "", "", now); merr == nil {
			s.publishConvEvent(ctx, projectID, convID, "message", toMessageResp(msg))
		}
	}
	return nil
}

// HandleIMInbound 挂载在 imbot 的次级入站处理器：优先匹配「一客一专属群」直接回复，再匹配私聊指令与多客户防串线逻辑。
func (s *Service) HandleIMInbound(ctx context.Context, botID string, ev im.InboundEvent) (bool, error) {
	if s == nil || s.imBridge == nil {
		return false, nil
	}
	if ev.ChatType == im.TargetChat {
		return s.handleDedicatedRoomInbound(ctx, botID, ev)
	}
	if ev.ChatType != im.TargetUser {
		return false, nil
	}
	binding, err := s.imBridge.FindBindingByExternal(ctx, botID, ev.SenderID)
	if err != nil || binding == nil || binding.AdminUserID == 0 {
		return false, nil
	}

	text := strings.TrimSpace(ev.Text)
	if text == "" {
		return false, nil
	}

	// 1) 坐席快捷状态与会话指令。
	if handled, replyText := s.handleIMAgentCommand(ctx, binding.AdminUserID, binding.AllowWrite, text); handled {
		_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, replyText)
		return true, nil
	}

	// 2) 私聊认领确认（如 "#101 接待" / "接待 #101" / "#101"）或显式 #短号 回复（如 "#101 您好"）。
	if shortCode, body, isClaimOnly, ok := parseClaimOrShortCodeDM(text); ok {
		if !binding.AllowWrite {
			_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前绑定为只读委托，无法接单或回复访客。")
			return true, nil
		}
		if !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:reply") && !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:takeover") {
			_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前账号缺少在线客服接待/回复权限。")
			return true, nil
		}
		conv := s.findConvByShortCodeAcrossProjects(ctx, shortCode)
		if conv == nil {
			_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, fmt.Sprintf("未找到 #%d 对应的客户会话。", shortCode))
			return true, nil
		}
		if isClaimOnly {
			body = ""
		}
		if err := s.claimAndOpenRoomFromDM(ctx, botID, ev.SenderID, binding.AdminUserID, conv, body); err != nil {
			_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, fmt.Sprintf("处理失败：%v", err))
		}
		return true, nil
	}

	// 3) IM 原生引用回复匹配。
	if strings.TrimSpace(ev.ParentMsgID) != "" {
		if conv := s.findConvByIMParentAcrossProjects(ctx, botID, ev.ParentMsgID); conv != nil {
			if !binding.AllowWrite {
				_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前绑定为只读委托，无法接单或回复访客。")
				return true, nil
			}
			if !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:reply") && !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:takeover") {
				_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前账号缺少在线客服接待/回复权限。")
				return true, nil
			}
			firstReply := text
			if isClaimKeyword(text) {
				firstReply = ""
			}
			if err := s.claimAndOpenRoomFromDM(ctx, botID, ev.SenderID, binding.AdminUserID, conv, firstReply); err != nil {
				_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, fmt.Sprintf("处理失败：%v", err))
			}
			return true, nil
		}
	}

	// 4) 未引用且未写 #短号：仅匹配尚未进入专属群的私聊活跃会话（已拉起专属群的会话由群内独立接待，不占用机器人私聊 AI 助手）。
	allActive := s.listActiveConvsForAdminAcrossProjects(ctx, binding.AdminUserID)
	dmConvs := make([]*livechatmodel.ConversationEntity, 0, len(allActive))
	for _, c := range allActive {
		if strings.TrimSpace(c.IMChatID) == "" {
			dmConvs = append(dmConvs, c)
		}
	}
	if isClaimKeyword(text) {
		if len(dmConvs) > 0 && !binding.AllowWrite {
			_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前绑定为只读委托，无法接单或回复访客。")
			return true, nil
		}
		var pendingDM []*livechatmodel.ConversationEntity
		for _, c := range dmConvs {
			if c.Status == livechatenums.StatusPendingAgent {
				pendingDM = append(pendingDM, c)
			}
		}
		if len(pendingDM) == 1 {
			if !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:reply") && !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:takeover") {
				_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前账号缺少在线客服接待/回复权限。")
				return true, nil
			}
			if err := s.claimAndOpenRoomFromDM(ctx, botID, ev.SenderID, binding.AdminUserID, pendingDM[0], ""); err != nil {
				_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, fmt.Sprintf("接单失败：%v", err))
			}
			return true, nil
		}
		if len(pendingDM) > 1 {
			var choices []string
			for _, c := range pendingDM {
				choices = append(choices, fmt.Sprintf("#%d(%s)", c.ShortCode, c.VisitorName))
			}
			_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID,
				fmt.Sprintf("您当前有 %d 位待认领客户：%s。请回复「#短号 接待」（例如 #%d 接待）。", len(pendingDM), strings.Join(choices, "、"), pendingDM[0].ShortCode))
			return true, nil
		}
	}
	if len(dmConvs) == 0 {
		// 名下没有待私聊回复的客户：放行交给后台 AI 助手（或 /bind 等命令）。
		return false, nil
	}
	if strings.HasPrefix(text, "/") {
		// 以 / 开头（如 /bind、/confirm 等后台指令）放行给 imbot。
		return false, nil
	}
	if !binding.AllowWrite {
		_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前绑定为只读委托，无法接单或回复访客。")
		return true, nil
	}
	if !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:reply") {
		_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, "当前账号缺少在线客服回复权限。")
		return true, nil
	}
	if len(dmConvs) == 1 {
		// 只有 1 位未建群活跃客户，直接快捷回复并接管（支持建群时顺带拉起专属群）。
		if err := s.claimAndOpenRoomFromDM(ctx, botID, ev.SenderID, binding.AdminUserID, dmConvs[0], text); err != nil {
			_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID, fmt.Sprintf("回复客户失败：%v", err))
		}
		return true, nil
	}

	// 并发接待 >= 2 位未建群客户时拒绝盲发，避免回错人造成串线事故。
	var choices []string
	for _, c := range dmConvs {
		choices = append(choices, fmt.Sprintf("#%d(%s)", c.ShortCode, c.VisitorName))
	}
	_, _ = s.imBridge.SendDirectViaBinding(ctx, botID, ev.SenderID,
		fmt.Sprintf("您当前同时有 %d 位待回复客户：%s。为防止回复串线，请「引用」对应客户消息，或回复「#%d 接待」拉起专属群（或以「#101 回复内容」直接发送）。",
			len(dmConvs), strings.Join(choices, "、"), dmConvs[0].ShortCode))
	return true, nil
}

func (s *Service) handleIMAgentCommand(ctx context.Context, adminID uint64, allowWrite bool, text string) (bool, string) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false, ""
	}
	cmd := strings.ToLower(fields[0])
	switch cmd {
	case "/online", "/busy", "/offline":
		if !allowWrite {
			return true, "当前绑定为只读委托，无法切换客服在线状态。"
		}
		if !s.hasIMPerm(ctx, adminID, "livechat:presence") {
			return true, "当前账号缺少在线客服状态切换权限。"
		}
		switch cmd {
		case "/online":
			if _, err := s.SetAgentPresence(ctx, adminID, &livechatdto.PresenceReq{Presence: livechatenums.PresenceOnline}); err != nil {
				return true, fmt.Sprintf("切换状态失败：%v", err)
			}
			return true, "您的在线客服状态已切换为「在线」，可以正常接收新访客咨询。"
		case "/busy":
			if _, err := s.SetAgentPresence(ctx, adminID, &livechatdto.PresenceReq{Presence: livechatenums.PresenceBusy}); err != nil {
				return true, fmt.Sprintf("切换状态失败：%v", err)
			}
			return true, "您的在线客服状态已切换为「忙碌」，新咨询将优先分派给其他同事或 AI 接待。"
		default:
			if _, err := s.SetAgentPresence(ctx, adminID, &livechatdto.PresenceReq{Presence: livechatenums.PresenceOffline}); err != nil {
				return true, fmt.Sprintf("切换状态失败：%v", err)
			}
			return true, "您的在线客服状态已切换为「下线」，访客将自动由 AI 或其他在线客服接待。"
		}
	case "/ai":
		if !allowWrite {
			return true, "当前绑定为只读委托，无法执行交回 AI 操作。"
		}
		if !s.hasIMPerm(ctx, adminID, "livechat:release") {
			return true, "当前账号缺少交回 AI 权限。"
		}
		target := s.resolveCommandTargetConv(ctx, adminID, fields[1:])
		if target == nil {
			return true, "请指定要交回 AI 的会话短号（如 /ai #101），或确保当前有唯一进行中的会话。"
		}
		if (target.Status == livechatenums.StatusHumanHandoff || target.Status == livechatenums.StatusPendingAgent) &&
			target.AssignedAdminID != 0 && target.AssignedAdminID != adminID {
			return true, fmt.Sprintf("会话 #%d 当前由客服「%s」负责，您无权跨坐席交回 AI。", target.ShortCode, s.agentDisplayName(ctx, target.AssignedAdminID))
		}
		if _, err := s.AdminReleaseToAI(ctx, &livechatdto.ConvActionReq{ProjectID: target.ProjectID, ConversationID: target.ID}); err != nil {
			return true, fmt.Sprintf("交回 AI 失败：%v", err)
		}
		return true, fmt.Sprintf("会话 #%d（%s）已交回智能客服托管。", target.ShortCode, target.VisitorName)
	case "/close":
		if !allowWrite {
			return true, "当前绑定为只读委托，无法结束会话。"
		}
		if !s.hasIMPerm(ctx, adminID, "livechat:close") {
			return true, "当前账号缺少结束会话权限。"
		}
		target := s.resolveCommandTargetConv(ctx, adminID, fields[1:])
		if target == nil {
			return true, "请指定要结束的会话短号（如 /close #101），或确保当前有唯一进行中的会话。"
		}
		if (target.Status == livechatenums.StatusHumanHandoff || target.Status == livechatenums.StatusPendingAgent) &&
			target.AssignedAdminID != 0 && target.AssignedAdminID != adminID {
			return true, fmt.Sprintf("会话 #%d 当前由客服「%s」负责，您无权跨坐席结束该会话。", target.ShortCode, s.agentDisplayName(ctx, target.AssignedAdminID))
		}
		if _, err := s.AdminClose(ctx, &livechatdto.ConvActionReq{ProjectID: target.ProjectID, ConversationID: target.ID}); err != nil {
			return true, fmt.Sprintf("结束会话失败：%v", err)
		}
		return true, fmt.Sprintf("会话 #%d（%s）已结束。", target.ShortCode, target.VisitorName)
	default:
		return false, ""
	}
}

func (s *Service) resolveCommandTargetConv(ctx context.Context, adminID uint64, args []string) *livechatmodel.ConversationEntity {
	if len(args) > 0 {
		raw := strings.TrimPrefix(strings.TrimSpace(args[0]), "#")
		if code, err := strconv.Atoi(raw); err == nil && code > 0 {
			return s.findConvByShortCodeAcrossProjects(ctx, code)
		}
	}
	active := s.listActiveConvsForAdminAcrossProjects(ctx, adminID)
	if len(active) == 1 {
		return active[0]
	}
	return nil
}

func isClaimKeyword(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "接待", "接单", "接", "确认", "确认接待", "ok", "accept", "claim", "#接待", "#接单":
		return true
	default:
		return false
	}
}

func parseClaimOrShortCodeDM(text string) (int, string, bool, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, "", false, false
	}
	if strings.HasPrefix(text, "#") {
		rest := text[1:]
		idx := strings.IndexAny(rest, " \t\r\n")
		if idx < 0 {
			if code, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil && code > 0 {
				return code, "", true, true
			}
		} else if idx > 0 {
			if code, err := strconv.Atoi(rest[:idx]); err == nil && code > 0 {
				body := strings.TrimSpace(rest[idx+1:])
				if body == "" || isClaimKeyword(body) {
					return code, "", true, true
				}
				return code, body, false, true
			}
		}
	}
	fields := strings.Fields(text)
	if len(fields) == 2 && isClaimKeyword(fields[0]) {
		rawCode := strings.TrimPrefix(strings.TrimSpace(fields[1]), "#")
		if code, err := strconv.Atoi(rawCode); err == nil && code > 0 {
			return code, "", true, true
		}
	}
	return 0, "", false, false
}

func (s *Service) claimAndOpenRoomFromDM(ctx context.Context, botID, externalUserID string, adminUserID uint64, conv *livechatmodel.ConversationEntity, firstReply string) error {
	if conv == nil {
		return livechatenums.Err(livechatenums.ErrLcNotFound)
	}
	now := clock.Now(ctx)
	firstReply = strings.TrimSpace(firstReply)
	senderName := s.agentDisplayName(ctx, adminUserID)
	var claimRes *livechatmodel.ClaimResult
	var sysMsg, adminMsg *livechatmodel.MessageEntity

	err := s.convs.InProjectTx(ctx, conv.ProjectID, func(tx *gorm.DB) error {
		res, cerr := s.convs.ClaimForReplyTx(ctx, tx, conv.ProjectID, conv.ID, adminUserID, botID, externalUserID, "", previewRunes(firstReply, 120), now)
		if cerr != nil || res == nil {
			return cerr
		}
		claimRes = res
		if !res.Claimed || res.Closed {
			return nil
		}
		if res.PrevStatus != livechatenums.StatusHumanHandoff {
			sm := &livechatmodel.MessageEntity{
				ProjectID:      conv.ProjectID,
				ConversationID: res.Conv.ID,
				SenderType:     livechatenums.SenderSystem,
				SenderID:       "system",
				SenderName:     "系统通知",
				Content:        fmt.Sprintf("真人客服「%s」已接入为您服务。", senderName),
				CreatedAt:      now,
			}
			if serr := s.msgs.CreateTx(ctx, tx, sm); serr != nil {
				return serr
			}
			sysMsg = sm
		}
		if firstReply != "" {
			m := &livechatmodel.MessageEntity{
				ProjectID:      conv.ProjectID,
				ConversationID: res.Conv.ID,
				SenderType:     livechatenums.SenderAdmin,
				SenderID:       strconv.FormatUint(adminUserID, 10),
				SenderName:     senderName,
				Content:        firstReply,
				CreatedAt:      now,
			}
			if merr := s.msgs.CreateTx(ctx, tx, m); merr != nil {
				return merr
			}
			adminMsg = m
		}
		return nil
	})
	if err != nil {
		return err
	}
	if claimRes == nil || claimRes.Conv == nil {
		return livechatenums.Err(livechatenums.ErrLcNotFound)
	}
	if claimRes.Closed {
		if _, serr := s.imBridge.SendDirectViaBinding(ctx, botID, externalUserID,
			fmt.Sprintf("客户 #%d 会话已结束，无需接待。", claimRes.Conv.ShortCode)); serr != nil {
			logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("admin_id", adminUserID).With("err", serr).Warn("发送会话已结束 IM 回执失败")
		}
		return nil
	}
	if !claimRes.Claimed {
		if _, serr := s.imBridge.SendDirectViaBinding(ctx, botID, externalUserID,
			fmt.Sprintf("客户 #%d（%s）已被客服「%s」抢先接手服务。", claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, s.agentDisplayName(ctx, claimRes.OwnerAdminID))); serr != nil {
			logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("admin_id", adminUserID).With("err", serr).Warn("发送会话已被认领 IM 回执失败")
		}
		return nil
	}

	if ag, gerr := s.agents.Get(ctx, adminUserID); gerr != nil {
		logger.Scene("livechat").With("admin_id", adminUserID).With("err", gerr).Warn("读取坐席状态失败，跳过重置超时计数")
	} else {
		curPresence := livechatenums.PresenceOnline
		if ag != nil && ag.Presence != "" {
			curPresence = ag.Presence
		}
		if uerr := s.agents.UpsertPresence(ctx, adminUserID, curPresence, true, now); uerr != nil {
			logger.Scene("livechat").With("admin_id", adminUserID).With("err", uerr).Warn("更新坐席在线状态并重置超时计数失败")
		}
	}

	if sysMsg != nil {
		s.publishConvEvent(ctx, conv.ProjectID, claimRes.Conv.ID, "message", toMessageResp(sysMsg))
	}
	if adminMsg != nil {
		s.publishConvEvent(ctx, conv.ProjectID, claimRes.Conv.ID, "message", toMessageResp(adminMsg))
	}
	s.publishConvEvent(ctx, conv.ProjectID, claimRes.Conv.ID, "status", map[string]any{
		"sessionId":       claimRes.Conv.ID,
		"status":          claimRes.Conv.Status,
		"assignedAdminId": claimRes.Conv.AssignedAdminID,
	})

	// 判断是否需要为本次接单绑定/拉起或复用当前销售的专属群。
	needRoom := strings.TrimSpace(claimRes.Conv.IMChatID) == ""
	if !needRoom && s.rooms != nil {
		if rm, rerr := s.rooms.GetByBotChat(ctx, conv.ProjectID, claimRes.Conv.IMBotID, claimRes.Conv.IMChatID); rerr != nil || rm == nil || rm.AdminUserID != adminUserID {
			needRoom = true
		}
	}

	var chatID string
	var roomBotID string
	var roomExtUserID string
	var reusedConvID string
	var roomSupported bool
	var reused bool
	if needRoom {
		// 1) 优先复用该销售与访客之间尚未解散的专属群。
		if s.rooms != nil {
			if existing, rerr := s.rooms.FindLatestByVisitorAndAdmin(ctx, conv.ProjectID, claimRes.Conv.VisitorKey, adminUserID); rerr == nil && existing != nil && existing.IMChatID != "" && existing.IMBotID != "" {
				revisitText := fmt.Sprintf("[已确认接入客户 #%d]\n访客：%s\n%s\n\n已复用本专属群并切换真人服务（网站 AI 已静音）；直接在本群打字即可回复客户，`/dissolve` 主动解散本群。",
					claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, s.buildVisitorSummaryForIM(ctx, claimRes.Conv))
				if _, serr := s.imBridge.SendToRoom(ctx, existing.IMBotID, existing.IMChatID, revisitText); serr == nil {
					chatID = existing.IMChatID
					roomBotID = existing.IMBotID
					// 跨机器人复用旧群时使用该群归属的 externalUserID，避免 botID 与 externalUserID 错配。
					if strings.TrimSpace(existing.ExternalUserID) != "" {
						roomExtUserID = strings.TrimSpace(existing.ExternalUserID)
					} else {
						roomExtUserID = externalUserID
					}
					reusedConvID = existing.ConversationID
					roomSupported = true
					reused = true
				}
			}
		}
		// 2) 无旧群则新建专属群。
		if chatID == "" {
			roomName := fmt.Sprintf("客户 | %s (#%d)", claimRes.Conv.VisitorName, claimRes.Conv.ShortCode)
			bID, bExtID, cID, sup, rerr := s.imBridge.OpenDedicatedRoom(ctx, adminUserID, roomName, "go_wp 在线客服一客一专属接待群")
			if sup && rerr == nil && cID != "" {
				roomSupported = true
				chatID = cID
				if bID != "" {
					roomBotID = bID
				} else {
					roomBotID = botID
				}
				if strings.TrimSpace(bExtID) != "" {
					roomExtUserID = strings.TrimSpace(bExtID)
				} else {
					roomExtUserID = externalUserID
				}
			}
		}
		if roomSupported && chatID != "" {
			if !reused {
				summary := s.buildVisitorSummaryForIM(ctx, claimRes.Conv)
				roomNotice := fmt.Sprintf("[已接管客户 #%d]\n访客：%s\n%s\n\n网站 AI 已停止自动回复；直接在本群打字即可与客户沟通（`// 备注` 仅群内可见，`/ai` 交回智能客服，`/close` 结束本轮咨询，`/dissolve` 主动解散本群）。",
					claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, summary)
				if _, serr := s.imBridge.SendToRoom(ctx, roomBotID, chatID, roomNotice); serr != nil {
					if cerr := s.imBridge.CloseDedicatedRoom(ctx, roomBotID, chatID); cerr != nil {
						logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("chat_id", chatID).With("err", cerr).
							Warn("专属群首条通知发送失败后解散群失败")
					}
					chatID = ""
				}
			}
		}
		if chatID != "" {
			claimRes.Conv.IMBotID = roomBotID
			claimRes.Conv.IMExternalUserID = roomExtUserID
			claimRes.Conv.IMChatID = chatID
			claimRes.Conv.UpdatedAt = now
			persistErr := s.convs.InProjectTx(ctx, conv.ProjectID, func(tx *gorm.DB) error {
				if reusedConvID != "" && reusedConvID != claimRes.Conv.ID {
					if _, perr := s.convs.ClearRoomIfMatchesTx(ctx, tx, conv.ProjectID, reusedConvID, chatID, now); perr != nil {
						return perr
					}
				}
				if err := s.convs.BindRoomTx(ctx, tx, conv.ProjectID, claimRes.Conv.ID, roomBotID, roomExtUserID, chatID, now); err != nil {
					return err
				}
				if s.rooms != nil {
					return s.rooms.UpsertTx(ctx, tx, &livechatmodel.RoomEntity{
						ProjectID:      conv.ProjectID,
						IMBotID:        roomBotID,
						IMChatID:       chatID,
						ConversationID: claimRes.Conv.ID,
						VisitorKey:     claimRes.Conv.VisitorKey,
						AdminUserID:    adminUserID,
						ExternalUserID: roomExtUserID,
						CreatedAt:      now,
						UpdatedAt:      now,
					})
				}
				return nil
			})
			if persistErr != nil {
				return mapRLSErr(persistErr)
			}
			if claimRes.PrevChatID != "" && claimRes.PrevChatID != chatID && claimRes.PrevBotID != "" {
				if _, serr := s.imBridge.SendToRoom(ctx, claimRes.PrevBotID, claimRes.PrevChatID,
					fmt.Sprintf("客户 #%d（%s）已被客服「%s」接手服务，本群已暂停转发消息。", claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, senderName)); serr != nil {
					logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("chat_id", claimRes.PrevChatID).With("err", serr).Warn("通知原专属群暂停转发失败")
				}
			}
			if _, serr := s.imBridge.SendDirectViaBinding(ctx, botID, externalUserID,
				fmt.Sprintf("已成功接管客户 #%d（%s），专属接待群「客户 | %s (#%d)」已就绪，请前往该群直接沟通（网站 AI 已自动静音）。",
					claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, claimRes.Conv.VisitorName, claimRes.Conv.ShortCode)); serr != nil {
				logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("admin_id", adminUserID).With("err", serr).Warn("发送专属群就绪 IM 回执失败")
			}
			return nil
		}
	} else if firstReply == "" && strings.TrimSpace(claimRes.Conv.IMChatID) != "" {
		if _, serr := s.imBridge.SendDirectViaBinding(ctx, botID, externalUserID,
			fmt.Sprintf("您已在负责客户 #%d（%s），请直接前往专属群「客户 | %s (#%d)」沟通。",
				claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, claimRes.Conv.VisitorName, claimRes.Conv.ShortCode)); serr != nil {
			logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("admin_id", adminUserID).With("err", serr).Warn("发送已在负责提示 IM 回执失败")
		}
		return nil
	}

	if firstReply == "" {
		if _, serr := s.imBridge.SendDirectViaBinding(ctx, botID, externalUserID,
			fmt.Sprintf("已成功接管客户 #%d（%s），当前平台请直接在本私聊中回复客户（多客户请引用消息或以 #%d 内容发送）。",
				claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, claimRes.Conv.ShortCode)); serr != nil {
			logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("admin_id", adminUserID).With("err", serr).Warn("发送私聊接管成功 IM 回执失败")
		}
	}
	return nil
}

func (s *Service) projectIDsSafe(ctx context.Context) []string {
	if s.projects == nil {
		return nil
	}
	ids, err := s.projects.ListProjectIDs(ctx)
	if err != nil {
		return nil
	}
	return ids
}

func (s *Service) findConvByShortCodeAcrossProjects(ctx context.Context, shortCode int) *livechatmodel.ConversationEntity {
	var found *livechatmodel.ConversationEntity
	hits := 0
	for _, pid := range s.projectIDsSafe(ctx) {
		conv, err := s.convs.GetByShortCode(ctx, pid, shortCode)
		if err == nil && conv != nil {
			hits++
			if hits > 1 {
				logger.Scene("livechat").With("shortCode", shortCode).Warn("多工程命中同一短码，拒绝盲选以免串线")
				return nil
			}
			found = conv
		}
	}
	return found
}

func (s *Service) findConvByIMParentAcrossProjects(ctx context.Context, botID, parentMsgID string) *livechatmodel.ConversationEntity {
	for _, pid := range s.projectIDsSafe(ctx) {
		msg, err := s.msgs.FindByIMRef(ctx, pid, botID, parentMsgID)
		if err == nil && msg != nil {
			conv, cerr := s.convs.Get(ctx, pid, msg.ConversationID)
			if cerr == nil && conv != nil {
				return conv
			}
		}
	}
	return nil
}

func (s *Service) findRoomConvAcrossProjects(ctx context.Context, botID, chatID string) *livechatmodel.ConversationEntity {
	for _, pid := range s.projectIDsSafe(ctx) {
		if s.rooms != nil {
			if rm, err := s.rooms.GetByBotChat(ctx, pid, botID, chatID); err == nil && rm != nil {
				if conv, cerr := s.convs.Get(ctx, pid, rm.ConversationID); cerr == nil && conv != nil {
					return conv
				}
			}
		}
		if conv, err := s.convs.GetByIMChatID(ctx, pid, botID, chatID); err == nil && conv != nil {
			return conv
		}
	}
	return nil
}

func (s *Service) agentDisplayName(ctx context.Context, adminID uint64) string {
	if adminID == 0 {
		return ""
	}
	if name := strings.TrimSpace(s.resolveAdminNames(ctx, []uint64{adminID})[adminID]); name != "" {
		return name
	}
	return fmt.Sprintf("客服 #%d", adminID)
}

func (s *Service) handleDedicatedRoomInbound(ctx context.Context, botID string, ev im.InboundEvent) (bool, error) {
	chatID := strings.TrimSpace(ev.ChatID)
	if chatID == "" {
		return false, nil
	}
	conv := s.findRoomConvAcrossProjects(ctx, botID, chatID)
	if conv == nil {
		return false, nil
	}
	binding, err := s.imBridge.FindBindingByExternal(ctx, botID, ev.SenderID)
	if err != nil || binding == nil || binding.AdminUserID == 0 {
		// 专属访客群仅允许已绑定客服向访客传话，阻止无关群成员消息转给 AI。
		return true, nil
	}
	text := stripLeadingMentionTag(strings.TrimSpace(ev.Text))
	if text == "" {
		return true, nil
	}
	if strings.HasPrefix(text, "//") {
		// `//` 内部协同备注仅留在群内，不转发给访客。
		return true, nil
	}
	if !binding.AllowWrite {
		_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, "当前绑定为只读委托，无法向访客发消息或执行群管理指令。")
		return true, nil
	}
	fields := strings.Fields(text)
	if len(fields) > 0 {
		switch strings.ToLower(fields[0]) {
		case "/dissolve", "/disband", "/解散":
			if !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:dissolve_room") {
				_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, "当前账号缺少解散专属群权限。")
				return true, nil
			}
			if (conv.Status == livechatenums.StatusHumanHandoff || conv.Status == livechatenums.StatusPendingAgent) &&
				conv.AssignedAdminID != 0 && conv.AssignedAdminID != binding.AdminUserID {
				_, _ = s.imBridge.SendToRoom(ctx, botID, chatID,
					fmt.Sprintf("该客户当前已由客服「%s」接入服务中，无法从本群解散。", s.agentDisplayName(ctx, conv.AssignedAdminID)))
				return true, nil
			}
			if derr := s.dissolveSpecificRoom(ctx, conv.ProjectID, conv.ID, botID, chatID); derr != nil {
				_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, fmt.Sprintf("解散专属群失败：%v", derr))
			}
			return true, nil
		case "/close", "/ai":
			cmd := strings.ToLower(fields[0])
			perm := "livechat:release"
			if cmd == "/close" {
				perm = "livechat:close"
			}
			if !s.hasIMPerm(ctx, binding.AdminUserID, perm) {
				_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, "当前账号缺少执行该会话操作权限。")
				return true, nil
			}
			if (conv.Status == livechatenums.StatusHumanHandoff || conv.Status == livechatenums.StatusPendingAgent) &&
				conv.AssignedAdminID != 0 && conv.AssignedAdminID != binding.AdminUserID {
				_, _ = s.imBridge.SendToRoom(ctx, botID, chatID,
					fmt.Sprintf("该客户当前已由客服「%s」接入服务中，无法从本群操作。", s.agentDisplayName(ctx, conv.AssignedAdminID)))
				return true, nil
			}
			if cmd == "/close" {
				if _, err := s.AdminClose(ctx, &livechatdto.ConvActionReq{ProjectID: conv.ProjectID, ConversationID: conv.ID}); err != nil {
					_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, fmt.Sprintf("结束会话失败：%v", err))
				}
			} else {
				if _, err := s.AdminReleaseToAI(ctx, &livechatdto.ConvActionReq{ProjectID: conv.ProjectID, ConversationID: conv.ID}); err != nil {
					_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, fmt.Sprintf("交回 AI 失败：%v", err))
				}
			}
			return true, nil
		}
	}
	if !s.hasIMPerm(ctx, binding.AdminUserID, "livechat:reply") {
		_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, "当前账号缺少在线客服回复权限。")
		return true, nil
	}
	if conv.Status == livechatenums.StatusClosed {
		_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, "该会话已结束，消息未发送给访客（客户若再次回来提问会重新激活本群；如需清理请发 /dissolve）。")
		return true, nil
	}
	if err := s.replyAndClaimFromRoom(ctx, conv.ProjectID, binding.AdminUserID, conv.ID, botID, binding.ExternalUserID, chatID, text); err != nil {
		_, _ = s.imBridge.SendToRoom(ctx, botID, chatID, fmt.Sprintf("回复访客失败：%v", err))
	}
	return true, nil
}

func (s *Service) replyAndClaimFromRoom(ctx context.Context, projectID string, adminUserID uint64, convID, botID, extUserID, chatID, content string) error {
	now := clock.Now(ctx)
	content = strings.TrimSpace(content)
	senderName := s.agentDisplayName(ctx, adminUserID)
	var claimRes *livechatmodel.ClaimResult
	var sysMsg *livechatmodel.MessageEntity
	var msg *livechatmodel.MessageEntity

	err := s.convs.InProjectTx(ctx, projectID, func(tx *gorm.DB) error {
		res, cerr := s.convs.ClaimForReplyTx(ctx, tx, projectID, convID, adminUserID, botID, extUserID, chatID, previewRunes(content, 120), now)
		if cerr != nil || res == nil {
			return cerr
		}
		claimRes = res
		if !res.Claimed || res.Closed {
			return nil
		}
		if res.PrevStatus != livechatenums.StatusHumanHandoff {
			sm := &livechatmodel.MessageEntity{
				ProjectID:      projectID,
				ConversationID: res.Conv.ID,
				SenderType:     livechatenums.SenderSystem,
				SenderID:       "system",
				SenderName:     "系统通知",
				Content:        fmt.Sprintf("真人客服「%s」已接入为您服务。", senderName),
				CreatedAt:      now,
			}
			if serr := s.msgs.CreateTx(ctx, tx, sm); serr != nil {
				return serr
			}
			sysMsg = sm
		}
		m := &livechatmodel.MessageEntity{
			ProjectID:      projectID,
			ConversationID: res.Conv.ID,
			SenderType:     livechatenums.SenderAdmin,
			SenderID:       strconv.FormatUint(adminUserID, 10),
			SenderName:     senderName,
			Content:        content,
			CreatedAt:      now,
		}
		if merr := s.msgs.CreateTx(ctx, tx, m); merr != nil {
			return merr
		}
		msg = m
		if s.rooms != nil {
			return s.rooms.UpsertTx(ctx, tx, &livechatmodel.RoomEntity{
				ProjectID:      projectID,
				IMBotID:        botID,
				IMChatID:       chatID,
				ConversationID: res.Conv.ID,
				VisitorKey:     res.Conv.VisitorKey,
				AdminUserID:    adminUserID,
				ExternalUserID: extUserID,
				CreatedAt:      now,
				UpdatedAt:      now,
			})
		}
		return nil
	})
	if err != nil {
		return err
	}
	if claimRes == nil || claimRes.Conv == nil {
		return livechatenums.Err(livechatenums.ErrLcNotFound)
	}
	if claimRes.Closed {
		if _, serr := s.imBridge.SendToRoom(ctx, botID, chatID, "该会话已结束，消息未发送给访客（客户若再次回来提问会重新激活本群；如需清理请发 /dissolve）。"); serr != nil {
			logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("chat_id", chatID).With("err", serr).Warn("发送会话已结束群回执失败")
		}
		return nil
	}
	if !claimRes.Claimed {
		if _, serr := s.imBridge.SendToRoom(ctx, botID, chatID,
			fmt.Sprintf("该客户当前已由客服「%s」接入服务中，本条消息未发送给访客。", s.agentDisplayName(ctx, claimRes.OwnerAdminID))); serr != nil {
			logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("chat_id", chatID).With("err", serr).Warn("发送会话已由他人接入群回执失败")
		}
		return nil
	}

	if ag, gerr := s.agents.Get(ctx, adminUserID); gerr != nil {
		logger.Scene("livechat").With("admin_id", adminUserID).With("err", gerr).Warn("读取坐席状态失败，跳过重置超时计数")
	} else {
		curPresence := livechatenums.PresenceOnline
		if ag != nil && ag.Presence != "" {
			curPresence = ag.Presence
		}
		if uerr := s.agents.UpsertPresence(ctx, adminUserID, curPresence, true, now); uerr != nil {
			logger.Scene("livechat").With("admin_id", adminUserID).With("err", uerr).Warn("更新坐席在线状态并重置超时计数失败")
		}
	}

	if sysMsg != nil {
		s.publishConvEvent(ctx, projectID, claimRes.Conv.ID, "message", toMessageResp(sysMsg))
	}
	if msg != nil {
		s.publishConvEvent(ctx, projectID, claimRes.Conv.ID, "message", toMessageResp(msg))
	}
	s.publishConvEvent(ctx, projectID, claimRes.Conv.ID, "status", map[string]any{
		"sessionId":       claimRes.Conv.ID,
		"status":          claimRes.Conv.Status,
		"assignedAdminId": claimRes.Conv.AssignedAdminID,
	})
	if claimRes.PrevChatID != "" && claimRes.PrevChatID != chatID && claimRes.PrevBotID != "" {
		if _, serr := s.imBridge.SendToRoom(ctx, claimRes.PrevBotID, claimRes.PrevChatID,
			fmt.Sprintf("客户 #%d（%s）已被客服「%s」接手服务，本群已暂停转发消息。", claimRes.Conv.ShortCode, claimRes.Conv.VisitorName, senderName)); serr != nil {
			logger.Scene("livechat").With("conv_id", claimRes.Conv.ID).With("chat_id", claimRes.PrevChatID).With("err", serr).Warn("通知原专属群暂停转发失败")
		}
	}
	return nil
}

// stripLeadingMentionTag 剔除飞书群聊消息开头常见的 @_user_N 占位标记。
func stripLeadingMentionTag(s string) string {
	for strings.HasPrefix(s, "@_user_") {
		rest := strings.TrimPrefix(s, "@_user_")
		idx := 0
		for idx < len(rest) && rest[idx] >= '0' && rest[idx] <= '9' {
			idx++
		}
		if idx == 0 {
			break
		}
		s = strings.TrimSpace(rest[idx:])
	}
	return s
}

func (s *Service) listActiveConvsForAdminAcrossProjects(ctx context.Context, adminID uint64) []*livechatmodel.ConversationEntity {
	var all []*livechatmodel.ConversationEntity
	for _, pid := range s.projectIDsSafe(ctx) {
		rows, err := s.convs.ListActiveByAdmin(ctx, pid, adminID)
		if err == nil && len(rows) > 0 {
			all = append(all, rows...)
		}
	}
	return all
}
