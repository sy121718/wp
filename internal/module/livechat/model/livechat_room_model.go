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

// RoomEntity 对应 public.livechat_conv_rooms 表，记录所有尚未主动解散的 IM 专属接待群与归属会话。
type RoomEntity struct {
	ProjectID      string    `gorm:"column:project_id"`
	IMBotID        string    `gorm:"column:im_bot_id;primaryKey"`
	IMChatID       string    `gorm:"column:im_chat_id;primaryKey"`
	ConversationID string    `gorm:"column:conversation_id"`
	VisitorKey     string    `gorm:"column:visitor_key"`
	AdminUserID    uint64    `gorm:"column:admin_user_id"`
	ExternalUserID string    `gorm:"column:external_user_id"`
	CreatedAt      time.Time `gorm:"column:create_time"`
	UpdatedAt      time.Time `gorm:"column:update_time"`
}

func (RoomEntity) TableName() string { return "livechat_conv_rooms" }

// RoomModel 封装 livechat_conv_rooms 表的 RLS 作用域读写原语。
type RoomModel struct {
	db *gorm.DB
}

func NewRoomModel(db *gorm.DB) *RoomModel { return &RoomModel{db: db} }

// UpsertTx 登记或更新一个专属群与会话、访客、销售的映射关系。
func (m *RoomModel) UpsertTx(ctx context.Context, tx *gorm.DB, e *RoomEntity) error {
	if e == nil || strings.TrimSpace(e.IMBotID) == "" || strings.TrimSpace(e.IMChatID) == "" {
		return nil
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "im_bot_id"}, {Name: "im_chat_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"project_id", "conversation_id", "visitor_key", "admin_user_id", "external_user_id", "update_time",
		}),
	}).Create(e).Error
}

// GetByBotChat 根据 botID + chatID 查询尚未解散的专属群映射。
func (m *RoomModel) GetByBotChat(ctx context.Context, projectID, botID, chatID string) (*RoomEntity, error) {
	if m == nil || m.db == nil || strings.TrimSpace(botID) == "" || strings.TrimSpace(chatID) == "" {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	var e RoomEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND im_bot_id = ? AND im_chat_id = ?", pid, strings.TrimSpace(botID), strings.TrimSpace(chatID)).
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

// FindLatestByVisitorAndAdmin 查找同一访客与指定销售之间最近未解散的专属群（用于改派或回访时原群直连复用）。
func (m *RoomModel) FindLatestByVisitorAndAdmin(ctx context.Context, projectID, visitorKey string, adminUserID uint64) (*RoomEntity, error) {
	if m == nil || m.db == nil || strings.TrimSpace(visitorKey) == "" || adminUserID == 0 {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	var e RoomEntity
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND visitor_key = ? AND admin_user_id = ?", pid, strings.TrimSpace(visitorKey), adminUserID).
			Order("update_time DESC").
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

// DeleteTx 移除已解散专属群的映射记录。
func (m *RoomModel) DeleteTx(ctx context.Context, tx *gorm.DB, projectID, botID, chatID string) error {
	if strings.TrimSpace(botID) == "" || strings.TrimSpace(chatID) == "" {
		return nil
	}
	return tx.WithContext(ctx).
		Where("project_id = ? AND im_bot_id = ? AND im_chat_id = ?", strings.TrimSpace(projectID), strings.TrimSpace(botID), strings.TrimSpace(chatID)).
		Delete(&RoomEntity{}).Error
}
