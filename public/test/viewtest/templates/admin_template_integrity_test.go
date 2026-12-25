package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	jetCommentOpen  = "{*"
	jetCommentClose = "*}"
)

func stripJetComments(src string) string {
	var b strings.Builder
	for {
		i := strings.Index(src, jetCommentOpen)
		if i < 0 {
			b.WriteString(src)
			return b.String()
		}
		b.WriteString(src[:i])
		rest := src[i+len(jetCommentOpen):]
		j := strings.Index(rest, jetCommentClose)
		if j < 0 {
			return b.String()
		}
		src = rest[j+len(jetCommentClose):]
	}
}

func adminTemplateFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", dir, err)
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				walk(p)
				continue
			}
			if strings.HasSuffix(p, ".html") {
				files = append(files, p)
			}
		}
	}
	walk("admin")
	return files
}
