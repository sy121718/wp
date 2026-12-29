package unit

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	pagedto "go_wp/internal/module/page/dto"
)

func TestBuildFailsWhenDependencyWriteFails(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	page := createPage(t, svc, projectID, "/deps-fail", headingDocument)

	// 使用真实产物通过归属校验，仅在当前测试库写入依赖行时制造失败。
	if err := db.Exec(`ALTER TABLE page_dependencies ADD CONSTRAINT reject_test_dependency CHECK (false) NOT VALID`).Error; err != nil {
		t.Fatalf("注入依赖写入故障失败: %v", err)
	}
	_, err := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "reject_test_dependency" {
		t.Fatalf("构建应返回依赖表写入错误，实际: %v", err)
	}

	var staged int64
	if err := db.Raw(`SELECT COUNT(*) FROM page_publications WHERE slot = 'staged' AND page_id = ?`, page.ID).Scan(&staged).Error; err != nil {
		t.Fatalf("统计暂存指针失败: %v", err)
	}
	if staged != 0 {
		t.Fatalf("构建失败时暂存指针不应落库，实际 %d 行", staged)
	}
}
