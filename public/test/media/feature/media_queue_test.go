package feature

import (
	"bytes"
	"context"
	mediaenums "go_wp/internal/module/media/enums"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	mediadto "go_wp/internal/module/media/dto"
	mediahttp "go_wp/internal/module/media/inbound/http"
	mediamodel "go_wp/internal/module/media/model"
	"go_wp/pkg/casbin"
	"go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type mediaQueueCSRF struct{}

func (mediaQueueCSRF) Get(*web.Ctx) string         { return "media-queue-csrf" }
func (mediaQueueCSRF) Save(*web.Ctx, string) error { return nil }

// 独立 PostgreSQL 与临时文件目录，身份由夹具提供，权限和 CSRF 走实际中间件。
func TestMediaQueueUploadAndRevocation(t *testing.T) {
	db, svc := newMediaService(t)
	dir := t.TempDir()
	if err := upload.Init(upload.Config{DefaultProvider: "local", LocalDir: dir, BaseURL: "https://media.example.test/storage"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upload.Close() })
	cat, err := svc.CreateCategory(context.Background(), &mediadto.CategoryCreateReq{CategoryName: "队列分类"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	if _, err = e.AddRoleForUser("101", "uploader"); err != nil {
		t.Fatal(err)
	}
	if _, err = e.AddNamedGroupingPolicy("g2", "uploader", "active"); err != nil {
		t.Fatal(err)
	}
	const path = mediahttp.UploadPath
	if _, err = e.AddPolicy("uploader", path, "POST", "media.upload"); err != nil {
		t.Fatal(err)
	}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { c.Set("user_id", int64(101)); c.Next() })
	r.Use(mw.CSRFMiddleware(mediaQueueCSRF{}), mw.CasbinMiddleware())
	r.Scene("media").JSON().POST(path, mw.AllowUploadBody, mediahttp.NewHandle(svc).Upload).OnSuccess(mediaenums.MsgSuccess)
	send := func(name, token string, width int, want int) []byte {
		t.Helper()
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		part, err := w.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(makeStoragePNG(t, dir, name, width, 32)); err != nil {
			t.Fatal(err)
		}
		if err = w.WriteField("category_id", strconv.FormatUint(cat.ID, 10)); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, &b)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("X-CSRF-Token", token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s HTTP %d 期望 %d：%s", name, rec.Code, want, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	send("no-csrf.png", "", 31, 403)
	body := send("allowed.png", "media-queue-csrf", 32, 200)
	var receipt struct {
		Code int                     `json:"code"`
		Data mediadto.AttachmentResp `json:"data"`
	}
	if err = jsonx.Unmarshal(body, &receipt); err != nil || receipt.Code != 200 || receipt.Data.ID == 0 {
		t.Fatalf("上传回执异常 %s", body)
	}
	if removed, err := e.RemovePolicy("uploader", path, "POST", "media.upload"); err != nil || !removed {
		t.Fatalf("撤权失败 %v", err)
	}
	send("denied.png", "media-queue-csrf", 33, 403)
	var rows []mediamodel.AttachmentEntity
	if err = db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != receipt.Data.ID || rows[0].CategoryID == nil || *rows[0].CategoryID != cat.ID || rows[0].FileName != "allowed.png" {
		t.Fatalf("授权写入或拒绝后读回异常 %+v", rows)
	}
}
