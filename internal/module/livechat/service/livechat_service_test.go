package livechatservice

import (
	"context"
	"go_wp/pkg/pagination"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aienums "go_wp/internal/module/ai/enums"
	imbotcontract "go_wp/internal/module/imbot/contract"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatmodel "go_wp/internal/module/livechat/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/clock"
	"go_wp/pkg/im"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/realtime"
)

// --- 内存持久化桩 ---

type memSettingsStore struct {
	mu   sync.Mutex
	rows map[string]*livechatmodel.SettingsEntity
}

func newMemSettingsStore() *memSettingsStore {
	return &memSettingsStore{rows: make(map[string]*livechatmodel.SettingsEntity)}
}

func (s *memSettingsStore) Get(_ context.Context, projectID string) (*livechatmodel.SettingsEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[projectID]; ok {
		cp := *r
		return &cp, nil
	}
	return nil, nil
}

func (s *memSettingsStore) Upsert(_ context.Context, projectID string, e *livechatmodel.SettingsEntity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *e
	s.rows[projectID] = &cp
	return nil
}

type memAgentStore struct {
	mu   sync.Mutex
	rows map[uint64]*livechatmodel.AgentEntity
}

func newMemAgentStore() *memAgentStore {
	return &memAgentStore{rows: make(map[uint64]*livechatmodel.AgentEntity)}
}

func (s *memAgentStore) Get(_ context.Context, adminUserID uint64) (*livechatmodel.AgentEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[adminUserID]; ok {
		cp := *r
		return &cp, nil
	}
	return nil, nil
}

func (s *memAgentStore) ListByAdminIDs(_ context.Context, ids []uint64) (map[uint64]*livechatmodel.AgentEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[uint64]*livechatmodel.AgentEntity, len(ids))
	for _, id := range ids {
		if r, ok := s.rows[id]; ok {
			cp := *r
			out[id] = &cp
		}
	}
	return out, nil
}

func (s *memAgentStore) UpsertPresence(_ context.Context, adminUserID uint64, presence string, resetTimeouts bool, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[adminUserID]
	if !ok {
		r = &livechatmodel.AgentEntity{AdminUserID: adminUserID}
		s.rows[adminUserID] = r
	}
	r.Presence = presence
	r.LastActiveAt = &now
	r.UpdatedAt = now
	if resetTimeouts {
		r.ConsecutiveTimeouts = 0
	}
	return nil
}

func (s *memAgentStore) RecordTimeout(_ context.Context, adminUserID uint64, maxConsecutive int, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[adminUserID]
	if !ok {
		r = &livechatmodel.AgentEntity{AdminUserID: adminUserID, Presence: livechatenums.PresenceOnline}
		s.rows[adminUserID] = r
	}
	r.ConsecutiveTimeouts++
	r.UpdatedAt = now
	if maxConsecutive > 0 && r.ConsecutiveTimeouts >= maxConsecutive {
		r.Presence = livechatenums.PresenceOffline
		return true, nil
	}
	return false, nil
}

type memConvStore struct {
	mu      sync.Mutex
	rows    map[string]*livechatmodel.ConversationEntity
	codeSeq map[string]int
}

func newMemConvStore() *memConvStore {
	return &memConvStore{
		rows:    make(map[string]*livechatmodel.ConversationEntity),
		codeSeq: make(map[string]int),
	}
}

func (s *memConvStore) InProjectTx(_ context.Context, _ string, fn func(tx *gorm.DB) error) error {
	return fn(nil)
}

func (s *memConvStore) Get(_ context.Context, projectID, id string) (*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[id]; ok && r.ProjectID == projectID {
		cp := *r
		return &cp, nil
	}
	return nil, nil
}

func (s *memConvStore) GetForUpdateTx(ctx context.Context, _ *gorm.DB, projectID, id string) (*livechatmodel.ConversationEntity, error) {
	return s.Get(ctx, projectID, id)
}

func (s *memConvStore) GetByShortCode(_ context.Context, projectID string, shortCode int) (*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.ShortCode == shortCode {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *memConvStore) GetByIMChatID(_ context.Context, projectID, botID, chatID string) (*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.IMBotID == botID && r.IMChatID == chatID && r.IMChatID != "" {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *memConvStore) FindOpenByVisitor(_ context.Context, projectID, visitorKey string) (*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.VisitorKey == visitorKey && r.Status != livechatenums.StatusClosed {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *memConvStore) FindOpenByVisitorTx(ctx context.Context, _ *gorm.DB, projectID, visitorKey string) (*livechatmodel.ConversationEntity, error) {
	return s.FindOpenByVisitor(ctx, projectID, visitorKey)
}

func (s *memConvStore) FindLatestRoomByVisitor(_ context.Context, projectID, visitorKey string) (*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *livechatmodel.ConversationEntity
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.VisitorKey == visitorKey && r.IMChatID != "" {
			if best == nil || r.LastMessageAt.After(best.LastMessageAt) {
				best = r
			}
		}
	}
	if best == nil {
		return nil, nil
	}
	cp := *best
	return &cp, nil
}

func (s *memConvStore) ListPage(_ context.Context, projectID string, f livechatmodel.ConversationListFilter, resolve pagination.Range) (int64, []*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []*livechatmodel.ConversationEntity
	for _, r := range s.rows {
		if r.ProjectID != projectID {
			continue
		}
		if f.Status != "" && f.Status != "all" && r.Status != f.Status {
			continue
		}
		cp := *r
		list = append(list, &cp)
	}
	total := int64(len(list))
	offset, limit := resolve(total)
	return total, list[offset:min(offset+limit, len(list))], nil
}

func (s *memConvStore) ListActiveByAdmin(_ context.Context, projectID string, adminID uint64) ([]*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []*livechatmodel.ConversationEntity
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.AssignedAdminID == adminID &&
			(r.Status == livechatenums.StatusPendingAgent || r.Status == livechatenums.StatusHumanHandoff) {
			cp := *r
			list = append(list, &cp)
		}
	}
	return list, nil
}

func (s *memConvStore) CountActiveByAdmins(_ context.Context, projectID string) (map[uint64]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[uint64]int)
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.AssignedAdminID > 0 &&
			(r.Status == livechatenums.StatusPendingAgent || r.Status == livechatenums.StatusHumanHandoff) {
			out[r.AssignedAdminID]++
		}
	}
	return out, nil
}

