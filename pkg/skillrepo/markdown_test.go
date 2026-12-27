package skillrepo

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestMarkdownLinksAndDirectory(t *testing.T) {
	for _, raw := range []string{
		"https://github.com/test/repo/blob/main/read.py", "https://github.com/testing/abc?x=1",
		"https://github.com/example/repo/blob/main/../read.md", "https://github.com/example/repo/blob/main/a%2fb.md",
		"https://github.com@private.example/test/repo", "http://github.com/owner/repo", "https://raw.githubusercontent.com/o/p/main/test.md",
	} {
		if _, err := ReadMarkdown(context.Background(), raw); err != ErrInvalid {
			t.Errorf("未拒绝 %s %v", raw, err)
		}
	}
	src, blob, err := parseGitHubSource("https://github.com/Owner/Experts/tree/stable/roles")
	if err != nil || blob || src.Path != "roles" || src.Ref != "stable" {
		t.Fatal(src, blob, err)
	}
	entry := func(name, mode string, size int) string {
		return fmt.Sprintf(`{"type":"blob","mode":"%s","size":%d,"path":"%s"}`, mode, size, name)
	}
	items := []string{
		entry("roles/README.md", "100644", 30), entry("roles/private.md", "120000", 10), entry("roles/big.md", "100644", MaxMarkdownBytes+1),
		entry("roles/other.sh", "100644", 12), entry("wrong/test.md", "100644", 12), entry("roles/../../bad.md", "100644", 12),
	}
	for i := range 31 {
		items = append(items, entry(fmt.Sprintf("roles/reviewer-%02d.md", i), "100644", 1024))
	}
	payload := fmt.Sprintf(`{"sha":"%s","tree":[%s]}`, strings.Repeat("a", 40), strings.Join(items, ","))
	out, err := markdownFiles(src, []byte(payload))
	if err != nil || !out.Truncated || len(out.Files) != 30 {
		t.Fatal(out, err)
	}
	for i, file := range out.Files {
		want := fmt.Sprintf("https://github.com/owner/experts/blob/stable/roles/reviewer-%02d.md", i)
		if file.URL != want {
			t.Fatalf("不应混入其它目录、超限文档、脚本或树 SHA 链接 %s", file.URL)
		}
		if _, err := ParseSource(file.URL); err == nil {
			t.Fatal("普通 Markdown 不允许当成 SKILL.md")
		}
	}
}
