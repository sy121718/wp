package feature

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func TestArticleHistoryRLS(t *testing.T) {
	ctx := t.Context()
	db := support.NewMigratedPGTestDB(t)
	home, away := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, home, "记录所属工程")
	support.SeedProjectRow(t, db, away, "其他工程")
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer func() {
		if err := tx.Rollback().Error; err != nil {
			t.Error(err)
		}
	}()

	bypass, err := rls.BypassedRole(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if bypass {
		// 仅在隔离库的未提交事务里切换角色，回滚时一并撤销角色和授权。
		role := "hist_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		for _, statement := range []string{
			"CREATE ROLE " + role + " NOLOGIN NOSUPERUSER NOBYPASSRLS",
			"GRANT USAGE ON SCHEMA public TO " + role,
			"GRANT SELECT ON ALL TABLES IN SCHEMA public TO " + role,
			"GRANT INSERT,UPDATE ON public.contents TO " + role,
			"GRANT INSERT ON public.article_changes TO " + role,
			"SET LOCAL ROLE " + role,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	if bypass, err := rls.BypassedRole(ctx, tx); err != nil || bypass {
		t.Fatalf("需要受 RLS 限制的角色 %v %v", bypass, err)
	}
	svc := contentservice.NewService(tx, nil, nil)
	svc.Link(contentservice.ContentLinkDeps{Projects: projectservice.NewService(tx)})
	item, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: home, EntityType: "article", Slug: "one", Data: map[string]any{"title": "仅本工程可见"}})
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.ArticleHistory(ctx, &contentdto.ArticleHistoryQuery{ProjectID: home, ID: item.ID})
	if err != nil || len(page.Rows) != 1 || page.Total != 0 {
		t.Fatalf("所属工程历史 %v %v", page, err)
	}
	for project, want := range map[string]int64{home: 1, away: 0} {
		var n int64
		if err := rls.InProjectScope(ctx, tx, project, func(scope *gorm.DB) error {
			return scope.Table("article_changes").Where("article_id = ?", item.ID).Count(&n).Error
		}); err != nil || n != want {
			t.Fatalf("工程 %s 下应看到 %d 条，实际 %d，错误 %v", project, want, n, err)
		}
	}
}
