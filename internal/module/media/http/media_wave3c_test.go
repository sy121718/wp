package mediahttp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mediadto "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type statusContractMediaStub struct {
	listErr    error
	replaceErr error
}

func (s *statusContractMediaStub) List(context.Context, *mediadto.ListReq) (*mediadto.ListResp, error) {
	return nil, s.listErr
}

func (s *statusContractMediaStub) Replace(context.Context, uint64, *multipart.FileHeader) (*mediadto.AttachmentResp, error) {
	return nil, s.replaceErr
}

func (s *statusContractMediaStub) Upload(context.Context, *multipart.FileHeader, *uint64) (*mediadto.AttachmentResp, error) {
	return &mediadto.AttachmentResp{ID: 1}, nil
}

// BUG-283：Handle.List 与 Handle.Replace 必须保留错误声明状态码，不再硬编码覆盖。
func TestMediaListAndReplacePreserveDeclaredStatus(t *testing.T) {
	listCases := []struct {
		name string
		err  error
		want int
	}{
		{"invalid cursor 400", mediaenums.Err(mediaenums.ErrMediaCursorInvalid), http.StatusBadRequest},
		{"db error 500", errors.New("db down"), http.StatusInternalServerError},
	}
	for _, tc := range listCases {
		t.Run("list/"+tc.name, func(t *testing.T) {
			r := web.New(nil)
			view.InstallOnRouter(r)
			r.Scene("media").JSON().GET("/api/media/list", (&Handle{attachments: attachmentActions{List: (&statusContractMediaStub{listErr: tc.err}).List}}).List)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/media/list?cursor=bad", nil))
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}

	replaceCases := []struct {
		name string
		err  error
		want int
	}{
		{"not found 404", mediaenums.Err(mediaenums.ErrAttachmentNotFound), http.StatusNotFound},
		{"md5 dup 409", mediaenums.Err(mediaenums.ErrReplaceMD5Duplicated), http.StatusConflict},
		{"ext diff 400", mediaenums.Err(mediaenums.ErrReplaceExtMismatch), http.StatusBadRequest},
		{"io error 500", mediaenums.Err(mediaenums.ErrReplaceFailed), http.StatusInternalServerError},
	}
	for _, tc := range replaceCases {
		t.Run("replace/"+tc.name, func(t *testing.T) {
			var body bytes.Buffer
			w := multipart.NewWriter(&body)
			_ = w.WriteField("id", "42")
			part, _ := w.CreateFormFile("file", "a.png")
			_, _ = io.WriteString(part, "pngdata")
			_ = w.Close()

			r := web.New(nil)
			view.InstallOnRouter(r)
			r.Scene("media").JSON().POST("/api/media/replace", (&Handle{attachments: attachmentActions{Replace: (&statusContractMediaStub{replaceErr: tc.err}).Replace}}).Replace).OnSuccess(mediaenums.MsgSuccess)
			req := httptest.NewRequest(http.MethodPost, "/api/media/replace", &body)
			req.Header.Set("Content-Type", w.FormDataContentType())
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

// BUG-288：Upload / Replace 请求体超过 MaxBytesReader 上限时必须返回 413 而非 400。
func TestMediaUploadAndReplaceReturn413OnMaxBytesError(t *testing.T) {
	for _, path := range []string{"/api/media/upload", "/api/media/replace"} {
		t.Run(path, func(t *testing.T) {
			var body bytes.Buffer
			w := multipart.NewWriter(&body)
			_ = w.WriteField("id", "1")
			part, _ := w.CreateFormFile("file", "big.png")
			_, _ = io.WriteString(part, strings.Repeat("x", 2048))
			_ = w.Close()

			svc := &statusContractMediaStub{}
			h := &Handle{attachments: attachmentActions{Upload: svc.Upload, Replace: svc.Replace}}
			r := web.New(nil)
			view.InstallOnRouter(r)
			r.Use(func(c *web.Ctx) {
				c.Request().Body = http.MaxBytesReader(c.Writer(), c.Request().Body, 256)
				c.Next()
			})
			if path == "/api/media/upload" {
				r.Scene("media").JSON().POST(path, h.Upload).OnSuccess(mediaenums.MsgSuccess)
			} else {
				r.Scene("media").JSON().POST(path, h.Replace).OnSuccess(mediaenums.MsgSuccess)
			}
			req := httptest.NewRequest(http.MethodPost, path, &body)
			req.Header.Set("Content-Type", w.FormDataContentType())
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("%s 超限应返回 413，实际 %d body=%s", path, rec.Code, rec.Body.String())
			}
		})
	}
}

// 非法替换请求必须在调用存储服务之前拒绝，查询参数不能替代 multipart 正文。
func TestMediaReplaceInvalidMultipart(t *testing.T) {
	for _, tc := range []struct {
		id       string
		withFile bool
	}{{"", true}, {"0", true}, {"abc", true}, {"42", false}} {
		t.Run("id="+tc.id, func(t *testing.T) {
			var body bytes.Buffer
			w := multipart.NewWriter(&body)
			if tc.id != "" {
				if err := w.WriteField("id", tc.id); err != nil {
					t.Fatal(err)
				}
			}
			if tc.withFile {
				part, err := w.CreateFormFile("file", "replace.png")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := io.WriteString(part, "png"); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			r := web.New(nil)
			view.InstallOnRouter(r)
			r.Scene("media").JSON().POST("/replace", (&Handle{attachments: attachmentActions{Replace: (&statusContractMediaStub{}).Replace}}).Replace).OnSuccess(mediaenums.MsgSuccess)
			req := httptest.NewRequest(http.MethodPost, "/replace?id=42", &body)
			req.Header.Set("Content-Type", w.FormDataContentType())
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			var receipt uploadReceipt
			if err := jsonx.Unmarshal(rec.Body.Bytes(), &receipt); err != nil || rec.Code != http.StatusBadRequest || receipt.Code != rec.Code || receipt.Data != nil {
				t.Fatalf("错误替换回执 status=%d body=%s err=%v", rec.Code, rec.Body.String(), err)
			}
		})
	}
}
