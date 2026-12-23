package livechatservice

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	imbotcontract "go_wp/internal/module/imbot/contract"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	livechatdto "go_wp/internal/module/livechat/dto"
	livechatenums "go_wp/internal/module/livechat/enums"
	livechatmodel "go_wp/internal/module/livechat/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/clock"
	"go_wp/pkg/realtime"
	"go_wp/pkg/rls"
	"go_wp/pkg/schedule"
	"go_wp/pkg/utils"
)

func validateUUIDParam(raw string) error {
	if _, err := uuid.Parse(strings.TrimSpace(raw)); err != nil {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return nil
}

func mapRLSErr(err error) error {
	if errors.Is(err, rls.ErrInvalidProjectID) {
		return livechatenums.Err(livechatenums.ErrLcBadParam)
	}
	return err
}

func isPGUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint")
}

type settingsStore interface {
	Get(ctx context.Context, projectID string) (*livechatmodel.SettingsEntity, error)
	Upsert(ctx context.Context, projectID string, e *livechatmodel.SettingsEntity) error
}

type agentStore interface {
	Get(ctx context.Context, adminUserID uint64) (*livechatmodel.AgentEntity, error)
	ListByAdminIDs(ctx context.Context, ids []uint64) (map[uint64]*livechatmodel.AgentEntity, error)
	UpsertPresence(ctx context.Context, adminUserID uint64, presence string, resetTimeouts bool, now time.Time) error
	RecordTimeout(ctx context.Context, adminUserID uint64, maxConsecutive int, now time.Time) (bool, error)
}

