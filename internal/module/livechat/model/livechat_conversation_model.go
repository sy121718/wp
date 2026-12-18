package livechatmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// ConversationEntity 对应 public.livechat_conversations 表。
type ConversationEntity struct {
	ID                 string     `gorm:"column:id;primaryKey"`
	ProjectID          string     `gorm:"column:project_id"`
	ShortCode          int        `gorm:"column:short_code"`
	VisitorKey         string     `gorm:"column:visitor_key"`
	VisitorName        string     `gorm:"column:visitor_name"`
	VisitorContact     string     `gorm:"column:visitor_contact"`
	SourceURL          string     `gorm:"column:source_url"`
	Status             string     `gorm:"column:status"`
	AssignedAdminID    uint64     `gorm:"column:assigned_admin_id"`
	TriedAdminIDsJSON  []byte     `gorm:"column:tried_admin_ids_json"`
	AssignDeadlineAt   *time.Time `gorm:"column:assign_deadline_at"`
	IMBotID            string     `gorm:"column:im_bot_id"`
	IMExternalUserID   string     `gorm:"column:im_external_user_id"`
	IMChatID           string     `gorm:"column:im_chat_id"`
	AITokensUsed       int        `gorm:"column:ai_tokens_used"`
	LastMessagePreview string     `gorm:"column:last_message_preview"`
	LastMessageAt      time.Time  `gorm:"column:last_message_at"`
	CreatedAt          time.Time  `gorm:"column:create_time"`
	UpdatedAt          time.Time  `gorm:"column:update_time"`
}

func (ConversationEntity) TableName() string { return "livechat_conversations" }

// ConversationListFilter 描述会话分页查询筛选条件。
type ConversationListFilter struct {
	Status  string
	Keyword string
	Page    int
	Limit   int
}

// ConversationModel 封装 livechat_conversations 表的 RLS 作用域读写原语。
type ConversationModel struct {
	db *gorm.DB
}

func NewConversationModel(db *gorm.DB) *ConversationModel { return &ConversationModel{db: db} }

func (m *ConversationModel) InProjectTx(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	if m == nil || m.db == nil {
		return errors.New("livechat: db unavailable")
	}
	return rls.InProjectScope(ctx, m.db, strings.TrimSpace(projectID), fn)
}

func (m *ConversationModel) Get(ctx context.Context, projectID, id string) (*ConversationEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var e ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", pid, strings.TrimSpace(id)).First(&e).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (m *ConversationModel) GetByShortCode(ctx context.Context, projectID string, shortCode int) (*ConversationEntity, error) {
	if m == nil || m.db == nil || shortCode <= 0 {
		return nil, errors.New("livechat: invalid shortCode")
	}
	pid := strings.TrimSpace(projectID)
	var e ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND short_code = ?", pid, shortCode).First(&e).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (m *ConversationModel) FindOpenByVisitor(ctx context.Context, projectID, visitorKey string) (*ConversationEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var e ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND visitor_key = ? AND status <> ?", pid, strings.TrimSpace(visitorKey), "closed").
			Order("last_message_at DESC").
			First(&e).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (m *ConversationModel) ListPage(ctx context.Context, projectID string, f ConversationListFilter) (int64, []*ConversationEntity, error) {
	if m == nil || m.db == nil {
		return 0, nil, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 20
	}
	var total int64
	var list []*ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		q := tx.Model(&ConversationEntity{}).Where("project_id = ?", pid)
		if st := strings.TrimSpace(f.Status); st != "" && st != "all" {
			q = q.Where("status = ?", st)
		}
		if kw := strings.TrimSpace(f.Keyword); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("visitor_name ILIKE ? OR last_message_preview ILIKE ?", like, like)
		}
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		return q.Order("last_message_at DESC, create_time DESC").
			Offset((f.Page - 1) * f.Limit).
			Limit(f.Limit).
			Find(&list).Error
	})
	return total, list, err
}

func (m *ConversationModel) ListActiveByAdmin(ctx context.Context, projectID string, adminID uint64) ([]*ConversationEntity, error) {
	if m == nil || m.db == nil || adminID == 0 {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	var list []*ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND assigned_admin_id = ? AND status IN ?", pid, adminID, []string{"pending_agent", "human_handoff"}).
			Order("last_message_at DESC").
			Find(&list).Error
	})
	return list, err
}

func (m *ConversationModel) CountActiveByAdmins(ctx context.Context, projectID string) (map[uint64]int, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("livechat: db unavailable")
	}
	type row struct {
		AssignedAdminID uint64 `gorm:"column:assigned_admin_id"`
		Cnt             int    `gorm:"column:cnt"`
	}
	pid := strings.TrimSpace(projectID)
	var rows []row
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Model(&ConversationEntity{}).
			Select("assigned_admin_id, COUNT(*) AS cnt").
			Where("project_id = ? AND assigned_admin_id > 0 AND status IN ?", pid, []string{"pending_agent", "human_handoff"}).
			Group("assigned_admin_id").
			Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]int, len(rows))
	for _, r := range rows {
		out[r.AssignedAdminID] = r.Cnt
	}
	return out, nil
}

