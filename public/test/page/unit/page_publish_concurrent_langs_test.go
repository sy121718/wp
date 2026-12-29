package unit

import (
	"context"
	"fmt"
	"sync"
	"testing"

	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"

	pagedto "go_wp/internal/module/page/dto"
)

const concurrentLangDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"并发双语"}}]}`

// TestConcurrentPublishDifferentLangsNoCrossTalk 验收 W1-04 ②：
// 同一 pageID 并发开启 zh-CN 与 en-US 双语种构建发布，-race 下零串扰、零假冲突。
func TestConcurrentPublishDifferentLangsNoCrossTalk(t *testing.T) {
	db, svc, _, projectID := newPageService(t)
	ctx := context.Background()
	if err := db.Exec(
		"INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time) VALUES (?, 'zh-CN', 0, true, true, now(), now()), (?, 'en-US', 1, false, true, now(), now()) ON CONFLICT (project_id,lang) DO NOTHING",
		projectID, projectID,
	).Error; err != nil {
		t.Fatalf("写入语言清单失败: %v", err)
	}
	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultSiteIDOf(t, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(concurrentLangDoc),
	})
	if err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}

	langs := []string{"zh-CN", "en-US"}
	errs := make([]error, len(langs))
	var wg sync.WaitGroup
	for i, lang := range langs {
		wg.Add(1)
		go func(i int, lang string) {
			defer wg.Done()
			if _, e := svc.Build(ctx, &pagedto.BuildReq{ID: page.ID, Lang: lang}); e != nil {
				errs[i] = fmt.Errorf("build %s: %w", lang, e)
				return
			}
			if _, e := svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID, Lang: lang}); e != nil {
				errs[i] = fmt.Errorf("publish %s: %w", lang, e)
			}
		}(i, lang)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			t.Fatalf("并发双语种发布不应报错（零假冲突）: %v", e)
		}
	}

	type pubRow struct {
		Lang         string
		ActivePath   string
		ArtifactHash string
	}
	var rows []pubRow
	if err := db.Raw("SELECT lang, active_path, artifact_hash FROM page_publications WHERE slot = 'live' AND page_id = ? ORDER BY lang", page.ID).Scan(&rows).Error; err != nil {
		t.Fatalf("读取语言账本失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("应有双语种发布记录，实际 %+v", rows)
	}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	fs := &publish.LocalPublicationStore{ActiveRoot: activeDir(t, defaultSiteIDOf(t, projectID))}
	hashes := map[string]bool{}
	for _, r := range rows {
		hashes[r.ArtifactHash] = true
		art, _, aerr := fs.ActiveArtifact(store, r.ActivePath)
		if aerr != nil || art == nil {
			t.Fatalf("%s 读取激活产物失败: %v", r.Lang, aerr)
		}
		if art.Hash != r.ArtifactHash || art.Manifest.Lang != r.Lang || art.CanonicalPath != r.ActivePath {
			t.Fatalf("%s 产物串扰：hash=%s lang=%s path=%s，账本=%+v", r.Lang, art.Hash, art.Manifest.Lang, art.CanonicalPath, r)
		}
	}
	if len(hashes) != 2 || rows[0].ActivePath == rows[1].ActivePath {
		t.Fatalf("双语种应各有独立产物与路径: %+v", rows)
	}
}