func (s *memConvStore) ListExpiredPending(_ context.Context, projectID string, before time.Time) ([]*livechatmodel.ConversationEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []*livechatmodel.ConversationEntity
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.Status == livechatenums.StatusPendingAgent &&
			r.AssignDeadlineAt != nil && !r.AssignDeadlineAt.After(before) {
			cp := *r
			list = append(list, &cp)
		}
	}
	return list, nil
}

func (s *memConvStore) SumTodayAITokens(_ context.Context, projectID string, dayStart time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, r := range s.rows {
		if r.ProjectID == projectID && !r.LastMessageAt.Before(dayStart) {
			total += r.AITokensUsed
		}
	}
	return total, nil
}

func (s *memConvStore) NextShortCodeTx(_ context.Context, _ *gorm.DB, projectID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.codeSeq[projectID]
	if cur < 100 {
		cur = 100
	}
	cur++
	s.codeSeq[projectID] = cur
	return cur, nil
}

func (s *memConvStore) CreateTx(_ context.Context, _ *gorm.DB, e *livechatmodel.ConversationEntity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *e
	s.rows[e.ID] = &cp
	return nil
}

func (s *memConvStore) SaveStateTx(_ context.Context, _ *gorm.DB, e *livechatmodel.ConversationEntity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *e
	s.rows[e.ID] = &cp
	return nil
}

func (s *memConvStore) TouchLastMessageTx(_ context.Context, _ *gorm.DB, projectID, convID, preview string, now time.Time, addAITokens int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[convID]; ok && r.ProjectID == projectID {
		r.LastMessagePreview = preview
		r.LastMessageAt = now
		r.UpdatedAt = now
		if addAITokens > 0 {
			r.AITokensUsed += addAITokens
		}
	}
	return nil
}

func (s *memConvStore) BindDMRouteIfEmptyTx(_ context.Context, _ *gorm.DB, projectID, convID, botID, extUserID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[convID]; ok && r.ProjectID == projectID && r.IMBotID == "" && r.IMChatID == "" {
		r.IMBotID = botID
		r.IMExternalUserID = extUserID
		r.UpdatedAt = now
	}
	return nil
}

func (s *memConvStore) BindRoomTx(_ context.Context, _ *gorm.DB, projectID, convID, botID, extUserID, chatID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[convID]; ok && r.ProjectID == projectID {
		r.IMBotID = botID
		r.IMExternalUserID = extUserID
		r.IMChatID = chatID
		r.UpdatedAt = now
	}
	return nil
}

func (s *memConvStore) ClearRoomIfMatchesTx(_ context.Context, _ *gorm.DB, projectID, convID, chatID string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[convID]; ok && r.ProjectID == projectID && r.IMChatID == chatID {
		r.IMChatID = ""
		r.UpdatedAt = now
		return true, nil
	}
	return false, nil
}

func (s *memConvStore) ClaimForReplyTx(_ context.Context, _ *gorm.DB, projectID, convID string, adminUserID uint64, botID, extUserID, chatID, preview string, now time.Time) (*livechatmodel.ClaimResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.rows[convID]
	if !ok || cur.ProjectID != projectID {
		return nil, nil
	}
	if cur.Status == livechatenums.StatusClosed {
		cp := *cur
		return &livechatmodel.ClaimResult{Closed: true, PrevStatus: cur.Status, Conv: &cp}, nil
	}
	if cur.Status == livechatenums.StatusHumanHandoff && cur.AssignedAdminID != 0 && cur.AssignedAdminID != adminUserID {
		cp := *cur
		return &livechatmodel.ClaimResult{Claimed: false, PrevStatus: cur.Status, OwnerAdminID: cur.AssignedAdminID, Conv: &cp}, nil
	}
	prevStatus := cur.Status
	prevBot, prevChat := cur.IMBotID, cur.IMChatID
	cur.Status = livechatenums.StatusHumanHandoff
	cur.AssignedAdminID = adminUserID
	cur.AssignDeadlineAt = nil
	if strings.TrimSpace(preview) != "" {
		cur.LastMessagePreview = preview
	}
	cur.LastMessageAt = now
	cur.UpdatedAt = now
	if strings.TrimSpace(chatID) != "" {
		cur.IMBotID = strings.TrimSpace(botID)
		cur.IMExternalUserID = strings.TrimSpace(extUserID)
		cur.IMChatID = strings.TrimSpace(chatID)
	}
	cp := *cur
	return &livechatmodel.ClaimResult{
		Claimed:      true,
		PrevStatus:   prevStatus,
		OwnerAdminID: adminUserID,
		PrevBotID:    prevBot,
		PrevChatID:   prevChat,
		Conv:         &cp,
	}, nil
}

