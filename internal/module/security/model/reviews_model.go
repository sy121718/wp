package securitymodel

import (
	"context"
	"time"

	"go_wp/pkg/risk"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ReviewEntity 复用内存事件和持久化证据字段。外部请求标识不进入数据库。
type ReviewEntity struct {
	ID                                    string `gorm:"primaryKey"`
	Verdict                               string
	Version, ReviewedBy                   uint64
	ReviewedAt                            time.Time
	Score                                 int
	ChallengeSuggested, ChallengeRequired bool
	At                                    time.Time `gorm:"column:create_time;autoCreateTime:false"`
	UpdateTime                            time.Time `gorm:"autoUpdateTime:false"`
	ExpiresAt                             time.Time
	Action                                risk.Action
	RequestID, TraceID                    string `gorm:"-"`
	Provider, Fingerprint, Reasons        string
	Suggested, Denied                     bool
	Status                                int
}

func (ReviewEntity) TableName() string { return "sys_security_reviews" }

type ReviewCounts struct {
	Total                     int64
	FalsePositives, Malicious int
}

// 重试相同事件时不得覆盖已提交的人工结论。
func (m *Model) CreateReviews(ctx context.Context, rows []ReviewEntity) error {
	return m.db.WithContext(ctx).Omit("ReviewedAt").Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

func (m *Model) CountReviewsTx(tx *gorm.DB, now time.Time) (ReviewCounts, error) {
	var counts ReviewCounts
	err := tx.Model(&ReviewEntity{}).Where("expires_at > ?", now).
		Select("COUNT(*) AS total, COUNT(*) FILTER (WHERE verdict = 'false_positive') AS false_positives, COUNT(*) FILTER (WHERE verdict = 'malicious') AS malicious").Scan(&counts).Error
	return counts, err
}

func (m *Model) ListReviewsTx(tx *gorm.DB, now time.Time, offset, limit int) ([]ReviewEntity, error) {
	var rows []ReviewEntity
	err := tx.Where("expires_at > ?", now).Order("create_time DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, err
}

func (m *Model) PatchReview(ctx context.Context, id string, version, userID uint64, verdict string, now time.Time) (bool, error) {
	res := m.db.WithContext(ctx).Model(&ReviewEntity{}).Where("id = ? AND version = ? AND expires_at > ?", id, version, now).
		Updates(map[string]any{"version": version + 1, "verdict": verdict, "reviewed_by": userID, "reviewed_at": now, "update_time": now})
	return res.RowsAffected == 1, res.Error
}

func (m *Model) DeleteExpiredReviews(ctx context.Context, now time.Time, limit int) (int64, error) {
	db := m.db.WithContext(ctx)
	expired := db.Model(&ReviewEntity{}).Select("id").Where("expires_at <= ?", now).Order("expires_at").Limit(limit)
	res := db.Where("id IN (?)", expired).Delete(&ReviewEntity{})
	return res.RowsAffected, res.Error
}
