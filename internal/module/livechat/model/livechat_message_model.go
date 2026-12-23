package livechatmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// MessageEntity 对应 public.livechat_messages 表。
type MessageEntity struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement"`
	ProjectID      string    `gorm:"column:project_id"`
	ConversationID string    `gorm:"column:conversation_id"`
	SenderType     string    `gorm:"column:sender_type"`
	SenderID       string    `gorm:"column:sender_id"`
	SenderName     string    `gorm:"column:sender_name"`
	Content        string    `gorm:"column:content"`
	IMBotID        string    `gorm:"column:im_bot_id"`
	IMMsgID        string    `gorm:"column:im_msg_id"`
	AITokensUsed   int       `gorm:"column:ai_tokens_used"`
	CreatedAt      time.Time `gorm:"column:create_time"`
}

func (MessageEntity) TableName() string { return "livechat_messages" }

// MessageModel 封装 livechat_messages 表的 RLS 作用域读写原语。
type MessageModel struct {
	db *gorm.DB
}

func NewMessageModel(db *gorm.DB) *MessageModel { return &MessageModel{db: db} }

func (m *MessageModel) ListByConversation(ctx context.Context, projectID, convID string, limit int) ([]*MessageEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var list []*MessageEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		q := tx.Where("project_id = ? AND conversation_id = ?", pid, strings.TrimSpace(convID))
		if limit > 0 {
			// 有上限时倒序取最新 limit 条再反转为时间正序，避免长会话截断掉最新消息。
			return q.Order("id DESC").Limit(limit).Find(&list).Error
		}
		return q.Order("id ASC").Find(&list).Error
	})
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(list) > 1 {
		for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
			list[i], list[j] = list[j], list[i]
		}
	}
	return list, nil
}

// SumTodayAITokens 按消息创建时间统计当日实际消耗的 AI token 总量，避免跨天老会话回访误算历史总量。
func (m *MessageModel) SumTodayAITokens(ctx context.Context, projectID string, dayStart time.Time) (int, error) {
	if m == nil || m.db == nil {
		return 0, errors.New("livechat: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var total int
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Model(&MessageEntity{}).
			Select("COALESCE(SUM(ai_tokens_used), 0)").
			Where("project_id = ? AND create_time >= ?", pid, dayStart).
			Scan(&total).Error
	})
	return total, err
}

func (m *MessageModel) FindByIMRef(ctx context.Context, projectID, imBotID, imMsgID string) (*MessageEntity, error) {
	if m == nil || m.db == nil || strings.TrimSpace(imBotID) == "" || strings.TrimSpace(imMsgID) == "" {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	var e MessageEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND im_bot_id = ? AND im_msg_id = ?", pid, strings.TrimSpace(imBotID), strings.TrimSpace(imMsgID)).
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

func (m *MessageModel) CreateTx(ctx context.Context, tx *gorm.DB, e *MessageEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}
