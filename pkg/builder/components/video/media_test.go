package video

import (
	"fmt"
	"os"
	"testing"

	"go_wp/pkg/storage/upload"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gowp-video-media-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := upload.Init(upload.Config{
		DefaultProvider: "local",
		LocalDir:        dir,
		BaseURL:         "https://media.example.test",
	}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	_ = upload.Close()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