type memRoomStore struct {
	mu   sync.Mutex
	rows map[string]*livechatmodel.RoomEntity
}

func newMemRoomStore() *memRoomStore {
	return &memRoomStore{rows: make(map[string]*livechatmodel.RoomEntity)}
}

func (s *memRoomStore) UpsertTx(_ context.Context, _ *gorm.DB, e *livechatmodel.RoomEntity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *e
	s.rows[e.IMBotID+"|"+e.IMChatID] = &cp
	return nil
}

func (s *memRoomStore) GetByBotChat(_ context.Context, projectID, botID, chatID string) (*livechatmodel.RoomEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[botID+"|"+chatID]; ok && r.ProjectID == projectID {
		cp := *r
		return &cp, nil
	}
	return nil, nil
}

func (s *memRoomStore) FindLatestByVisitorAndAdmin(_ context.Context, projectID, visitorKey string, adminUserID uint64) (*livechatmodel.RoomEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *livechatmodel.RoomEntity
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.VisitorKey == visitorKey && r.AdminUserID == adminUserID {
			if best == nil || !r.UpdatedAt.Before(best.UpdatedAt) {
				best = r
			}
		}
	}
	if best == nil {
		return nil, nil
	}
	cp := *best
	return &cp, nil
}

func (s *memRoomStore) DeleteTx(_ context.Context, _ *gorm.DB, projectID, botID, chatID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[botID+"|"+chatID]; ok && r.ProjectID == projectID {
		delete(s.rows, botID+"|"+chatID)
	}
	return nil
}

type memMsgStore struct {
	mu   sync.Mutex
	seq  int64
	rows []*livechatmodel.MessageEntity
}

func newMemMsgStore() *memMsgStore {
	return &memMsgStore{}
}

func (s *memMsgStore) ListByConversation(_ context.Context, projectID, convID string, limit int) ([]*livechatmodel.MessageEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []*livechatmodel.MessageEntity
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.ConversationID == convID {
			cp := *r
			list = append(list, &cp)
		}
	}
	if limit > 0 && len(list) > limit {
		list = list[len(list)-limit:]
	}
	return list, nil
}

func (s *memMsgStore) FindByIMRef(_ context.Context, projectID, imBotID, imMsgID string) (*livechatmodel.MessageEntity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.ProjectID == projectID && r.IMBotID == imBotID && r.IMMsgID == imMsgID {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (s *memMsgStore) SumTodayAITokens(_ context.Context, projectID string, dayStart time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, r := range s.rows {
		if r.ProjectID == projectID && !r.CreatedAt.Before(dayStart) {
			total += r.AITokensUsed
		}
	}
	return total, nil
}

func (s *memMsgStore) CreateTx(_ context.Context, _ *gorm.DB, e *livechatmodel.MessageEntity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	e.ID = s.seq
	cp := *e
	s.rows = append(s.rows, &cp)
	return nil
}

// --- 外部依赖桩 ---

const testLivechatProjectID = "22222222-2222-2222-2222-222222222222"

type stubLcProjects struct {
	id string
}

func (p stubLcProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: p.id, Name: "演示站点"}}, nil
}
func (p stubLcProjects) ListProjectIDs(context.Context) ([]string, error) {
	return []string{p.id}, nil
}
func (p stubLcProjects) ResolveProjectID(_ context.Context, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	return p.id, nil
}
func (p stubLcProjects) Exists(context.Context, string) (bool, error) { return true, nil }
func (p stubLcProjects) Detail(context.Context, *projectcontract.DetailReq) (*projectcontract.ProjectResp, error) {
	return &projectcontract.ProjectResp{ID: p.id, Name: "演示站点"}, nil
}
func (p stubLcProjects) DefaultLocale(context.Context, string) (string, error) { return "zh-CN", nil }
func (p stubLcProjects) EnabledLangs(context.Context, string) ([]string, error) {
	return []string{"zh-CN"}, nil
}
func (p stubLcProjects) SiteLangURLMode(context.Context, string) (string, error) {
	return "default_plain", nil
}
func (p stubLcProjects) GetTheme(context.Context, string) (*projectcontract.ThemeResp, error) {
	return nil, nil
}
func (p stubLcProjects) ListThemesByBlockID(context.Context, string) ([]projectcontract.ThemeResp, error) {
	return nil, nil
}

type stubModuleSettings struct {
	mu   sync.Mutex
	data map[string]json.RawMessage
}

func (s *stubModuleSettings) GetModuleSettings(_ context.Context, _ string, ns string) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[ns], nil
}

func (s *stubModuleSettings) SaveModuleSettings(_ context.Context, _ string, ns string, raw json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = make(map[string]json.RawMessage)
	}
	s.data[ns] = raw
	return nil
}