func (m *ConversationModel) ListExpiredPending(ctx context.Context, projectID string, before time.Time) ([]*ConversationEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var list []*ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND status = ? AND assign_deadline_at IS NOT NULL AND assign_deadline_at <= ?", pid, "pending_agent", before).
			Order("assign_deadline_at ASC").
			Find(&list).Error
	})
	return list, err
}

func (m *ConversationModel) SumTodayAITokens(ctx context.Context, projectID string, dayStart time.Time) (int, error) {
	if m == nil || m.db == nil {
		return 0, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var total int
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Model(&ConversationEntity{}).
			Select("COALESCE(SUM(ai_tokens_used), 0)").
			Where("project_id = ? AND last_message_at >= ?", pid, dayStart).
			Scan(&total).Error
	})
	return total, err
}

func (m *ConversationModel) NextShortCodeTx(ctx context.Context, tx *gorm.DB, projectID string) (int, error) {
	var maxCode int
	err := tx.Model(&ConversationEntity{}).
		Select("COALESCE(MAX(short_code), 100)").
		Where("project_id = ?", strings.TrimSpace(projectID)).
		Scan(&maxCode).Error
	if err != nil {
		return 0, err
	}
	return maxCode + 1, nil
}

func (m *ConversationModel) CreateTx(ctx context.Context, tx *gorm.DB, e *ConversationEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *ConversationModel) SaveStateTx(ctx context.Context, tx *gorm.DB, e *ConversationEntity) error {
	return tx.WithContext(ctx).Model(&ConversationEntity{}).
		Where("project_id = ? AND id = ?", e.ProjectID, e.ID).
		Select(
			"status", "assigned_admin_id", "tried_admin_ids_json",
			"assign_deadline_at", "im_bot_id", "im_external_user_id", "im_chat_id",
			"ai_tokens_used", "last_message_preview", "last_message_at", "update_time",
		).
		Updates(e).Error
}

func (m *ConversationModel) GetByIMChatID(ctx context.Context, projectID, imBotID, imChatID string) (*ConversationEntity, error) {
	if m == nil || m.db == nil || strings.TrimSpace(imBotID) == "" || strings.TrimSpace(imChatID) == "" {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	var e ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND im_bot_id = ? AND im_chat_id = ?", pid, strings.TrimSpace(imBotID), strings.TrimSpace(imChatID)).
			Order("last_message_at DESC").
			First(&e).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

// FindLatestRoomByVisitor 查询同一访客最近一条尚未主动解散的 IM 专属群会话（不限 closed/bot_auto 状态，供回头客复用原群）。
func (m *ConversationModel) FindLatestRoomByVisitor(ctx context.Context, projectID, visitorKey string) (*ConversationEntity, error) {
	if m == nil || m.db == nil || strings.TrimSpace(visitorKey) == "" {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	var e ConversationEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND visitor_key = ? AND im_chat_id <> ''", pid, strings.TrimSpace(visitorKey)).
			Order("last_message_at DESC").
			First(&e).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

// ClaimResult 描述专属群/公海回复时的原子抢单结果。
type ClaimResult struct {
	Claimed      bool
	Closed       bool
	PrevStatus   string
	OwnerAdminID uint64
	PrevBotID    string
	PrevChatID   string
	Conv         *ConversationEntity
}

// ClaimForReplyTx 行锁校验并原子抢占公海会话：仅当未结单且尚未被其他客服接入（非他人 human_handoff）时接管并切换活跃专属群。
func (m *ConversationModel) ClaimForReplyTx(ctx context.Context, tx *gorm.DB, projectID, convID string, adminUserID uint64, botID, extUserID, chatID, preview string, now time.Time) (*ClaimResult, error) {
	var cur ConversationEntity
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id = ? AND id = ?", strings.TrimSpace(projectID), strings.TrimSpace(convID)).
		First(&cur).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if cur.Status == "closed" {
		return &ClaimResult{Closed: true, PrevStatus: cur.Status, Conv: &cur}, nil
	}
	if cur.Status == "human_handoff" && cur.AssignedAdminID != 0 && cur.AssignedAdminID != adminUserID {
		return &ClaimResult{Claimed: false, PrevStatus: cur.Status, OwnerAdminID: cur.AssignedAdminID, Conv: &cur}, nil
	}
	prevStatus := cur.Status
	prevBot, prevChat := cur.IMBotID, cur.IMChatID
	cur.Status = "human_handoff"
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
	if err := m.SaveStateTx(ctx, tx, &cur); err != nil {
		return nil, err
	}
	return &ClaimResult{
		Claimed:      true,
		PrevStatus:   prevStatus,
		OwnerAdminID: adminUserID,
		PrevBotID:    prevBot,
		PrevChatID:   prevChat,
		Conv:         &cur,
	}, nil
}
