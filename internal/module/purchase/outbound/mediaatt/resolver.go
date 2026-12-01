// Package mediaatt 把媒体库的实现适配成采购模块的凭证解析端口。
//
// 采购不 import 媒体模块的 service/dto —— 反向端口是正常接线：采购持接口，
// 这里由启动层注入（与 inventory 的 mediaatt 同构）。
package mediaatt

import (
	"context"
	"errors"
	"strings"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	purchasecontract "go_wp/internal/module/purchase/contract"
)

type Resolver struct {
	svc mediacontract.MediaService
}

var _ purchasecontract.AttachmentResolver = (*Resolver)(nil)

func New(svc mediacontract.MediaService) *Resolver { return &Resolver{svc: svc} }

func (r *Resolver) ResolveAttachment(ctx context.Context, projectID string, id int64) (*purchasecontract.AttachmentBrief, error) {
	if r == nil || r.svc == nil || id <= 0 {
		return nil, errors.New("attachment not found")
	}
	got, err := r.svc.Detail(ctx, &mediadto.DetailReq{ProjectID: projectID, ID: uint64(id)})
	if err != nil {
		if isBusinessNotFound(err) {
			return nil, errors.New("attachment not found")
		}
		return nil, err
	}
	if got == nil || got.ID == 0 {
		return nil, errors.New("attachment not found")
	}
	return &purchasecontract.AttachmentBrief{
		ID: int64(got.ID), FileName: got.FileName, FileSize: got.FileSize,
		MimeType: got.MimeType, URL: got.URL,
	}, nil
}

func isBusinessNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, key := range []string{"erratachmentnotfound", "errmmedianotfound", "not found"} {
		if strings.Contains(msg, key) {
			return true
		}
	}
	return false
}