type stubLcAI struct {
	aicontract.AIService
	mu       sync.Mutex
	lastReq  *aicontract.ChatReq
	tokens   int64
	replyTxt string
}

func (a *stubLcAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return []aicontract.Provider{{
		ProviderKey: "openai",
		Protocol:    aienums.ProtocolOpenAIChatCompletions,
		Status:      1,
		HasAPIKey:   true,
		Models:      []aicontract.ModelEntry{{ID: "gpt-4o-mini", DisplayName: "gpt-4o-mini"}},
	}}, nil
}
func (a *stubLcAI) Chat(_ context.Context, req *aicontract.ChatReq) (*aicontract.ChatResult, error) {
	a.mu.Lock()
	a.lastReq = req
	a.mu.Unlock()
	tok := a.tokens
	if tok == 0 {
		tok = 120
	}
	out := a.replyTxt
	if out == "" {
		out = "这是基于产品文档的智能回复。"
	}
	return &aicontract.ChatResult{
		Output:      out,
		TotalTokens: tok,
	}, nil
}

type stubLcKnowledge struct{}

func (stubLcKnowledge) Search(context.Context, knowledgecontract.SearchReq) ([]knowledgecontract.Hit, error) {
	return []knowledgecontract.Hit{{Title: "部署手册", Snippet: "支持 7x24 小时本地部署与企业微信接入"}}, nil
}

type stubLcAdmins struct {
	names map[uint64]string
	roles map[string][]uint64
}

func (a stubLcAdmins) AdminsByIDs(_ context.Context, ids []uint64) (map[uint64]admincontract.AdminBasic, error) {
	out := make(map[uint64]admincontract.AdminBasic, len(ids))
	for _, id := range ids {
		out[id] = admincontract.AdminBasic{ID: id, Username: a.names[id], DisplayName: a.names[id]}
	}
	return out, nil
}

func (a stubLcAdmins) ListActiveAdminsBasic(context.Context) ([]admincontract.AdminBasic, error) {
	var out []admincontract.AdminBasic
	for id, name := range a.names {
		out = append(out, admincontract.AdminBasic{ID: id, Username: name, DisplayName: name})
	}
	return out, nil
}

func (a stubLcAdmins) ActiveAdminIDsByRoleCode(_ context.Context, roleCode string) ([]uint64, error) {
	return a.roles[roleCode], nil
}

type sentIMMsg struct {
	botID   string
	extID   string
	adminID uint64
	text    string
	msgID   string
}

type stubIMBridge struct {
	mu            sync.Mutex
	bindings      []imbotcontract.AdminBindingResp
	seq           int
	roomSeq       int
	roomSupported bool
	sent          []sentIMMsg
	closedRooms   []string
}

func (b *stubIMBridge) ListAdminBindings(context.Context) ([]imbotcontract.AdminBindingResp, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]imbotcontract.AdminBindingResp(nil), b.bindings...), nil
}

func (b *stubIMBridge) FindBindingByExternal(_ context.Context, botID, externalUserID string) (*imbotcontract.AdminBindingResp, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, row := range b.bindings {
		if row.BotID == botID && row.ExternalUserID == externalUserID && row.Status == 1 {
			cp := row
			return &cp, nil
		}
	}
	return nil, nil
}

func (b *stubIMBridge) SendDirectToAdmin(_ context.Context, adminUserID uint64, text string) (string, string, string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, row := range b.bindings {
		if row.AdminUserID == adminUserID && row.Status == 1 {
			b.seq++
			id := "im-msg-" + string(rune('0'+b.seq))
			b.sent = append(b.sent, sentIMMsg{botID: row.BotID, extID: row.ExternalUserID, adminID: adminUserID, text: text, msgID: id})
			return row.BotID, row.ExternalUserID, id, nil
		}
	}
	return "", "", "", gorm.ErrRecordNotFound
}

func (b *stubIMBridge) SendDirectViaBinding(_ context.Context, botID, externalUserID, text string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	id := "im-msg-" + string(rune('0'+b.seq))
	b.sent = append(b.sent, sentIMMsg{botID: botID, extID: externalUserID, text: text, msgID: id})
	return id, nil
}

func (b *stubIMBridge) OpenDedicatedRoom(_ context.Context, adminUserID uint64, _, _ string) (string, string, string, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.roomSupported {
		return "", "", "", false, nil
	}
	for _, row := range b.bindings {
		if row.AdminUserID == adminUserID && row.Status == 1 {
			b.roomSeq++
			chatID := "oc-room-" + string(rune('0'+b.roomSeq))
			return row.BotID, row.ExternalUserID, chatID, true, nil
		}
	}
	return "", "", "", false, nil
}

func (b *stubIMBridge) SendToRoom(_ context.Context, botID, chatID, text string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	id := "im-room-msg-" + string(rune('0'+b.seq))
	b.sent = append(b.sent, sentIMMsg{botID: botID, extID: chatID, text: text, msgID: id})
	return id, nil
}

func (b *stubIMBridge) CloseDedicatedRoom(_ context.Context, _, chatID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closedRooms = append(b.closedRooms, chatID)
	return nil
}

// --- 单元测试 ---

