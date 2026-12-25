package unit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"

	artifactservice "go_wp/internal/module/artifact/service"
)

func TestContentObjectGCSurfacesSilentDeleteFailure(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	rec := mustRecord(t, svc, validReq())
	ageContentObjects(t, svc, gcAgeDays)
	setArtifactState(t, svc, rec.ID, "deleted", gcAgeDays)

	db := svc.Model().DB(ctx)
	var hashes []string
	if err := db.Raw("SELECT content_hash FROM content_objects ORDER BY content_hash").Scan(&hashes).Error; err != nil {
		t.Fatalf("读取内容对象失败: %v", err)
	}
	if len(hashes) < 2 {
		t.Fatalf("本用例需要至少 2 个内容对象，实得 %d", len(hashes))
	}

	blocked := hashes[0]

	if err := db.Exec(`CREATE OR REPLACE FUNCTION t_block_content_object_delete() RETURNS trigger AS $$
BEGIN
	IF OLD.content_hash = '` + blocked + `' THEN
		RETURN NULL;
	END IF;
	RETURN OLD;
END $$ LANGUAGE plpgsql`).Error; err != nil {
		t.Fatalf("建触发器函数失败: %v", err)
	}
	if err := db.Exec(`CREATE TRIGGER trg_block_content_object_delete BEFORE DELETE ON content_objects
		FOR EACH ROW EXECUTE FUNCTION t_block_content_object_delete()`).Error; err != nil {
		t.Fatalf("建触发器失败: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("DROP TRIGGER IF EXISTS trg_block_content_object_delete ON content_objects").Error
		_ = db.Exec("DROP FUNCTION IF EXISTS t_block_content_object_delete()").Error
	})
	svc.Link(artifactservice.ArtifactLinkDeps{ExternalContent: func(context.Context, []string) ([]string, error) {
		return nil, nil
	}})

	res, err := svc.GarbageCollectContentObjects(ctx, gcReq(false))
	if err != nil {
		t.Fatalf("回收失败: %v", err)
	}

	if !contentObjectExists(t, svc, blocked) {
		t.Fatalf("前提不成立：被触发器拦下的行不该消失（触发器没生效？）")
	}
	if res.Deleted != int64(len(hashes)-1) {
		t.Errorf("其余内容对象应被删掉: deleted=%d，期望 %d", res.Deleted, len(hashes)-1)
	}
	if res.Failed != 1 {
		t.Fatalf("被静默吞掉的那条必须计入失败，否则异常永远看不见: failed=%d", res.Failed)
	}
	if res.FailedRate <= 0 {
		t.Errorf("失败率必须非零，外部才可能告警: failedRate=%v", res.FailedRate)
	}

	action := ""
	for _, it := range res.Items {
		if it.ContentHash == blocked {
			action = it.Action
		}
	}
	if action != "delete_failed" {
		t.Errorf("被吞掉的那条应报 delete_failed（删除未生效），实得 %q", action)
	}
}

func TestContentObjectGCRecheckFailureCountsAsFailed(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	rec := mustRecord(t, svc, validReq())
	ageContentObjects(t, svc, gcAgeDays)
	setArtifactState(t, svc, rec.ID, "deleted", gcAgeDays)

	db := svc.Model().DB(ctx)
	var hashes []string
	if err := db.Raw("SELECT content_hash FROM content_objects ORDER BY content_hash").Scan(&hashes).Error; err != nil {
		t.Fatalf("读取内容对象失败: %v", err)
	}
	blocked := hashes[0]
	if err := db.Exec(`CREATE OR REPLACE FUNCTION t_block_recheck_delete() RETURNS trigger AS $$
BEGIN
	IF OLD.content_hash = '` + blocked + `' THEN
		RETURN NULL;
	END IF;
	RETURN OLD;
END $$ LANGUAGE plpgsql`).Error; err != nil {
		t.Fatalf("建触发器函数失败: %v", err)
	}
	if err := db.Exec(`CREATE TRIGGER trg_block_recheck_delete BEFORE DELETE ON content_objects
		FOR EACH ROW EXECUTE FUNCTION t_block_recheck_delete()`).Error; err != nil {
		t.Fatalf("建触发器失败: %v", err)
	}
	cb := "test:fail_recheck_query"
	if err := db.Callback().Query().Before("gorm:query").Register(cb, func(tx *gorm.DB) {
		if tx.Statement.Table == "content_objects" && len(tx.Statement.Selects) == 1 && tx.Statement.Selects[0] == "content_objects.content_hash" {
			tx.AddError(errors.New("injected recheck failure"))
		}
	}); err != nil {
		t.Fatalf("注册查询故障回调失败: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Callback().Query().Remove(cb)
		_ = db.Exec("DROP TRIGGER IF EXISTS trg_block_recheck_delete ON content_objects").Error
		_ = db.Exec("DROP FUNCTION IF EXISTS t_block_recheck_delete()").Error
	})
	svc.Link(artifactservice.ArtifactLinkDeps{ExternalContent: func(context.Context, []string) ([]string, error) {
		return nil, nil
	}})

	res, err := svc.GarbageCollectContentObjects(ctx, gcReq(false))
	if err != nil {
		t.Fatalf("GC 返回了非预期错误: %v", err)
	}
	if res.Failed != 1 || res.FailedRate <= 0 {
		t.Fatalf("复查失败时未删对象必须计入失败且失败率>0: failed=%d failedRate=%v", res.Failed, res.FailedRate)
	}
	for _, it := range res.Items {
		if it.ContentHash == blocked && it.Action != "delete_failed" {
			t.Fatalf("复查失败的对象不得误报为 %q，期望 delete_failed", it.Action)
		}
	}
}

func TestContentObjectGCRechecksExternalRefsInTx(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	rec := mustRecord(t, svc, validReq())
	ageContentObjects(t, svc, gcAgeDays)
	setArtifactState(t, svc, rec.ID, "deleted", gcAgeDays)

	var calls atomic.Int32
	svc.Link(artifactservice.ArtifactLinkDeps{
		ExternalContentTx: func(_ context.Context, tx *gorm.DB, hashes []string) ([]string, error) {
			if tx == nil {
				t.Fatal("ExternalContentTx 必须收到真实事务句柄")
			}
			// 第一次预查无外部引用；删除事务内二次复核时发现 hash-manifest 刚被外部引用。
			if calls.Add(1) >= 2 {
				for _, h := range hashes {
					if h == "hash-manifest" {
						return []string{h}, nil
					}
				}
			}
			return nil, nil
		},
	})

	res, err := svc.GarbageCollectContentObjects(ctx, gcReq(false))
	if err != nil {
		t.Fatalf("回收失败: %v", err)
	}
	if !contentObjectExists(t, svc, "hash-manifest") {
		t.Fatal("事务内二次复核命中的外部引用对象不得被删除")
	}
	if contentObjectExists(t, svc, "hash-html") {
		t.Fatal("未被外部引用的孤儿对象应正常删除")
	}
	if res.Deleted != 1 || res.SkippedExtern != 1 {
		t.Fatalf("期望 deleted=1 skippedExternal=1，实际 deleted=%d skippedExternal=%d", res.Deleted, res.SkippedExtern)
	}
}
