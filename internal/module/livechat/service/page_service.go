package livechatservice

import (
	"context"
	"strings"

	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatmodel "go_wp/internal/module/livechat/model"
	"go_wp/pkg/pagination"
)

// PermissionsSnapshot 描述当前登录管理员在在线客服页上的按钮权限快照。
type PermissionsSnapshot struct {
	CanReply        bool
	CanTakeover     bool
	CanRelease      bool
	CanClose        bool
	CanDissolveRoom bool
	CanPresence     bool
	CanSave         bool
}

// PermissionsFromCodes 把授权码集合投影成页面与详情所需的按钮权限快照。
func PermissionsFromCodes(codes []string) PermissionsSnapshot {
	set := make(map[string]bool, len(codes))
	for _, code := range codes {
		set[code] = true
	}
	return PermissionsSnapshot{
		CanReply:        set["livechat:reply"],
		CanTakeover:     set["livechat:takeover"],
		CanRelease:      set["livechat:release"],
		CanClose:        set["livechat:close"],
		CanDissolveRoom: set["livechat:dissolve_room"],
		CanPresence:     set["livechat:presence"],
		CanSave:         set["livechat:settings_save"],
	}
}

func (s *Service) projectOptions(ctx context.Context) ([]livechatdto.ProjectOption, string) {
	if s.projects == nil {
		return nil, ""
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, ""
	}
	opts := make([]livechatdto.ProjectOption, 0, len(list))
	for _, p := range list {
		opts = append(opts, livechatdto.ProjectOption{ID: p.ID, Name: p.Name})
	}
	selected := ""
	if len(opts) > 0 {
		selected = opts[0].ID
	}
	return opts, selected
}

// ResolveAdminProject 解析管理员选择的工程 ID（空时在单工程下自动选中）。
func (s *Service) ResolveAdminProject(ctx context.Context, explicit string) (string, error) {
	if pid := strings.TrimSpace(explicit); pid != "" {
		return s.resolveProjectID(ctx, pid)
	}
	_, fallback := s.projectOptions(ctx)
	if fallback != "" {
		return fallback, nil
	}
	return s.resolveProjectID(ctx, "")
}

// ListConversations 分页查询后台会话列表，供 JSON API 与页面复用。
func (s *Service) ListConversations(ctx context.Context, q *livechatdto.ConvListQuery) (*pagination.Result[livechatdto.ConversationResp], string, error) {
	if q == nil {
		q = &livechatdto.ConvListQuery{}
	}
	pid, err := s.ResolveAdminProject(ctx, q.ProjectID)
	if err != nil {
		return nil, "", err
	}
	filter := livechatmodel.ConversationListFilter{
		Status:  q.Status,
		Keyword: q.Keyword,
		Page:    q.GetPage(),
		Limit:   q.GetLimit(),
	}
	total, rows, err := s.convs.ListPage(ctx, pid, filter)
	if err != nil {
		return nil, "", err
	}
	pg := pagination.NewPage(total, filter.Page, filter.Limit)
	if total > 0 && pg.Page != filter.Page {
		filter.Page = pg.Page
		_, rows, err = s.convs.ListPage(ctx, pid, filter)
		if err != nil {
			return nil, "", err
		}
	}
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
	return &res, pid, nil
}

// GetConversationDetail 返回单个会话的详情与非空消息列表。
func (s *Service) GetConversationDetail(ctx context.Context, projectID, convID string) (*livechatdto.ConversationDetailResp, error) {
	pid, err := s.ResolveAdminProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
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
	projects, _ := s.projectOptions(ctx)
	listRes, pid, err := s.ListConversations(ctx, q)
	if err != nil {
		return nil, err
	}
	agentSt, _ := s.GetAgentStatus(ctx, adminUserID)
	presence := livechatenums.PresenceOnline
	if agentSt != nil && agentSt.Presence != "" {
		presence = agentSt.Presence
	}

	var selected *livechatdto.ConversationDetailResp
	selectedID := strings.TrimSpace(q.ConversationID)
	if selectedID == "" && listRes != nil && len(listRes.Items) > 0 {
		selectedID = listRes.Items[0].ID
	}
	if selectedID != "" {
		if detail, derr := s.GetConversationDetail(ctx, pid, selectedID); derr == nil && detail != nil {
			detail.CanReply = detail.CanReply && perm.CanReply
			detail.CanTakeover = detail.CanTakeover && perm.CanTakeover
			detail.CanRelease = detail.CanRelease && perm.CanRelease
			detail.CanClose = detail.CanClose && perm.CanClose
			detail.CanDissolveRoom = detail.CanDissolveRoom && perm.CanDissolveRoom
			selected = detail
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
		CanReply:      perm.CanReply,
		CanTakeover:   perm.CanTakeover,
		CanRelease:    perm.CanRelease,
		CanClose:      perm.CanClose,
		CanPresence:   perm.CanPresence,
	}, nil
}

// SettingsPageData 聚合营销→客服设置页面数据。
func (s *Service) SettingsPageData(ctx context.Context, explicitProjectID string, perm PermissionsSnapshot) (*livechatdto.SettingsPageResp, error) {
	projects, _ := s.projectOptions(ctx)
	pid, err := s.ResolveAdminProject(ctx, explicitProjectID)
	if err != nil {
		return nil, err
	}
	st, err := s.GetSettings(ctx, pid)
	if err != nil {
		return nil, err
	}
	return &livechatdto.SettingsPageResp{
		Projects:  projects,
		ProjectID: pid,
		Settings:  *st,
		CanSave:   perm.CanSave,
	}, nil
}
