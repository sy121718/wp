// Package batchsheet 把媒体库里的表格附件读成字节，供库存批量导入解析。
//
// 为什么走媒体库而不是另开一个上传端点：媒体（含 .xlsx / .csv 这类文件）的入库、
// 校验、去重与审计只有一处实现；再开一个自带 file input 的上传通道就绕过了它。
// 这里只读「已入库附件的下载内容」，不接收任何文件输入。
package batchsheet

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
)

// maxSheetBytes 与库存服务的导入体积上限一致（10MB）。
const maxSheetBytes = 10 << 20

type Resolver struct {
	svc  mediacontract.MediaService
	http *http.Client
}

func New(svc mediacontract.MediaService) *Resolver {
	return &Resolver{svc: svc, http: &http.Client{Timeout: 20 * time.Second}}
}

// ReadSheet 按附件 id 取回表格内容与原始文件名。
func (r *Resolver) ReadSheet(ctx context.Context, projectID string, attachmentID int64) (fileName string, content []byte, err error) {
	if r == nil || r.svc == nil || attachmentID <= 0 {
		return "", nil, errors.New("sheet attachment not found")
	}
	att, derr := r.svc.Detail(ctx, &mediadto.DetailReq{ProjectID: projectID, ID: uint64(attachmentID)})
	if derr != nil || att == nil || att.ID == 0 {
		return "", nil, errors.New("sheet attachment not found")
	}
	url := strings.TrimSpace(att.URL)
	if url == "" {
		return "", nil, errors.New("sheet attachment has no url")
	}
	req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if rerr != nil {
		return "", nil, rerr
	}
	resp, herr := r.http.Do(req)
	if herr != nil {
		return "", nil, herr
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", nil, errors.New("sheet attachment unreadable")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSheetBytes+1))
	if err != nil {
		return "", nil, errors.New("sheet attachment unreadable")
	}
	if len(body) > maxSheetBytes {
		return "", nil, errors.New("sheet attachment too large")
	}
	return att.FileName, body, nil
}
