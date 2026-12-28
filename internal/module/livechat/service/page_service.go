package livechatservice

import (
	"context"
	"strings"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatmodel "go_wp/internal/module/livechat/model"
	"go_wp/pkg/pagination"
)

// PermissionsSnapshot 只保留影响实际读取范围的权限，操作表单由资源授权与状态共同控制。
type PermissionsSnapshot struct {
	CanDetail   bool
	CanPresence bool
}

func (s *Service) pageProjects(ctx context.Context, explicit string) ([]livechatdto.ProjectOption, string, error) {
	if s.projects == nil {
		return nil, "", livechatenums.Err(livechatenums.ErrLcNoProject)
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, "", err
	}
	opts := make([]livechatdto.ProjectOption, 0, len(list))
	for _, p := range list {
		opts = append(opts, livechatdto.ProjectOption{ID: p.ID, Name: p.Name})
	}
	if strings.TrimSpace(explicit) == "" && len(opts) > 0 {
		return opts, opts[0].ID, nil
	}
	pid, err := s.resolveProjectID(ctx, explicit)
	return opts, pid, err
}

func (s *Service) ResolveAdminProject(ctx context.Context, explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return s.resolveProjectID(ctx, explicit)
	}
	_, pid, err := s.pageProjects(ctx, explicit)
	return pid, err
}

func (s *Service) listConversations(ctx context.Context, pid string, q *livechatdto.ConvListQuery, canDetail bool) (*pagination.Result[livechatdto.ConversationResp], error) {
	filter := livechatmodel.ConversationListFilter{
		Status: q.Status, CanDetail: canDetail,
		Keyword: q.Keyword,
	}
	page, limit := pagination.NormalizePageParams(q.Page, q.Limit, 20, 100)
	total, rows, err := s.convs.ListPage(ctx, pid, filter, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, page, limit)
	adminIDs := make([]uint64, 0, len(rows))
	for _, r := range rows {
		if r.AssignedAdminID > 0 {
			adminIDs = append(adminIDs, r.AssignedAdminID)
		}
	}
	adminNames := s.resolveAdminNames(ctx, adminIDs)
	items := make([]livechatdto.ConversationResp, 0, len(rows))
	for _, r := range rows {
		items = append(items, toConversationResp(r, adminNames))
	}
	res := pagination.Result[livechatdto.ConversationResp]{Items: items, PageFacts: pg}
	return &res, nil
}

// GetConversationDetail 返回单个会话的详情与非空消息列表。
func (s *Service) GetConversationDetail(ctx context.Context, projectID, convID string) (*livechatdto.ConversationDetailResp, error) {
	pid, err := s.ResolveAdminProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return s.conversationDetail(ctx, pid, convID)
}

func (s *Service) conversationDetail(ctx context.Context, pid, convID string) (*livechatdto.ConversationDetailResp, error) {
	if err := validateUUIDParam(convID); err != nil {
		return nil, err
	}
	conv, err := s.convs.Get(ctx, pid, convID)
	if err != nil {
		return nil, err
	}
	if conv == nil {
		return nil, livechatenums.Err(livechatenums.ErrLcNotFound)
	}
	rows, err := s.msgs.ListByConversation(ctx, pid, conv.ID, 300)
	if err != nil {
		return nil, err
	}
	msgs := make([]livechatdto.MessageResp, 0, len(rows))
	for _, r := range rows {
		// 过滤内部 IM 引用关联标记行（内容为空），保持界面纯净。
		if r.SenderID == "im_ref" && strings.TrimSpace(r.Content) == "" {
			continue
		}
		msgs = append(msgs, toMessageResp(r))
	}
	adminNames := s.resolveAdminNames(ctx, []uint64{conv.AssignedAdminID})
	cResp := toConversationResp(conv, adminNames)
	return &livechatdto.ConversationDetailResp{
		ProjectID:       pid,
		Conversation:    &cResp,
		Messages:        msgs,
		CanReply:        conv.Status != livechatenums.StatusClosed,
		CanTakeover:     conv.Status != livechatenums.StatusClosed && conv.Status != livechatenums.StatusHumanHandoff,
		CanRelease:      conv.Status == livechatenums.StatusHumanHandoff || conv.Status == livechatenums.StatusPendingAgent,
		CanClose:        conv.Status != livechatenums.StatusClosed,
		CanDissolveRoom: strings.TrimSpace(conv.IMChatID) != "",
	}, nil
}

// ConversationsPageData 聚合营销→在线客服工作台页面数据。
func (s *Service) ConversationsPageData(ctx context.Context, adminUserID uint64, q *livechatdto.ConvListQuery, perm PermissionsSnapshot) (*livechatdto.ConversationsPageResp, error) {
	if q == nil {
		q = &livechatdto.ConvListQuery{}
	}
	projects, pid, err := s.pageProjects(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}
	listRes, err := s.listConversations(ctx, pid, q, perm.CanDetail)
	if err != nil {
		return nil, err
	}
	var presence string
	if perm.CanPresence {
		agent, err := s.GetAgentStatus(ctx, adminUserID)
		if err != nil {
			return nil, err
		}
		presence = agent.Presence
	}

	var selected *livechatdto.ConversationDetailResp
	if perm.CanDetail {
		selectedID := strings.TrimSpace(q.ConversationID)
		if selectedID == "" && len(listRes.Items) > 0 {
			selectedID = listRes.Items[0].ID
		}
		if selectedID != "" {
			selected, err = s.conversationDetail(ctx, pid, selectedID)
			if err != nil {
				return nil, err
			}
		}
	}

	return &livechatdto.ConversationsPageResp{
		Projects:      projects,
		ProjectID:     pid,
		StatusFilter:  strings.TrimSpace(q.Status),
		Keyword:       strings.TrimSpace(q.Keyword),
		AgentPresence: presence,
		Conversations: *listRes,
		Selected:      selected,
		CanDetail:     perm.CanDetail,
		CanPresence:   perm.CanPresence,
	}, nil
}

// SettingsPageData 聚合营销→客服设置页面数据。
func (s *Service) SettingsPageData(ctx context.Context, explicitProjectID string) (*livechatdto.SettingsPageResp, error) {
	projects, pid, err := s.pageProjects(ctx, explicitProjectID)
	if err != nil {
		return nil, err
	}
	st, err := s.settingsForProject(ctx, pid)
	if err != nil {
		return nil, err
	}
	return &livechatdto.SettingsPageResp{
		Projects:  projects,
		ProjectID: pid,
		Settings:  *st,
	}, nil
}