func TestVisitorRestrictedAIAndTokenBudgetFuse(t *testing.T) {
	fakeClk := clock.NewFake(time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC))
	ctx := fakeClk.With(context.Background())
	modSet := &stubModuleSettings{}
	aiStub := &stubLcAI{tokens: 500}
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	svc := newServiceWithStores(
		newMemSettingsStore(), newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{
			CookieSecret:   "unit-test-secret",
			Projects:       stubLcProjects{id: testLivechatProjectID},
			ModuleSettings: modSet,
			AI:             aiStub,
			Knowledge:      stubLcKnowledge{},
			Hub:            hub,
		},
	)

	_, err = svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:     testLivechatProjectID,
		Enabled:       true,
		DailyAIBudget: 400,
	})
	if err != nil {
		t.Fatalf("SaveSettings 失败: %v", err)
	}
	if !strings.Contains(string(modSet.data["livechat"]), `"enabled":true`) {
		t.Fatalf("SaveSettings 应同步 modules.livechat.enabled，实际=%s", string(modSet.data["livechat"]))
	}

	sess, err := svc.OpenOrResumeSession(ctx, "vis-1", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	if err != nil {
		t.Fatalf("OpenOrResumeSession 失败: %v", err)
	}

	// 第 1 次发言触发受限 AI（携带知识库 RAG，且 Tools 严格为空）。
	resp1, err := svc.VisitorSendMessage(ctx, "vis-1", sess.SessionID, &livechatdto.VisitorMessageReq{
		ProjectID: testLivechatProjectID,
		Content:   "支持企业微信吗？",
	})
	if err != nil {
		t.Fatalf("VisitorSendMessage 失败: %v", err)
	}
	if len(resp1.Messages) != 2 || resp1.Messages[1].SenderType != livechatenums.SenderAI {
		t.Fatalf("期望访客+AI共两条消息，实际=%+v", resp1.Messages)
	}
	if len(aiStub.lastReq.Tools) != 0 {
		t.Fatalf("访客 AI 严禁挂载任何后台 Tools，实际=%d", len(aiStub.lastReq.Tools))
	}
	if !strings.Contains(aiStub.lastReq.Messages[0].Content, "部署手册") {
		t.Fatalf("应注入知识库只读片段到 system prompt")
	}

	// 第 2 次发言达到每日 400 token 预算熔断（第一次已用 500）。
	resp2, err := svc.VisitorSendMessage(ctx, "vis-1", sess.SessionID, &livechatdto.VisitorMessageReq{
		ProjectID: testLivechatProjectID,
		Content:   "再问一个问题",
	})
	if err != nil {
		t.Fatalf("二次发言失败: %v", err)
	}
	if !strings.Contains(resp2.Messages[1].Content, "额度") {
		t.Fatalf("超预算后应温和提示额度上限并引导转人工，实际=%s", resp2.Messages[1].Content)
	}
}

