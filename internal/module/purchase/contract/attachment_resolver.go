package purchasecontract

import "context"

// AttachmentBrief 是凭证摘要：只给渲染需要的字段。
type AttachmentBrief struct {
	ID       int64
	FileName string
	FileSize int64
	MimeType string
	URL      string
}

// AttachmentResolver 校验证书附件存在性（实现归媒体模块的 inventory 适配）。
type AttachmentResolver interface {
	ResolveAttachment(ctx context.Context, projectID string, id int64) (*AttachmentBrief, error)
}