type convStore interface {
	InProjectTx(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error
	Get(ctx context.Context, projectID, id string) (*livechatmodel.ConversationEntity, error)
	GetForUpdateTx(ctx context.Context, tx *gorm.DB, projectID, id string) (*livechatmodel.ConversationEntity, error)
	GetByShortCode(ctx context.Context, projectID string, shortCode int) (*livechatmodel.ConversationEntity, error)
	GetByIMChatID(ctx context.Context, projectID, imBotID, imChatID string) (*livechatmodel.ConversationEntity, error)
	FindOpenByVisitor(ctx context.Context, projectID, visitorKey string) (*livechatmodel.ConversationEntity, error)
	FindOpenByVisitorTx(ctx context.Context, tx *gorm.DB, projectID, visitorKey string) (*livechatmodel.ConversationEntity, error)
	FindLatestRoomByVisitor(ctx context.Context, projectID, visitorKey string) (*livechatmodel.ConversationEntity, error)
	ListPage(ctx context.Context, projectID string, f livechatmodel.ConversationListFilter) (int64, []*livechatmodel.ConversationEntity, error)
	ListActiveByAdmin(ctx context.Context, projectID string, adminID uint64) ([]*livechatmodel.ConversationEntity, error)
	CountActiveByAdmins(ctx context.Context, projectID string) (map[uint64]int, error)
	ListExpiredPending(ctx context.Context, projectID string, before time.Time) ([]*livechatmodel.ConversationEntity, error)
	NextShortCodeTx(ctx context.Context, tx *gorm.DB, projectID string) (int, error)
	CreateTx(ctx context.Context, tx *gorm.DB, e *livechatmodel.ConversationEntity) error
	SaveStateTx(ctx context.Context, tx *gorm.DB, e *livechatmodel.ConversationEntity) error
	TouchLastMessageTx(ctx context.Context, tx *gorm.DB, projectID, convID, preview string, now time.Time, addAITokens int) error
	BindDMRouteIfEmptyTx(ctx context.Context, tx *gorm.DB, projectID, convID, botID, extUserID string, now time.Time) error
	BindRoomTx(ctx context.Context, tx *gorm.DB, projectID, convID, botID, extUserID, chatID string, now time.Time) error
	ClearRoomIfMatchesTx(ctx context.Context, tx *gorm.DB, projectID, convID, chatID string, now time.Time) (bool, error)
	ClaimForReplyTx(ctx context.Context, tx *gorm.DB, projectID, convID string, adminUserID uint64, botID, extUserID, chatID, preview string, now time.Time) (*livechatmodel.ClaimResult, error)
}

type roomStore interface {
	UpsertTx(ctx context.Context, tx *gorm.DB, e *livechatmodel.RoomEntity) error
	GetByBotChat(ctx context.Context, projectID, botID, chatID string) (*livechatmodel.RoomEntity, error)
	FindLatestByVisitorAndAdmin(ctx context.Context, projectID, visitorKey string, adminUserID uint64) (*livechatmodel.RoomEntity, error)
	DeleteTx(ctx context.Context, tx *gorm.DB, projectID, botID, chatID string) error
}

type msgStore interface {
	ListByConversation(ctx context.Context, projectID, convID string, limit int) ([]*livechatmodel.MessageEntity, error)
	FindByIMRef(ctx context.Context, projectID, imBotID, imMsgID string) (*livechatmodel.MessageEntity, error)
	SumTodayAITokens(ctx context.Context, projectID string, dayStart time.Time) (int, error)
	CreateTx(ctx context.Context, tx *gorm.DB, e *livechatmodel.MessageEntity) error
}

// ServiceDeps 声明 livechat 核心服务所需装配依赖。
type ServiceDeps struct {
	DB             *gorm.DB
	CookieSecret   string
	Projects       projectcontract.ProjectReader
	ModuleSettings projectcontract.ModuleSettingsPort
	AI             aicontract.AIService
	Knowledge      knowledgecontract.SearchService
	Admins         admincontract.AdminBasicReader
	RoleMembers    admincontract.RoleMemberReader
	IMBridge       imbotcontract.BridgePort
	Hub            *realtime.Hub
	// PermCheck 用于在 IM 入站通道校验管理员的 livechat 动作权限（未配置时放行，便于单测）。
	PermCheck func(ctx context.Context, adminUserID uint64, permCode string) bool
}

// Service 实现站点悬浮球访客对话、销售池路由、IM 双端协同与超时兜底。
type Service struct {
	settings       settingsStore
	agents         agentStore
	convs          convStore
	msgs           msgStore
	rooms          roomStore
	cookieSecret   string
	projects       projectcontract.ProjectReader
	moduleSettings projectcontract.ModuleSettingsPort
	ai             aicontract.AIService
	knowledge      knowledgecontract.SearchService
	admins         admincontract.AdminBasicReader
	roleMembers    admincontract.RoleMemberReader
	imBridge       imbotcontract.BridgePort
	hub            *realtime.Hub
	permCheck      func(ctx context.Context, adminUserID uint64, permCode string) bool
	locker         schedule.Locker

	rrMu    sync.Mutex
	rrIndex int
}

// NewService 构造 livechat 核心服务。
func NewService(d ServiceDeps) *Service {
	return newServiceWithStores(
		livechatmodel.NewSettingsModel(d.DB),
		livechatmodel.NewAgentModel(d.DB),
		livechatmodel.NewConversationModel(d.DB),
		livechatmodel.NewMessageModel(d.DB),
		livechatmodel.NewRoomModel(d.DB),
		d,
	)
}

func newServiceWithStores(st settingsStore, ag agentStore, cv convStore, ms msgStore, rm roomStore, d ServiceDeps) *Service {
	var locker schedule.Locker
	if d.DB != nil {
		locker = schedule.NewPostgresLocker(d.DB)
	} else {
		locker = schedule.NewMemoryLocker()
	}
	return &Service{
		settings:       st,
		agents:         ag,
		convs:          cv,
		msgs:           ms,
		rooms:          rm,
		cookieSecret:   d.CookieSecret,
		projects:       d.Projects,
		moduleSettings: d.ModuleSettings,
		ai:             d.AI,
		knowledge:      d.Knowledge,
		admins:         d.Admins,
		roleMembers:    d.RoleMembers,
		imBridge:       d.IMBridge,
		hub:            d.Hub,
		permCheck:      d.PermCheck,
		locker:         locker,
	}
}

func (s *Service) hasIMPerm(ctx context.Context, adminUserID uint64, permCode string) bool {
	if s == nil || s.permCheck == nil {
		return true
	}
	return s.permCheck(ctx, adminUserID, permCode)
}

func (s *Service) resolveProjectID(ctx context.Context, explicit string) (string, error) {
	pid, err := projectcontract.Resolve(ctx, s.projects, explicit, livechatenums.Err(livechatenums.ErrLcNoProject))
	if err != nil {
		return "", mapRLSErr(err)
	}
	if err := validateUUIDParam(pid); err != nil {
		return "", err
	}
	return pid, nil
}

func (s *Service) publishConvEvent(ctx context.Context, projectID, convID, event string, payload any) {
	if s == nil || s.hub == nil || payload == nil {
		return
	}
	// Hub.Publish 内部会执行 json.Marshal，此处直接传入结构化对象避免双重编码为 Base64 字符串。
	_ = s.hub.Publish(ctx, projectID, "livechat-conv-"+convID, event, payload)
	_ = s.hub.Publish(ctx, projectID, "livechat-admin", event, payload)
}

func (s *Service) appendMessage(ctx context.Context, projectID, convID, senderType, senderID, senderName, content, imBotID, imMsgID string, now time.Time) (*livechatmodel.MessageEntity, error) {
	return s.appendMessageWithTokens(ctx, projectID, convID, senderType, senderID, senderName, content, imBotID, imMsgID, 0, now)
}

func (s *Service) appendMessageWithTokens(ctx context.Context, projectID, convID, senderType, senderID, senderName, content, imBotID, imMsgID string, aiTokens int, now time.Time) (*livechatmodel.MessageEntity, error) {
	msg := &livechatmodel.MessageEntity{
		ProjectID:      projectID,
		ConversationID: convID,
		SenderType:     senderType,
		SenderID:       senderID,
		SenderName:     senderName,
		Content:        content,
		IMBotID:        imBotID,
		IMMsgID:        imMsgID,
		AITokensUsed:   aiTokens,
		CreatedAt:      now,
	}
	err := s.convs.InProjectTx(ctx, projectID, func(tx *gorm.DB) error {
		return s.msgs.CreateTx(ctx, tx, msg)
	})
	if err != nil {
		return nil, mapRLSErr(err)
	}
	return msg, nil
}

func toMessageResp(m *livechatmodel.MessageEntity) livechatdto.MessageResp {
	return livechatdto.MessageResp{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		SenderType:     m.SenderType,
		SenderID:       m.SenderID,
		SenderName:     m.SenderName,
		Content:        m.Content,
		CreateTime:     utils.NewJSONTime(m.CreatedAt),
	}
}

func (s *Service) resolveAdminNames(ctx context.Context, ids []uint64) map[uint64]string {
	out := make(map[uint64]string)
	if s == nil || s.admins == nil || len(ids) == 0 {
		return out
	}
	uniq := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out
	}
	basics, err := s.admins.AdminsByIDs(ctx, uniq)
	if err != nil {
		return out
	}
	for id, b := range basics {
		name := strings.TrimSpace(b.DisplayName)
		if name == "" {
			name = strings.TrimSpace(b.Username)
		}
		out[id] = name
	}
	return out
}

func toConversationResp(c *livechatmodel.ConversationEntity, adminNames map[uint64]string) livechatdto.ConversationResp {
	adminName := ""
	if c.AssignedAdminID > 0 {
		adminName = adminNames[c.AssignedAdminID]
	}
	return livechatdto.ConversationResp{
		ID:                 c.ID,
		ProjectID:          c.ProjectID,
		ShortCode:          c.ShortCode,
		VisitorName:        c.VisitorName,
		VisitorContact:     c.VisitorContact,
		SourceURL:          c.SourceURL,
		Status:             c.Status,
		AssignedAdminID:    c.AssignedAdminID,
		AssignedAdminName:  adminName,
		IMChatID:           c.IMChatID,
		LastMessagePreview: c.LastMessagePreview,
		LastMessageAt:      utils.NewJSONTime(c.LastMessageAt),
		CreateTime:         utils.NewJSONTime(c.CreatedAt),
	}
}

func previewRunes(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 {
		return text
	}
	r := []rune(text)
	if len(r) <= limit {
		return text
	}
	return string(r[:limit]) + "…"
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func nowOf(ctx context.Context) time.Time {
	return clock.Now(ctx)
}