func TestSalesRoleRoutingConcurrentAntiCrossTalkAndTimeoutFallback(t *testing.T) {
	baseTime := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	fakeClk := clock.NewFake(baseTime)
	ctx := fakeClk.With(context.Background())

	aiStub := &stubLcAI{replyTxt: "AI 兜底已接入为您解答。"}
	bridge := &stubIMBridge{
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-fs", ExternalUserID: "u-sales-1", AdminUserID: 10, AllowWrite: true, Status: 1},
			{ID: 2, BotID: "bot-dt", ExternalUserID: "u-sales-2", AdminUserID: 20, AllowWrite: true, Status: 1},
		},
	}
	admins := stubLcAdmins{
		names: map[uint64]string{10: "销售小王", 20: "销售小李"},
		roles: map[string][]uint64{"sales": {10, 20}},
	}
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	svc := newServiceWithStores(
		newMemSettingsStore(), newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{
			CookieSecret: "unit-test-secret",
			Projects:     stubLcProjects{id: testLivechatProjectID},
			AI:           aiStub,
			Admins:       admins,
			RoleMembers:  admins,
			IMBridge:     bridge,
			Hub:          hub,
		},
	)

	_, _ = svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:              testLivechatProjectID,
		Enabled:                true,
		HandoffEnabled:         true,
		RoleCode:               "sales",
		FirstReplyTimeoutSec:   30,
		MaxConsecutiveTimeouts: 1,
	})

	// 创建两位同时进来的访客并转人工，应按轮询均衡分给 10 和 20。
	s1, _ := svc.OpenOrResumeSession(ctx, "vis-A", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	s2, _ := svc.OpenOrResumeSession(ctx, "vis-B", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})

	r1, err := svc.VisitorRequestHandoff(ctx, testLivechatProjectID, "vis-A", s1.SessionID)
	if err != nil || r1.Status != livechatenums.StatusPendingAgent {
		t.Fatalf("访客A转人工失败: %v status=%s", err, r1.Status)
	}
	r2, err := svc.VisitorRequestHandoff(ctx, testLivechatProjectID, "vis-B", s2.SessionID)
	if err != nil || r2.Status != livechatenums.StatusPendingAgent {
		t.Fatalf("访客B转人工失败: %v status=%s", err, r2.Status)
	}

	c1, _ := svc.convs.Get(ctx, testLivechatProjectID, s1.SessionID)
	c2, _ := svc.convs.Get(ctx, testLivechatProjectID, s2.SessionID)
	if c1.AssignedAdminID == c2.AssignedAdminID {
		t.Fatalf("并发访客应分配给不同销售，实际均为 %d", c1.AssignedAdminID)
	}

	// 找到分配给 10 号销售（飞书 u-sales-1）的那个会话，以及验证只有 1 个活跃客户时可直接回复。
	handled, err := svc.HandleIMInbound(ctx, "bot-fs", im.InboundEvent{
		ChatType: im.TargetUser,
		SenderID: "u-sales-1",
		Text:     "您好，销售小王为您报价。",
	})
	if err != nil || !handled {
		t.Fatalf("单活跃客户 IM 直接回复应被消费: handled=%v err=%v", handled, err)
	}
	c1After, _ := svc.convs.Get(ctx, testLivechatProjectID, c1.ID)
	c2After, _ := svc.convs.Get(ctx, testLivechatProjectID, c2.ID)
	var handoffConv *livechatmodel.ConversationEntity
	var pendingConv *livechatmodel.ConversationEntity
	if c1After.AssignedAdminID == 10 {
		handoffConv, pendingConv = c1After, c2After
	} else {
		handoffConv, pendingConv = c2After, c1After
	}
	if handoffConv.Status != livechatenums.StatusHumanHandoff {
		t.Fatalf("销售回复后会话应转入 human_handoff，实际=%s", handoffConv.Status)
	}

	// 推进 40 秒触发超时重派：pendingConv 原分配给 20，因 20 超时且 max=1，20 自动下线并重派给唯一在线的 10。
	fakeClk.Advance(40 * time.Second)
	t2 := ctx
	if err := svc.ProcessTimeouts(t2); err != nil {
		t.Fatalf("ProcessTimeouts 失败: %v", err)
	}
	ag20, _ := svc.agents.Get(t2, 20)
	if ag20 == nil || ag20.Presence != livechatenums.PresenceOffline {
		t.Fatalf("连续超时达阈值后 20 号客服应自动下线，实际=%+v", ag20)
	}
	pendingAfter, _ := svc.convs.Get(t2, testLivechatProjectID, pendingConv.ID)
	if pendingAfter.AssignedAdminID != 10 {
		t.Fatalf("超时重派应流转到在线的 10 号客服，实际=%d", pendingAfter.AssignedAdminID)
	}

	// 此时 10 号客服名下同时有 2 个活跃客户：盲发必须被拒绝防串线！
	sentBefore := len(bridge.sent)
	handledBlind, _ := svc.HandleIMInbound(t2, "bot-fs", im.InboundEvent{
		ChatType: im.TargetUser,
		SenderID: "u-sales-1",
		Text:     "盲发一句看会不会串线",
	})
	if !handledBlind || len(bridge.sent) <= sentBefore || !strings.Contains(bridge.sent[len(bridge.sent)-1].text, "防止回复串线") {
		t.Fatalf("同时接待多客户时盲发应拦截并提示短号或引用方式")
	}

	// 用 #短号 前缀精准回复第二个客户。
	shortCmd := "#" + strconvItoa(pendingAfter.ShortCode) + " 精准回给第二个客户"
	handledPrefix, _ := svc.HandleIMInbound(t2, "bot-fs", im.InboundEvent{
		ChatType: im.TargetUser,
		SenderID: "u-sales-1",
		Text:     shortCmd,
	})
	if !handledPrefix {
		t.Fatalf("#短号 前缀回复应精准命中")
	}
	detail2, _ := svc.GetConversationDetail(t2, testLivechatProjectID, pendingAfter.ID)
	lastMsg := detail2.Messages[len(detail2.Messages)-1]
	if lastMsg.SenderType != livechatenums.SenderAdmin || lastMsg.Content != "精准回给第二个客户" {
		t.Fatalf("最后一条消息应写入对应会话，实际=%+v", lastMsg)
	}

	// 用 /ai #短号 与 /close 结束全部活跃会话后，无活跃会话消息放行给 imbot AI 助手（handled=false）。
	_, _ = svc.HandleIMInbound(t2, "bot-fs", im.InboundEvent{ChatType: im.TargetUser, SenderID: "u-sales-1", Text: "/ai #" + strconvItoa(pendingAfter.ShortCode)})
	_, _ = svc.HandleIMInbound(t2, "bot-fs", im.InboundEvent{ChatType: im.TargetUser, SenderID: "u-sales-1", Text: "/close #" + strconvItoa(handoffConv.ShortCode)})

	handledAdminAI, _ := svc.HandleIMInbound(t2, "bot-fs", im.InboundEvent{
		ChatType: im.TargetUser,
		SenderID: "u-sales-1",
		Text:     "帮我查下今天订单数",
	})
	if handledAdminAI {
		t.Fatalf("坐席无活跃客户时应返回 handled=false 放行给后台 AI 助手")
	}

	// 10 号也发送 /offline 后，新访客点击转人工应直接由 AI 自动兜底。
	_, _ = svc.HandleIMInbound(t2, "bot-fs", im.InboundEvent{ChatType: im.TargetUser, SenderID: "u-sales-1", Text: "/offline"})
	s3, _ := svc.OpenOrResumeSession(t2, "vis-C", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	_, _ = svc.VisitorSendMessage(t2, "vis-C", s3.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "有人吗我要转人工"})
	c3, _ := svc.convs.Get(t2, testLivechatProjectID, s3.SessionID)
	if c3.Status != livechatenums.StatusBotAuto {
		t.Fatalf("全员下线时转人工应自动由 AI 兜底保持 bot_auto，实际=%s", c3.Status)
	}

	// 验证 FirstReplyTimeoutSec = 0 时关闭自动超时改派：AssignDeadlineAt 为 nil 且 ProcessTimeouts 不会改派或切换状态。
	_, err = svc.SaveSettings(t2, &livechatdto.SettingsSaveReq{
		ProjectID:            testLivechatProjectID,
		Enabled:              true,
		HandoffEnabled:       true,
		RoleCode:             "sales",
		FirstReplyTimeoutSec: 0,
		MaxConcurrent:        5,
	})
	if err != nil {
		t.Fatalf("保存超时=0 设置失败: %v", err)
	}
	_, _ = svc.HandleIMInbound(t2, "bot-fs", im.InboundEvent{ChatType: im.TargetUser, SenderID: "u-sales-1", Text: "/online"})
	s4, _ := svc.OpenOrResumeSession(t2, "vis-D", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID})
	_, _ = svc.VisitorSendMessage(t2, "vis-D", s4.SessionID, &livechatdto.VisitorMessageReq{ProjectID: testLivechatProjectID, Content: "我要转人工"})
	c4, _ := svc.convs.Get(t2, testLivechatProjectID, s4.SessionID)
	if c4.Status != livechatenums.StatusPendingAgent || c4.AssignDeadlineAt != nil || c4.AssignedAdminID != 10 {
		t.Fatalf("timeout=0 时转人工应保留 pending_agent 且不设截止时间: status=%s deadline=%v admin=%d", c4.Status, c4.AssignDeadlineAt, c4.AssignedAdminID)
	}
	fakeClk.Advance(24 * time.Hour)
	if err := svc.ProcessTimeouts(t2); err != nil {
		t.Fatalf("ProcessTimeouts(0) 失败: %v", err)
	}
	c4After, _ := svc.convs.Get(t2, testLivechatProjectID, s4.SessionID)
	if c4After.Status != livechatenums.StatusPendingAgent || c4After.AssignedAdminID != 10 {
		t.Fatalf("timeout=0 时不应自动超时改派或切回 AI: status=%s admin=%d", c4After.Status, c4After.AssignedAdminID)
	}
}

