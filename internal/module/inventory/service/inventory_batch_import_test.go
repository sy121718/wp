package inventoryservice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/storage/upload"
)

type stubMediaReader struct {
	mediacontract.MediaService
	resp *mediadto.AttachmentResp
}

func (s *stubMediaReader) Detail(_ context.Context, _ *mediadto.DetailReq) (*mediadto.AttachmentResp, error) {
	return s.resp, nil
}

func TestReadMediaSheet_LocalStorageAndSSRFProtection(t *testing.T) {
	t.Run("本地 storage 附件直读磁盘不发 HTTP 请求", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := upload.Init(upload.Config{
			DefaultProvider: "local",
			LocalDir:        tmpDir,
			BaseURL:         "https://media.example.test",
		}); err != nil {
			t.Fatalf("upload.Init 失败: %v", err)
		}
		t.Cleanup(func() { _ = upload.Close() })

		csvBody := []byte("sku,delta\nSKU-1,5\n")
		if err := os.WriteFile(filepath.Join(tmpDir, "sheet.csv"), csvBody, 0o600); err != nil {
			t.Fatalf("写入本地测试文件失败: %v", err)
		}

		svc := &Service{
			media: &stubMediaReader{
				resp: &mediadto.AttachmentResp{
					ID:          1,
					FileName:    "sheet.csv",
					StorageType: "local",
					URL:         "/storage/sheet.csv",
				},
			},
		}
		name, got, err := svc.readMediaSheet(context.Background(), "p1", 1)
		if err != nil {
			t.Fatalf("本地附件读取失败: %v", err)
		}
		if name != "sheet.csv" || string(got) != string(csvBody) {
			t.Fatalf("读取结果不匹配: name=%q body=%q", name, string(got))
		}
	})

	t.Run("远端回环/私网 URL 被 NewSafeTransport 拦截（SSRF）", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			_, _ = w.Write([]byte("sku,delta\n"))
		}))
		defer srv.Close()

		svc := &Service{
			media: &stubMediaReader{
				resp: &mediadto.AttachmentResp{
					ID:          2,
					FileName:    "ssrf.csv",
					StorageType: "qiniu",
					URL:         srv.URL + "/ssrf.csv",
				},
			},
		}
		if _, _, err := svc.readMediaSheet(context.Background(), "p1", 2); err == nil {
			t.Fatal("指向 127.0.0.1 的 URL 应被安全传输层拦截")
		}
		if hits.Load() != 0 {
			t.Fatalf("被拦截的 SSRF 请求不应触达内网服务，hits=%d", hits.Load())
		}
	})

	t.Run("302 重定向不跟随且被拒绝", func(t *testing.T) {
		var targetHits atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			targetHits.Add(1)
			_, _ = w.Write([]byte("secret"))
		}))
		defer target.Close()

		svc := &Service{
			media: &stubMediaReader{
				resp: &mediadto.AttachmentResp{
					ID:          3,
					FileName:    "redir.csv",
					StorageType: "external",
					URL:         target.URL,
				},
			},
		}
		if _, _, err := svc.readMediaSheet(context.Background(), "p1", 3); err == nil {
			t.Fatal("回环/重定向目标应被拒绝")
		}
		if targetHits.Load() != 0 {
			t.Fatalf("目标不应收到请求，targetHits=%d", targetHits.Load())
		}
	})
}
