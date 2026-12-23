package routers

import (
	"context"

	"gorm.io/gorm"

	artifactservice "go_wp/internal/module/artifact/service"
)

// PresentationExternalContentRefsTx 在删除事务内复核展示产物 manifest->'files' 引用（BUG-267）。
func PresentationExternalContentRefsTx(db *gorm.DB) artifactservice.ExternalContentRefsTx {
	if db == nil {
		return nil
	}
	return func(ctx context.Context, tx *gorm.DB, hashes []string) ([]string, error) {
		if len(hashes) == 0 {
			return nil, nil
		}
		handle := tx
		if handle == nil {
			handle = db
		}
		var referenced []string
		err := handle.WithContext(ctx).Raw(`
			SELECT DISTINCT kv.value
			FROM public.presentation_artifacts pa
			CROSS JOIN LATERAL jsonb_each_text(pa.manifest -> 'files') AS kv(k, value)
			WHERE pa.payload_state <> 'deleted'
			  AND jsonb_typeof(pa.manifest -> 'files') = 'object'
			  AND kv.value IN ?
		`, hashes).Scan(&referenced).Error
		if err != nil {
			return nil, err
		}
		return referenced, nil
	}
}

// PresentationExternalContentRefs 查询所有尚未标记删除的 presentation_artifacts 仍在
// manifest->'files' 中引用的内容对象哈希，防止内容对象 GC 误删展示产物正在使用的共享文件。
func PresentationExternalContentRefs(db *gorm.DB) artifactservice.ExternalContentRefs {
	if db == nil {
		return nil
	}
	fn := PresentationExternalContentRefsTx(db)
	return func(ctx context.Context, hashes []string) ([]string, error) {
		return fn(ctx, db, hashes)
	}
}
