package navigationcontract

import (
	"context"
	"time"

	"gorm.io/gorm"

	navigationdto "go_wp/internal/module/navigation/dto"
)

type PageStalePort interface {
	MarkMenuStaleTx(ctx context.Context, tx *gorm.DB, projectID, kind string, at time.Time) (n int64, err error)
}

type PresentationStalePort interface {
	MarkInstanceMenuStaleTx(ctx context.Context, tx *gorm.DB, projectID, kind string, at time.Time) (n int64, err error)
}

type MenuItemStalePort interface {
	MarkNavigationStaleTx(ctx context.Context, tx *gorm.DB, projectID, navigationID string) (n int64, err error)
}

type MenuItemPresentationStalePort interface {
	MarkInstanceNavigationStaleTx(ctx context.Context, tx *gorm.DB, projectID, navigationID string, at time.Time) (n int64, err error)
}

type MenuStaleEnqueuePort interface {
	EnqueueMenuStaleTx(ctx context.Context, tx *gorm.DB, projectID, kind string) (inputVersion int64, err error)
}

type TranslationWriteResult struct {
	Written int `json:"written"`

	ChangedKinds []string `json:"changedKinds"`
}

type TranslationWriteService interface {
	WriteTranslations(ctx context.Context, req *TranslationWriteReq) (*TranslationWriteResult, error)
}

// 翻译写入的契约类型直接别名到 dto：字段真源只有一份，改 dto 自动透传。
type TranslationWriteReq = navigationdto.TranslationUpdateReq

type TranslationWriteRow = navigationdto.TranslationWriteRow
