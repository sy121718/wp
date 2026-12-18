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
		q := tx.Where("project_id = ? AND conversation_id = ?", pid, strings.TrimSpace(convID)).
			Order("id ASC")
		if limit > 0 {
			q = q.Limit(limit)
		}
		return q.Find(&list).Error
	})
	return list, err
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
