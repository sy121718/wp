package mediahttp

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// uploadReceiptMedia 是最小上传桩：成功给出带 id 的附件，失败原样透出错误。
type uploadReceiptMedia struct {
	mediacontract.MediaService
	resp *mediadto.AttachmentResp
	err  error
}

func (s *uploadReceiptMedia) Upload(_ context.Context, _ *multipart.FileHeader, _ *uint64) (*mediadto.AttachmentResp, error) {
	return s.resp, s.err
}

// uploadReceipt 只取前端判定成功所需的三件事：HTTP 状态、JSON code 与 data.id。
type uploadReceipt struct {
	Code int `json:"code"`
	Data *struct {
		ID string `json:"id"`
	} `json:"data"`
}

func postUploadReceipt(t *testing.T, svc mediacontract.MediaService, withFile bool) (*httptest.ResponseRecorder, uploadReceipt) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if withFile {
		part, err := writer.CreateFormFile("file", "receipt.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, "上传成功契约"); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Scene("media").JSON().POST("/api/media/upload", NewHandle(svc).Upload).OnSuccess(mediaenums.MsgSuccess)
	req := httptest.NewRequest(http.MethodPost, "/api/media/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var receipt uploadReceipt
	if err := jsonx.Unmarshal(rec.Body.Bytes(), &receipt); err != nil {
		t.Fatalf("上传响应不是合法 JSON：%v body=%s", err, rec.Body.String())
	}
	return rec, receipt
}

// TestMediaUploadSuccessReceipt 钉住前端 media-admin.js 的成功契约：
// HTTP 200 + JSON code=200 + data.id 非空，三者缺一都不算上传成功。
func TestMediaUploadSuccessReceipt(t *testing.T) {
	svc := &uploadReceiptMedia{resp: &mediadto.AttachmentResp{ID: 9007199254740993, FileName: "receipt.png", URL: "/media/receipt.png"}}
	rec, receipt := postUploadReceipt(t, svc, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("成功上传必须返回 HTTP 200：status=%d body=%s", rec.Code, rec.Body.String())
	}
	if receipt.Code != http.StatusOK {
		t.Fatalf("成功上传必须返回 code=200：code=%d body=%s", receipt.Code, rec.Body.String())
	}
	if receipt.Data == nil || receipt.Data.ID == "" {
		t.Fatalf("成功上传承载必须带非空 data.id：body=%s", rec.Body.String())
	}
	if receipt.Data.ID != "9007199254740993" {
		t.Fatalf("data.id 必须回传服务层附件 id：got=%s", receipt.Data.ID)
	}
}

// TestMediaUploadFailureReceipt 钉住失败路径：既不回 HTTP 200，也不回成功 code，
// 更不得携带 data.id —— 前端据此显示「上传失败」而不是「上传完成」。
func TestMediaUploadFailureReceipt(t *testing.T) {
	for _, tc := range []struct {
		name     string
		svc      mediacontract.MediaService
		withFile bool
		status   int
	}{
		{
			name:     "bodyLimit",
			svc:      &uploadReceiptMedia{err: facing.WithStatus(facing.NewMessage("uploadLimit", "上传超过限制"), http.StatusRequestEntityTooLarge)},
			withFile: true,
			status:   http.StatusRequestEntityTooLarge,
		},
		{
			name:     "storageFailed",
			svc:      &uploadReceiptMedia{err: mediaenums.Err(mediaenums.ErrUploadFailed)},
			withFile: true,
			status:   http.StatusInternalServerError,
		},
		{
			name:     "missingFile",
			svc:      &uploadReceiptMedia{},
			withFile: false,
			status:   http.StatusBadRequest,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, receipt := postUploadReceipt(t, tc.svc, tc.withFile)
			if rec.Code != tc.status {
				t.Fatalf("失败状态码失真：want=%d got=%d body=%s", tc.status, rec.Code, rec.Body.String())
			}
			if rec.Code == http.StatusOK || receipt.Code == http.StatusOK {
				t.Fatalf("失败路径不得返回成功状态：status=%d code=%d body=%s", rec.Code, receipt.Code, rec.Body.String())
			}
			if receipt.Code != rec.Code {
				t.Fatalf("JSON code 必须与真实状态码一致：status=%d code=%d", rec.Code, receipt.Code)
			}
			if receipt.Data != nil && receipt.Data.ID != "" {
				t.Fatalf("失败响应不得带 data.id：body=%s", rec.Body.String())
			}
		})
	}
}
