package config

import (
	"testing"

	"go_wp/pkg/storage/upload"
)

func TestUploadUsesTrustedSiteBaseURL(t *testing.T) {
	t.Setenv("WP_SITE_BASE_URL", "https://site.example.test/shop")
	cfg := &Config{
		Upload: upload.Config{
			DefaultProvider: "local",
			LocalDir:        t.TempDir(),
			ServerMode:      "release",
		},
	}
	if err := initUpload(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upload.Close() })
	if got := upload.StorageURL("photo.jpg"); got != "https://site.example.test/shop/storage/photo.jpg" {
		t.Fatal(got)
	}
	_ = upload.Close()
	cfg.Upload.BaseURL = "https://cdn.example.test/storage"
	if err := initUpload(cfg); err != nil {
		t.Fatal(err)
	}
	if got := upload.StorageURL("photo.jpg"); got != "https://cdn.example.test/storage/photo.jpg" {
		t.Fatal(got)
	}
}