func TestAIFirstThenHumanClaimMutesAI(t *testing.T) {
	fakeClk := clock.NewFake(time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC))
	ctx := fakeClk.With(context.Background())

	aiStub := &stubLcAI{replyTxt: "AI 先行解答：我们支持外贸独立站与多语言建站。"}
	bridge := &stubIMBridge{
		roomSupported: true,
		bindings: []imbotcontract.AdminBindingResp{
			{ID: 1, BotID: "bot-fs", ExternalUserID: "u-sales-1", AdminUserID: 10, AllowWrite: true, Status: 1},
		},
	}
	admins := stubLcAdmins{
		names: map[uint64]string{10: "销售小王"},
		roles: map[string][]uint64{"sales": {10}},
	}
	hub, err := realtime.New(realtime.Config{})
	if err != nil {
		t.Fatalf("realtime.New: %v", err)
	}
	svc := newServiceWithStores(
		newMemSettingsStore(), newMemAgentStore(), newMemConvStore(), newMemMsgStore(), newMemRoomStore(),
		ServiceDeps{
			CookieSecret: "unit-ai-first-secret",
			Projects:     stubLcProjects{id: testLivechatProjectID},
			AI:           aiStub,
			Admins:       admins,
			RoleMembers:  admins,
			IMBridge:     bridge,
			Hub:          hub,
		},
	)
	_, err = svc.SaveSettings(ctx, &livechatdto.SettingsSaveReq{
		ProjectID:            testLivechatProjectID,
		Enabled:              true,
		HandoffEnabled:       true,
		RoleCode:             "sales",
		FirstReplyTimeoutSec: 0,
		MaxConcurrent:        5,
	})
	if err != nil {
		t.Fatalf("SaveSettings 失败: %v", err)
	}

	// 1. 新访客发送普通提问（不含转人工关键词）：网站 AI 立即回复，同时后台拉起专属群待认领。
	sess, _ := svc.OpenOrResumeSession(ctx, "vis-auto-1", &livechatdto.VisitorSessionReq{ProjectID: testLivechatProjectID, VisitorName: "访客-赵女士"})
	r1, err := svc.VisitorSendMessage(ctx, "vis-auto-1", sess.SessionID, &livechatdto.VisitorMessageReq{
		ProjectID: testLivechatProjectID,
		Content:   "请问支持多语言独立站吗？",
	})
	if err != nil {
		t.Fatalf("首次提问失败: %v", err)
	}
	if r1.Status != livechatenums.StatusPendingAgent {
		t.Fatalf("首次普通提问应自动同步发起真人认领(pending_agent)，实际=%s", r1.Status)
	}
	hasAI1 := false
	for _, m := range r1.Messages {
		if m.SenderType == livechatenums.SenderAI {
			hasAI1 = true
		}
	}
	if !hasAI1 {
		t.Fatalf("默认应先由网站 AI 回复访客，实际=%+v", r1.Messages)
	}

	c1, _ := svc.convs.Get(ctx, testLivechatProjectID, sess.SessionID)
	if c1.IMChatID != "" {
		t.Fatalf("未确认接待前不应提前拉群，应仅走机器人私聊待认领，实际 IMChatID=%q", c1.IMChatID)
	}

	// 2. 真人尚未确认接待前访客继续追问：AI 仍即时回复，并将补充咨询同步到客服私聊。
	r2, _ := svc.VisitorSendMessage(ctx, "vis-auto-1", sess.SessionID, &livechatdto.VisitorMessageReq{
		ProjectID: testLivechatProjectID,
		Content:   "大概多久能交付上线？",
	})
	hasAI2 := false
	for _, m := range r2.Messages {
		if m.SenderType == livechatenums.SenderAI {
			hasAI2 = true
		}
	}
	if !hasAI2 || r2.Status != livechatenums.StatusPendingAgent {
		t.Fatalf("真人未接单前访客追问应继续由 AI 接待，实际 status=%s msgs=%+v", r2.Status, r2.Messages)
	}
	bridge.mu.Lock()
	dmLogs := make([]string, 0, len(bridge.sent))
	for _, s := range bridge.sent {
		if s.extID == "u-sales-1" {
			dmLogs = append(dmLogs, s.text)
		}
	}
	bridge.mu.Unlock()
	if !strings.Contains(strings.Join(dmLogs, "\n"), "补充咨询") {
		t.Fatalf("待认领阶段访客追问应同步到客服私聊，实际=%v", dmLogs)
	}

	// 3. 销售在私聊回复 "#短号 接待" -> 原子抢单并按需拉起专属群，同时切换为真人接待(human_handoff)。
	handled, herr := svc.HandleIMInbound(ctx, "bot-fs", im.InboundEvent{
		ChatType: im.TargetUser,
		ChatID:   "u-sales-1",
		SenderID: "u-sales-1",
		Text:     "#" + strconvItoa(c1.ShortCode) + " 接待",
	})
	if herr != nil || !handled {
		t.Fatalf("销售私聊确认接待应被消费: handled=%v err=%v", handled, herr)
	}
	c2, _ := svc.convs.Get(ctx, testLivechatProjectID, sess.SessionID)
	if c2.Status != livechatenums.StatusHumanHandoff || c2.IMChatID == "" {
		t.Fatalf("确认接待后应切换 human_handoff 并拉起专属群: status=%s chat=%q", c2.Status, c2.IMChatID)
	}
	hist2, _ := svc.VisitorListMessages(ctx, testLivechatProjectID, "vis-auto-1", sess.SessionID)
	hasJoinSys := false
	for _, m := range hist2.Messages {
		if m.SenderType == livechatenums.SenderSystem && strings.Contains(m.Content, "真人客服") {
			hasJoinSys = true
		}
	}
	if !hasJoinSys {
		t.Fatalf("切入真人后应向访客提示真人客服已接入，实际=%+v", hist2.Messages)
	}

	// 4. 切换为真人客服后访客再发消息 -> AI 完全静默，消息直接发入专属群。
	r3, _ := svc.VisitorSendMessage(ctx, "vis-auto-1", sess.SessionID, &livechatdto.VisitorMessageReq{
		ProjectID: testLivechatProjectID,
		Content:   "那太好了，具体怎么报价？",
	})
	for _, m := range r3.Messages {
		if m.SenderType == livechatenums.SenderAI {
			t.Fatalf("切换真人客服后 AI 不得再插话，实际=%+v", r3.Messages)
		}
	}
	bridge.mu.Lock()
	roomFwd := false
	for _, s := range bridge.sent {
		if s.extID == c2.IMChatID && strings.Contains(s.text, "具体怎么报价") {
			roomFwd = true
		}
	}
	bridge.mu.Unlock()
	if !roomFwd {
		t.Fatalf("接单建群后访客消息应直达专属群 %q", c2.IMChatID)
	}

	// 5. 销售在专属群发送 /ai 交回 AI 后，访客发普通消息由 AI 回复，且不再立刻切回 pending_agent。
	_, _ = svc.HandleIMInbound(ctx, "bot-fs", im.InboundEvent{
		ChatType: im.TargetChat,
		ChatID:   c2.IMChatID,
		SenderID: "u-sales-1",
		Text:     "/ai",
	})
	r4, _ := svc.VisitorSendMessage(ctx, "vis-auto-1", sess.SessionID, &livechatdto.VisitorMessageReq{
		ProjectID: testLivechatProjectID,
		Content:   "还有其他套餐介绍吗？",
	})
	if r4.Status != livechatenums.StatusBotAuto {
		t.Fatalf("主动 /ai 交回后发普通消息应保持 bot_auto，实际=%s", r4.Status)
	}
}

func strconvItoa(v int) string {
	if v == 0 {
		return "0"
	}
	var digits [16]byte
	i := len(digits)
	for v > 0 {
		i--
		digits[i] = byte('0' + v%10)
		v /= 10
	}
	return string(digits[i:])
}
