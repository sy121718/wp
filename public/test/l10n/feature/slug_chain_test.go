package feature

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	l10nenums "go_wp/internal/module/l10n/enums"
	l10nservice "go_wp/internal/module/l10n/service"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
	"go_wp/public/test/support"
)

func seedPageRowWithPath(t *testing.T, db *gorm.DB, projectID, siteID, pageID, path, doc string) {
	t.Helper()
	err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		return tx.Exec(
			"INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document, create_time, update_time) "+
				"VALUES (?, ?, ?, 'home', 'none', ?, ?::jsonb, NOW(), NOW())",
			pageID, projectID, siteID, path, doc,
		).Error
	})
	if err != nil {
		t.Fatalf("准备页面行失败：%v", err)
	}
}

func newPageL10nServiceWithSlugs(t *testing.T, db *gorm.DB, pageModel *pagemodel.Model) *l10nservice.Service {
	t.Helper()
	registry := l10n.NewRegistry()
	if err := registry.RegisterProvider(pageL10nProviderForTest(db)); err != nil {
		t.Fatalf("注册 Provider 失败：%v", err)
	}
	rule := publish.NewLangURLRule(true, false, "zh-CN", map[string]string{"zh-CN": "zh", "en-US": "en"})
	return l10nservice.New(l10nservice.Deps{
		DB: db, Registry: registry,
		SlugPolicy: func(context.Context, string) (publish.SlugPolicy, error) {
			return publish.SlugPolicy{Rule: rule, Langs: []string{"zh-CN", "en-US"}}, nil
		},
	})
}

// 本地化 slug：只做编辑态校验与归一化，唯一性裁决留给 page_routes。
func TestPageSlugSlotValidationAndRoutes(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	siteID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-slug")
	seedSiteRow(t, db, projectID, siteID)
	pageID := uuid.NewString()
	seedPageRowWithPath(t, db, projectID, siteID, pageID, "/about", pageChainDoc)

	svc := newPageL10nServiceWithSlugs(t, db, pagemodel.NewPageModel(db))
	ctx := context.Background()

	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: builder.PageSlugSlot, Lang: "zh-CN", Text: "about-2",
	}); !errors.Is(err, l10nenums.Err(l10nenums.ErrSlugDefLang)) {
		t.Fatalf("主语言 slug 覆写应被拒绝，实际 err=%v", err)
	}

	if _, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US", Text: "admin",
	}); !errors.Is(err, l10nenums.Err(l10nenums.ErrBadSlug)) {
		t.Fatalf("保留前缀应被拒绝，实际 err=%v", err)
	}

	row, err := svc.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US", Text: "/About-Us/",
	})
	if err != nil {
		t.Fatalf("合法 slug 写入失败：%v", err)
	}
	if row.DraftText == nil || *row.DraftText != "about-us" {
		t.Fatalf("slug 应归一化为 about-us，实际 %v", row.DraftText)
	}

	ref := l10n.EntityRef{Type: l10n.EntityPage, ID: pageID}
	routes, err := svc.RoutesFor(ctx, projectID, ref, "/about", []string{"zh-CN", "en-US"})
	if err != nil {
		t.Fatalf("解析路由失败：%v", err)
	}
	if len(routes) != 2 || routes[0].Path != "/about" || routes[1].Path != "/en/about" {
		t.Fatalf("草稿 slug 不得参与路由，未审核时应回退主语言：%+v", routes)
	}

	if row.DraftSourceHash == nil {
		t.Fatal("草稿源哈希应存在")
	}
	if _, err := svc.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: projectID, EntityType: l10n.EntityPage, EntityID: pageID,
		SlotPath: builder.PageSlugSlot, Lang: "en-US",
		ExpectedVersion: row.Version, ExpectedSourceHash: *row.DraftSourceHash,
	}); err != nil {
		t.Fatalf("审核 slug 失败：%v", err)
	}

	routes, err = svc.RoutesFor(ctx, projectID, ref, "/about", []string{"zh-CN", "en-US"})
	if err != nil {
		t.Fatalf("审核后解析路由失败：%v", err)
	}
	if len(routes) != 2 || routes[1].Path != "/en/about-us" {
		t.Fatalf("已审 slug 应生成 /en/about-us，实际 %+v", routes)
	}

	// 首页（"/"）没有可覆写片段：不生成 slug 槽位。
	homeID := uuid.NewString()
	seedPageRowWithPath(t, db, projectID, siteID, homeID, "/", pageChainDoc)
	homeRows, err := svc.RoutesFor(ctx, projectID, l10n.EntityRef{Type: l10n.EntityPage, ID: homeID}, "/", []string{"zh-CN", "en-US"})
	if err != nil {
		t.Fatalf("首页解析失败：%v", err)
	}
	// LangURLRule 把首页规范成 "/index"（默认语言无前缀、其余加前缀）。
	if len(homeRows) != 2 || homeRows[0].Path != "/index" || homeRows[1].Path != "/en/index" {
		t.Fatalf("首页路径应按语言规则生成: %+v", homeRows)
	}
}
