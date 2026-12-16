package uploadprovider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeFilenameWindowsReservedNames(t *testing.T) {
	cases := []struct{ in, want string }{
		{"CON", "_CON"},
		{"con.txt", "_con.txt"},
		{"NUL", "_NUL"},
		{"COM1", "_COM1"},
		{"com9.log", "_com9.log"},
		{"LPT5", "_LPT5"},
		{"AUX", "_AUX"},
		{"PRN", "_PRN"},
		{"CON.txt", "_CON.txt"},

		{"COM10", "COM10"},
		{"LPT10", "LPT10"},

		{"report.txt", "report.txt"},
		{"report", "report"},
	}
	for _, tc := range cases {
		if got := sanitizeFilename(tc.in); got != tc.want {
			t.Fatalf("sanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeFilenameTrailingDotsAndSpaces(t *testing.T) {
	cases := []struct{ in, want string }{
		{"report.txt. ", "report.txt"},
		{"name. ", "name"},
		{"name .", "name"},
		{"CON.txt. ", "_CON.txt"},
		{"  spaced  ", "spaced"},
	}
	for _, tc := range cases {
		if got := sanitizeFilename(tc.in); got != tc.want {
			t.Fatalf("sanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeFilenamePathCharsAndTraversal(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/", "_"},
		{"a/b", "a_b"},
		{`a\b`, "a_b"},
		{"a:b", "a_b"},
		{"a*b", "a_b"},
		{"a?b", "a_b"},
		{`a"b`, "a_b"},
		{"a<b", "a_b"},
		{"a>b", "a_b"},
		{"a|b", "a_b"},
		{"..", ""},
		{".", ""},
		{"", ""},
		{"  ", ""},
		{"a\x00b\nb", "abb"},
	}
	for _, tc := range cases {
		if got := sanitizeFilename(tc.in); got != tc.want {
			t.Fatalf("sanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLocalProviderUpload_RejectsTraversalAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("当前环境不支持创建符号链接: %v", err)
	}

	p := NewLocalProvider()
	if err := p.Init(Config{DefaultProvider: "local", LocalDir: root, BaseURL: "https://media.example.test"}); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })

	if _, err := p.Upload(context.Background(), RuntimeConfig{}, File{
		Filename: "a.png",
		Reader:   strings.NewReader("png"),
	}, Request{ObjectKey: "../../"}); err == nil {
		t.Fatal("清洗后为空的 ObjectKey 应被拒绝")
	}

	if _, err := p.Upload(context.Background(), RuntimeConfig{}, File{
		Filename: "a.png",
		Reader:   strings.NewReader("png"),
	}, Request{ObjectKey: "escape/pwn.png"}); err == nil {
		t.Fatal("指向根目录外的符号链接目录应被拒绝")
	}
}
