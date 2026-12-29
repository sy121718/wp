package unit

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pipeline "go_wp/internal/builder/publish"
	mediamodel "go_wp/internal/module/media/model"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/storage/upload"
)

func TestPublishedImageWebPFromMediaProbe(t *testing.T) {
	db, svc := newMediaUnitService(t)
	root := initVariantUploadForTest(t)
	// small 和 medium 都会保留 640px 原宽，正文只应有一份该宽度的 JPEG。
	var src bytes.Buffer
	if err := jpeg.Encode(&src, image.NewGray(image.Rect(0, 0, 640, 480)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "photo.jpg"), src.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	mime := "image/jpeg"
	att := mediamodel.AttachmentEntity{
		FileName: "photo.jpg", FilePath: "photo.jpg", FileSize: int64(src.Len()),
		FileType: "image", MimeType: &mime, StorageType: "local", Status: mediamodel.AttachmentStatusEnabled,
	}
	if err := db.Create(&att).Error; err != nil {
		t.Fatal(err)
	}
	id := att.ID
	if _, err := svc.GenerateVariants(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	records := variantMap(listVariants(t, db, id))
	webp, small := records[mediamodel.VariantTypeWebp], records[mediamodel.VariantTypeSmall]
	if webp.FileSize <= 0 || webp.FileSize >= small.FileSize {
		t.Fatalf("测试图未生成更小的 WebP，JPEG %d 字节，WebP %d 字节", small.FileSize, webp.FileSize)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	opts, err := pipeline.SiteCompileOptions(pipeline.SiteCompilePorts{MediaProbe: svc.ProbeImageVariants}, pipeline.SiteCompileParams{Ctx: t.Context()})
	if err != nil {
		t.Fatal(err)
	}
	opts = append(opts, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish))
	page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"i1","type":"core.image","props":{"src":"/storage/photo.jpg","alt":"风景","loading":"on"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	compile := func() string {
		result, err := builder.Compile(page, opts...)
		if err != nil {
			t.Fatal(err)
		}
		return result.HTML
	}
	html := compile()
	wantJPEG := upload.StorageURL(records[mediamodel.VariantTypeThumb].FilePath) + " 320w, " + upload.StorageURL(small.FilePath) + " 640w"
	for _, part := range []string{
		`<picture class="sky-pic"><source type="image/webp" media="(min-width: 640px) and (min-resolution: 1dppx)" srcset="` + upload.StorageURL(webp.FilePath) + `">`,
		`<img src="` + upload.StorageURL("photo.jpg") + `" width="640" height="480" srcset="` + wantJPEG + `" sizes="100vw"`,
		`loading="lazy"`, `alt="风景"></picture>`,
	} {
		if !strings.Contains(html, part) {
			t.Fatalf("缺少 %q，实际输出 %s", part, html)
		}
	}
	if html != compile() {
		t.Fatal("相同附件快照重复编译不一致")
	}
	for _, source := range []any{"image/png", "image/webp", nil} {
		if err := db.Model(&att).Update("mime_type", source).Error; err != nil {
			t.Fatal(err)
		}
		if fallback := compile(); strings.Contains(fallback, "<picture") || !strings.Contains(fallback, wantJPEG) {
			t.Fatalf("原图 MIME 为 %v 时应保留 JPEG 候选 %s", source, fallback)
		}
	}
	if err := db.Model(&att).Update("mime_type", "image/jpeg").Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		record mediamodel.MediaVariantEntity
		column string
		value  any
	}{
		{webp, "file_size", small.FileSize},
		{webp, "file_size", small.FileSize + 1},
		{webp, "file_size", 0},
		{small, "file_size", 0},
		{webp, "status", mediamodel.VariantStatusFailed},
		{webp, "mime_type", "image/jpeg"},
		{webp, "width", 320},
		{webp, "height", 481},
		{webp, "height", nil},
		{small, "height", nil},
		{webp, "file_path", "../unsafe.webp"},
	} {
		updated := mediamodel.MediaVariantEntity{ID: tc.record.ID}
		if err := db.Model(&updated).Update(tc.column, tc.value).Error; err != nil {
			t.Fatal(err)
		}
		fallback := compile()
		if strings.Contains(fallback, "webp") || strings.Contains(fallback, "<picture") || !strings.Contains(fallback, wantJPEG) {
			t.Fatalf("%s 的 %s 为 %v 时未保留 JPEG 候选 %s", tc.record.VariantType, tc.column, tc.value, fallback)
		}
		if err := db.Model(&updated).Select(tc.column).Updates(tc.record).Error; err != nil {
			t.Fatal(err)
		}
		if restored := compile(); restored != html {
			t.Fatalf("还原 %s 的 %s 后未重新选入 WebP %s", tc.record.VariantType, tc.column, restored)
		}
	}
}
