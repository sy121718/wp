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
	// ResolveAttachments 批量校验并取回多张凭证附件摘要，消除逐条循环解析。
	ResolveAttachments(ctx context.Context, projectID string, ids []int64) ([]*AttachmentBrief, error)
}
