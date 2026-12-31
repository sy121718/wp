package presentationmodel_test

import (
	"context"
	"errors"
	"testing"
	"time"

	presentationmodel "go_wp/internal/module/presentation/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

func TestWave4BModelSoftDeleteGCVersionAndLocator(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	m := presentationmodel.NewModel(db)
	ctx := context.Background()

	projectID := "aaaa1111-1111-4111-8111-111111111111"
	siteA := "aaaa2222-2222-4222-8222-222222222221"
	siteB := "aaaa2222-2222-4222-8222-222222222222"
	tplID := "aaaa3333-3333-4333-8333-333333333331"
	entID := "aaaa4444-4444-4444-8444-444444444441"
	inst1 := "aaaa5555-5555-4555-8555-555555555551"
	inst2 := "aaaa5555-5555-4555-8555-555555555552"
	instArch := "aaaa5555-5555-4555-8555-555555555553"
	snapOrphan := "aaaa6666-6666-4666-8666-666666666661"
	snapActive := "aaaa6666-6666-4666-8666-666666666662"
	artOrphan := "aaaa7777-7777-4777-8777-777777777771"
	artActive := "aaaa7777-7777-4777-8777-777777777772"

	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, 'wave4b', '{}'::jsonb, NOW(), NOW())`, projectID).Error; err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		id, code string
		def      bool
	}{{siteA, "a", true}, {siteB, "b", false}} {
		if err := db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default) VALUES (?, ?, ?, ?, 'draft', ?)`, s.id, projectID, s.code, s.code, s.def).Error; err != nil {
			t.Fatal(err)
		}
	}
	tplVerID := "aaaa3333-3333-4333-8333-333333333332"
	if err := db.Exec(`INSERT INTO content_templates (id, project_id, name, entity_type, draft_document, create_time, update_time) VALUES (?, ?, 'tpl', 'product', '{}'::jsonb, NOW(), NOW())`, tplID, projectID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO content_template_versions (id, template_id, version, document, source_hash, created_by, create_time) VALUES (?, ?, 1, '{}'::jsonb, 'h', ?, NOW())`, tplVerID, tplID, projectID).Error; err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	old := now.Add(-48 * time.Hour)
	// BUG-223 / BUG-461: 软删实例后同 (site_id, entity_type, entity_id, instance_role) 与同 (site_id, url_path) 允许重建
	if err := m.CreateInstance(ctx, &presentationmodel.InstanceEntity{
		ID: inst1, ProjectID: projectID, SiteID: siteA, EntityType: "product", EntityID: entID,
		InstanceRole: presentationmodel.InstanceRoleDetail, URLPath: "/p/one", TemplateID: tplID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		return m.RetireInstanceTx(ctx, tx, projectID, inst1, now)
	}); err != nil {
		t.Fatal(err)
	}
	if rows, err := m.DetailInstances(ctx, projectID, "product", []string{entID}); err != nil || len(rows) != 0 {
		t.Fatalf("DetailInstances 不应返回软删实例: rows=%d err=%v", len(rows), err)
	}
	if err := m.CreateInstance(ctx, &presentationmodel.InstanceEntity{
		ID: inst2, ProjectID: projectID, SiteID: siteA, EntityType: "product", EntityID: entID,
		InstanceRole: presentationmodel.InstanceRoleDetail, URLPath: "/p/one", TemplateID: tplID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("退役后同键同路径重建失败 (BUG-223): %v", err)
	}

	// BUG-303: draft_version=0 时乐观锁应生效
	err := db.Transaction(func(tx *gorm.DB) error {
		return m.UpdateInstanceModeTx(tx, projectID, inst2, presentationmodel.RenderModeDocument, json.RawMessage(`{"root":[]}`), now, 0)
	})
	if err != nil {
		t.Fatalf("draft_version=0 首次更新应成功: %v", err)
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		return m.UpdateInstanceModeTx(tx, projectID, inst2, presentationmodel.RenderModeDocument, json.RawMessage(`{"root":[]}`), now, 0)
	})
	if !errors.Is(err, presentationmodel.ErrDraftVersionConflict) {
		t.Fatalf("draft_version=0 过期版本应返回 ErrDraftVersionConflict，实际 %v", err)
	}

	// BUG-097 & BUG-304: GC 保留活跃外键引用并先删依赖明细；UpdateArtifactRegistryVersionTx 刷新版本
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		if err := m.CreateSnapshotTx(tx, &presentationmodel.SnapshotEntity{ID: snapOrphan, PresentationInstanceID: inst2, SourceTemplateVersionID: tplVerID, SourceEntityRevisionID: entID, Document: json.RawMessage(`{}`), CreatedAt: old}); err != nil {
			return err
		}
		if err := m.CreateSnapshotTx(tx, &presentationmodel.SnapshotEntity{ID: snapActive, PresentationInstanceID: inst2, SourceTemplateVersionID: tplVerID, SourceEntityRevisionID: entID, Document: json.RawMessage(`{}`), CreatedAt: old}); err != nil {
			return err
		}
		if err := m.CreateArtifactTx(tx, &presentationmodel.ArtifactEntity{ID: artOrphan, PresentationInstanceID: inst2, SnapshotID: snapOrphan, Version: 1, Lang: "zh-CN", ArtifactHash: "h-orphan", RegistryVersion: "old", Manifest: json.RawMessage(`{}`), PayloadState: "available", CreatedBy: projectID, CreatedAt: old}); err != nil {
			return err
		}
		if err := m.CreateArtifactTx(tx, &presentationmodel.ArtifactEntity{ID: artActive, PresentationInstanceID: inst2, SnapshotID: snapActive, Version: 2, Lang: "zh-CN", ArtifactHash: "h-active", RegistryVersion: "old", Manifest: json.RawMessage(`{}`), PayloadState: "available", CreatedBy: projectID, CreatedAt: old}); err != nil {
			return err
		}
		if err := m.UpdateArtifactRegistryVersionTx(tx, artActive, "new-reg"); err != nil {
			return err
		}
		if err := m.ReplaceDependenciesTx(tx, artOrphan, []presentationmodel.DependencyEntity{{PresentationID: inst2, ArtifactID: artOrphan, DependencyKind: "menu", DependencyKey: "header", LastChecked: old}}); err != nil {
			return err
		}
		return tx.Model(&presentationmodel.InstanceEntity{}).Where("id = ?", inst2).Updates(map[string]any{"active_artifact_id": artActive, "current_snapshot_id": snapActive}).Error
	}); err != nil {
		t.Fatal(err)
	}
	art, err := m.GetArtifact(ctx, artActive)
	if err != nil || art.RegistryVersion != "new-reg" {
		t.Fatalf("registry_version 未刷新: %+v err=%v", art, err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		orphans, _, gerr := m.PurgePresentationGarbageTx(ctx, tx, projectID, now, nil, false)
		if gerr != nil {
			return gerr
		}
		if len(orphans) != 1 || orphans[0].ID != artOrphan {
			t.Fatalf("GC 应只回收孤立产物 %s，实际 %+v", artOrphan, orphans)
		}
		return nil
	}); err != nil {
		t.Fatalf("GC 执行失败 (BUG-097): %v", err)
	}

	// BUG-307: archive 角色与软删实例不进入 ListActiveURLPaths / ListPublicEntityPaths
	snapArch := "aaaa6666-6666-4666-8666-666666666663"
	artArch := "aaaa7777-7777-4777-8777-777777777773"
	if err := m.CreateInstance(ctx, &presentationmodel.InstanceEntity{
		ID: instArch, ProjectID: projectID, SiteID: siteA, EntityType: "product", EntityID: entID,
		InstanceRole: presentationmodel.InstanceRoleArchive, URLPath: "/archive/p", TemplateID: tplID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		if err := m.CreateSnapshotTx(tx, &presentationmodel.SnapshotEntity{ID: snapArch, PresentationInstanceID: instArch, SourceTemplateVersionID: tplVerID, SourceEntityRevisionID: entID, Document: json.RawMessage(`{}`), CreatedAt: now}); err != nil {
			return err
		}
		if err := m.CreateArtifactTx(tx, &presentationmodel.ArtifactEntity{ID: artArch, PresentationInstanceID: instArch, SnapshotID: snapArch, Version: 1, Lang: "zh-CN", ArtifactHash: "h-arch", RegistryVersion: "new-reg", Manifest: json.RawMessage(`{}`), PayloadState: "available", CreatedBy: projectID, CreatedAt: now}); err != nil {
			return err
		}
		return tx.Model(&presentationmodel.InstanceEntity{}).Where("id = ?", instArch).Updates(map[string]any{"active_artifact_id": artArch, "current_snapshot_id": snapArch}).Error
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.MarkPublishedLang(ctx, presentationmodel.PublicationRecord{PresentationID: inst2, Lang: "zh-CN", ActivePath: "/p/detail", ArtifactID: artActive, ArtifactHash: "h-active", PublishedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := m.MarkPublishedLang(ctx, presentationmodel.PublicationRecord{PresentationID: instArch, Lang: "zh-CN", ActivePath: "/p/archive", ArtifactID: artArch, ArtifactHash: "h-arch", PublishedAt: now}); err != nil {
		t.Fatal(err)
	}
	pubPaths, err := m.ListPublicEntityPaths(ctx, projectID, "", "product", "zh-CN")
	if err != nil || pubPaths[entID] != "/p/detail" {
		t.Fatalf("ListPublicEntityPaths 应仅返回 detail 实例路径: got=%v err=%v", pubPaths, err)
	}
	locPaths, err := m.ListActiveURLPaths(ctx, projectID, "product", "zh-CN", []string{entID})
	if err != nil || locPaths[entID] != "/p/detail" {
		t.Fatalf("ListActiveURLPaths 应仅返回 detail 实例路径: got=%v err=%v", locPaths, err)
	}
}
