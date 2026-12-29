package mediaservice

import (
	"testing"

	mediamodel "go_wp/internal/module/media/model"
	"go_wp/pkg/storage/upload"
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

func TestBatchPNGRequiresTransparentFullSource(t *testing.T) {
	if err := upload.Init(upload.Config{BaseURL: "https://media.example.test", DefaultProvider: "local", LocalDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := upload.Close(); err != nil {
			t.Error(err)
		}
	})
	width, height, other := 600, 600, 320
	png, webp := "image/png", "image/webp"
	att := mediamodel.AttachmentEntity{ID: 42, FilePath: "42.png", MimeType: &png, FileSize: 497534}
	full := mediamodel.MediaVariantEntity{AttachmentID: 42, VariantType: mediamodel.VariantTypeFull, Status: mediamodel.VariantStatusReady, Width: &width, Height: &height}
	variant := mediamodel.MediaVariantEntity{AttachmentID: 42, VariantType: mediamodel.VariantTypeWebp, Status: mediamodel.VariantStatusReady, Width: &width, Height: &height, FilePath: "42_webp-1-795db322.webp", MimeType: &webp, FileSize: 36140}
	thumb := mediamodel.MediaVariantEntity{AttachmentID: 42, VariantType: mediamodel.VariantTypeThumb, Status: mediamodel.VariantStatusReady, Width: &other, Height: &other, FilePath: "42_thumb.jpg"}
	refs := imageVariantRefs(&att, []mediamodel.MediaVariantEntity{full, thumb, variant}, true)
	if len(refs) != 1 || refs[0].URL != "" || refs[0].WebPURL == "" || refs[0].Width != width || refs[0].Height != height {
		t.Fatalf("只允许透明 WebP 来源 %v", refs)
	}
	for _, mutate := range []func(*mediamodel.MediaVariantEntity){
		func(v *mediamodel.MediaVariantEntity) { v.AttachmentID++ },
		func(v *mediamodel.MediaVariantEntity) { v.FileSize = att.FileSize },
		func(v *mediamodel.MediaVariantEntity) { v.Width = &other },
		func(v *mediamodel.MediaVariantEntity) { v.Status = "failed" },
		func(v *mediamodel.MediaVariantEntity) { v.FilePath = "https://outside.test/42.webp" },
	} {
		alt := variant
		mutate(&alt)
		if got := imageVariantRefs(&att, []mediamodel.MediaVariantEntity{full, thumb, alt}, true); len(got) != 0 {
			t.Errorf("应回退原图 %+v", got)
		}
	}
}
