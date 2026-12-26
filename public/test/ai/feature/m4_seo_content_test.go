package feature

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
	knowledgemodel "go_wp/internal/module/knowledge/model"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	seoservice "go_wp/internal/module/seo/service"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

// TestM4_SEOContentAndKnowledgeIsolation 验证 S01–S11。
func TestM4_SEOContentAndKnowledgeIsolation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projSvc := projectservice.NewService(db)
	proj, err := projSvc.Create(ctx, &projectdto.CreateReq{Name: "M4 SEO Project"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	a, err := sites.GetDefaultSite(ctx, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: proj.ID, Code: "second", Name: "站乙", PrimaryDomain: "shop-b.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	siteA, siteB := a.ID, b.ID

	// S01: 内置技能全量幂等注册（零开发机目录依赖）。
	t.Run("S01_builtin_skills_registered", func(t *testing.T) {
		skSvc := skillservice.New(db, nil, projSvc)
		if err := skSvc.EnsureBuiltins(ctx); err != nil {
			t.Fatalf("EnsureBuiltins failed: %v", err)
		}
		var cnt int64
		db.Table("skill_packages").Count(&cnt)
		if cnt < 7 {
			t.Fatalf("expected >=7 builtin skills, got %d", cnt)
		}
	})

	// S04: 知识库站点级隔离（工程共享 + 本站专属可见，同工程他站专属严格不可见）。
	t.Run("S04_knowledge_site_isolation", func(t *testing.T) {
		seedDoc := func(key, title, body string, sid *string) {
			docID := uuid.NewString()
			verID := uuid.NewString()
			chunkID := uuid.NewString()
			err := rls.InProjectScope(ctx, db, proj.ID, func(tx *gorm.DB) error {
				if err := tx.Create(&knowledgemodel.Document{
					ID: docID, ProjectID: proj.ID, SiteID: sid, DocKey: key, DocType: "doc", Title: title, Visibility: "project",
				}).Error; err != nil {
					return err
				}
				if err := tx.Create(&knowledgemodel.Version{
					ID: verID, ProjectID: proj.ID, DocumentID: docID, VersionNo: 1, Content: body, ContentSHA256: "abc", ObservedAt: time.Now().UTC(), IsCurrent: true,
				}).Error; err != nil {
					return err
				}
				return tx.Create(&knowledgemodel.Chunk{
					ID: chunkID, ProjectID: proj.ID, DocumentID: docID, DocumentVersionID: verID, ChunkNo: 1, Content: body, StartOffset: 0, EndOffset: len(body),
				}).Error
			})
			if err != nil {
				t.Fatalf("seed doc %s: %v", key, err)
			}
		}
		seedDoc("shared-brand", "品牌手册", "春日绿植品牌共有规范", nil)
		seedDoc("site-a-only", "站甲专属", "春日绿植站甲限定配送政策", &siteA)
		seedDoc("site-b-only", "站乙专属", "春日绿植站乙机密定价说明", &siteB)

		kbSvc := knowledgeservice.New(db, projSvc)
		hitsA, err := kbSvc.Search(ctx, knowledgecontract.SearchReq{ProjectID: proj.ID, SiteID: siteA, Query: "春日绿植", Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(hitsA) != 2 {
			t.Fatalf("expected 2 hits for siteA (shared+siteA), got %d: %+v", len(hitsA), hitsA)
		}
		for _, h := range hitsA {
			if h.DocKey == "site-b-only" {
				t.Fatalf("cross-site knowledge leak detected: %+v", h)
			}
		}
		hitsShared, err := kbSvc.Search(ctx, knowledgecontract.SearchReq{ProjectID: proj.ID, SiteID: "", Query: "春日绿植", Limit: 10})
		if err != nil || len(hitsShared) != 1 || hitsShared[0].DocKey != "shared-brand" {
			t.Fatalf("expected only shared doc when siteID empty, got %+v err=%v", hitsShared, err)
		}
		t.Run("workbench_scope_and_revocation", func(t *testing.T) { assertWorkbenchKnowledge(t, db, sites, kbSvc, proj.ID, siteA, siteB) })
	})

	// S02/S03/S06/S07/S08/S09/S10/S11
	t.Run("S02_S03_S06_S07_S08_S09_S10_S11_seo_policies_audit_and_copy_protect", func(t *testing.T) {
		pDeep := seoservice.ResolveSiteSEOPolicy("standard", "deep", false)
		if pDeep.Mode != "deep" || pDeep.Source != "site_override" || pDeep.ExternalCallsAllowed || len(pDeep.UnverifiedItems) == 0 {
			t.Fatalf("unexpected deep policy: %+v", pDeep)
		}
		kwDup := seoservice.CheckKeywordOwnership(map[string]string{"绿植花盆": "/category/planters"}, "绿植花盆", "transactional")
		if !kwDup.DuplicateRisk || kwDup.ExistingURL != "/category/planters" {
			t.Fatalf("expected duplicate keyword risk, got %+v", kwDup)
		}
		kwComp := seoservice.CheckKeywordOwnership(nil, "陶瓷花盆对比", "comparison")
		if kwComp.RecommendedType != "comparison_article" {
			t.Fatalf("expected comparison_article, got %+v", kwComp)
		}

		// S06: 虚构实测被独立只读审核拦阻，禁引他站 URL 也被检出；未通过不得 AI 发布。
		badDraft := "经本实验室实测提升300%，详见 https://forbidden.example/x"
		auditFail := seoservice.AuditContentCandidate(seoservice.ContentAuditInput{
			DraftText: badDraft, VerifiedSources: []string{"商品材质：陶瓷"}, ForbiddenURLs: []string{"https://forbidden.example/x"},
			Attempt: 1, MaxAutoRevisions: 3,
		})
		if auditFail.Verdict == "approved" || auditFail.CanAIPublish || !auditFail.ReadOnlyEnforced || len(auditFail.Findings) < 2 {
			t.Fatalf("expected audit failure, got %+v", auditFail)
		}
		// S07: 达上限 3 次自动修订停机交人工。
		auditLimit := seoservice.AuditContentCandidate(seoservice.ContentAuditInput{
			DraftText: badDraft, VerifiedSources: []string{"商品材质：陶瓷"}, Attempt: 3, MaxAutoRevisions: 3,
		})
		if !auditLimit.HandOffToHuman || auditLimit.CanAIPublish {
			t.Fatalf("expected HandOffToHuman at limit 3, got %+v", auditLimit)
		}
		// S06: 通过后改稿立即使旧审核失效。
		goodDraft := "采用高温烧制陶瓷工艺。"
		auditOK := seoservice.AuditContentCandidate(seoservice.ContentAuditInput{DraftText: goodDraft, VerifiedSources: []string{"陶瓷工艺"}, Attempt: 1})
		if !auditOK.CanAIPublish || !seoservice.IsAuditStillValid(auditOK, goodDraft) {
			t.Fatalf("expected approved audit valid: %+v", auditOK)
		}
		if seoservice.IsAuditStillValid(auditOK, goodDraft+"追加改动") {
			t.Fatalf("audit must be invalidated after draft edit")
		}

		// S08: 商品文案逐字段保护。
		curProd := map[string]any{"title": "旧标题", "imageAlt": "旧图", "price": 9900, "sku": "SKU-1", "stock": 50}
		updated, err := productservice.ApplyCopyFields(curProd, map[string]any{"title": "新标题", "imageAlt": "新图", "subtitle": "副标题", "price": 1}, []string{"title", "imageAlt"})
		if err != nil {
			t.Fatal(err)
		}
		if updated["title"] != "新标题" || updated["imageAlt"] != "新图" || updated["price"] != 9900 || updated["sku"] != "SKU-1" || updated["stock"] != 50 {
			t.Fatalf("unselected or protected fields mutated: %+v", updated)
		}
		if _, err := productservice.ApplyCopyFields(curProd, map[string]any{"price": 1}, []string{"price"}); err == nil || !strings.Contains(err.Error(), "PRODUCT_PROTECTED_FIELD") {
			t.Fatalf("expected protected field error for price, got %v", err)
		}

		// S09/S10/S11: SEO 面板草稿与发布面分离检查、JSON-LD 重复阻断、跨站 canonical 阻断。
		draftPanel := seoservice.InspectSEOPanel(seoservice.SEOPanelInput{
			Scope: "draft", Title: "春日选物", Description: "精选", Canonical: "https://other-site.example/p", ExpectedHost: "site-a.example", JSONLDCount: 2, Indexable: true,
		})
		byKey := map[string]seoservice.SEOPanelItem{}
		for _, it := range draftPanel.Items {
			byKey[it.Key] = it
		}
		if byKey["canonical"].Status != "block" || byKey["json_ld"].Status != "block" || byKey["sitemap"].Status != "unchecked" {
			t.Fatalf("unexpected draft SEO panel: %+v", byKey)
		}
		pubPanel := seoservice.InspectSEOPanel(seoservice.SEOPanelInput{
			Scope: "published", Title: "春日选物", Description: "精选", Canonical: "https://site-a.example/p", ExpectedHost: "site-a.example", JSONLDCount: 1, Indexable: true, SitemapSynced: true,
		})
		for _, it := range pubPanel.Items {
			if it.Key == "sitemap" && it.Status != "pass" {
				t.Fatalf("expected sitemap pass on published patrol, got %+v", it)
			}
		}
	})
}
