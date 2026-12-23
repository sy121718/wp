package livechatmodel_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	livechatmodel "go_wp/internal/module/livechat/model"
	"go_wp/public/test/support"
)

func TestNextShortCodeTxConcurrentNoCollision(t *testing.T) {
	ctx := context.Background()
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	now := time.Now().UTC()
	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, 'lc-test', '{}'::jsonb, ?, ?)`, projectID, now, now).Error; err != nil {
		t.Fatalf("insert project: %v", err)
	}

	m := livechatmodel.NewConversationModel(db)
	const workers = 32
	codes := make(chan int, workers)
	errs := make(chan error, workers)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			err := m.InProjectTx(ctx, projectID, func(tx *gorm.DB) error {
				code, err := m.NextShortCodeTx(ctx, tx, projectID)
				if err != nil {
					return err
				}
				e := &livechatmodel.ConversationEntity{
					ID:                 uuid.NewString(),
					ProjectID:          projectID,
					ShortCode:          code,
					VisitorKey:         fmt.Sprintf("v-%d", idx),
					VisitorName:        fmt.Sprintf("访客 #%d", code),
					Status:             "bot_auto",
					TriedAdminIDsJSON:  []byte("[]"),
					LastMessagePreview: "hi",
					LastMessageAt:      now,
					CreatedAt:          now,
					UpdatedAt:          now,
				}
				if err := m.CreateTx(ctx, tx, e); err != nil {
					return err
				}
				codes <- code
				return nil
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(codes)
	close(errs)

	for err := range errs {
		t.Fatalf("并发创建会话不应撞唯一键或报错: %v", err)
	}
	seen := make(map[int]bool, workers)
	for code := range codes {
		if code < 101 {
			t.Fatalf("short_code 应 >= 101，实际 %d", code)
		}
		if seen[code] {
			t.Fatalf("short_code 重复: %d", code)
		}
		seen[code] = true
	}
	if len(seen) != workers {
		t.Fatalf("期望 %d 个唯一短号，实际 %d", workers, len(seen))
	}
}
