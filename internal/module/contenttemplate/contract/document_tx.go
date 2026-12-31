package contenttemplatecontract

import (
	"context"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
)

type LockedDraft struct {
	ID       string
	Version  int64
	Document json.RawMessage
}

type DraftDocumentWriterTx interface {
	LockDraftTx(context.Context, *gorm.DB, string, string) (*LockedDraft, error)
	// LockDraftsTx 按升序 id 批量加行锁读取模板草稿。
	LockDraftsTx(context.Context, *gorm.DB, string, []string) (map[string]*LockedDraft, error)
	SaveDraftDocumentTx(context.Context, *gorm.DB, string, string, int64, json.RawMessage) error
}

// DesignDrafts 提供工程内可单独接管的共享模板草稿。
type DesignDrafts interface {
	DraftDocumentWriterTx
	List(context.Context, *ListReq) ([]*TemplateResp, error)
}
