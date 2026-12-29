package mediaservice

import (
	"testing"

	mediamodel "go_wp/internal/module/media/model"
)

func TestSmallerWebPRequiresSameOpaqueSource(t *testing.T) {
	width, height := 640, 480
	jpegMIME, webpMIME := "image/jpeg", "image/webp"
	j := mediamodel.MediaVariantEntity{AttachmentID: 1, FilePath: "image_small.jpg", Width: &width, Height: &height, FileSize: 1200, MimeType: &jpegMIME}
	w := mediamodel.MediaVariantEntity{AttachmentID: 1, FilePath: "image.webp", Width: &width, Height: &height, FileSize: 800, MimeType: &webpMIME}
	for _, mime := range []string{"image/jpeg", "image/png", "image/webp", "image/avif", ""} {
		source := mediamodel.AttachmentEntity{ID: 1, MimeType: &mime}
		if got := smallerWebP(&source, &j, &w); got != (mime == "image/jpeg") {
			t.Errorf("原图 MIME %q 时 WebP 资格异常 %t", mime, got)
		}
	}
	source := mediamodel.AttachmentEntity{ID: 1, MimeType: &jpegMIME}
	w.AttachmentID = 2
	if smallerWebP(&source, &j, &w) {
		t.Fatal("不同附件的变体不应配对")
	}
	j.AttachmentID = 2
	if smallerWebP(&source, &j, &w) {
		t.Fatal("不能复用其他附件的配对结果")
	}
}
