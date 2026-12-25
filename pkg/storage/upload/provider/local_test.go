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

	if _, err := p.Upload(context.Background(), RuntimeConfig{}, File{
		Filename: "a.png",
		Reader:   strings.NewReader("png"),
	}, Request{ObjectKey: "escape/nested/deep/pwn.png"}); err == nil {
		t.Fatal("经符号链接逃逸到根目录外的嵌套路径应被拒绝")
	}
	if _, statErr := os.Stat(filepath.Join(outside, "nested")); !os.IsNotExist(statErr) {
		t.Fatalf("拒绝符号链接逃逸前不得在根目录外创建目录: statErr=%v", statErr)
	}
}

func TestLocalProviderUpload_BrokenRootSymlinkFailClosed(t *testing.T) {
	root := filepath.Join(t.TempDir(), "broken-root")
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing-target"), root); err != nil {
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
	}, Request{ObjectKey: "sub/a.png"}); err == nil {
		t.Fatal("根目录损坏符号链接时必须 fail-closed 报错")
	}
}

func TestLocalProviderInit_InvalidMaxSize(t *testing.T) {
	p := NewLocalProvider()
	if err := p.Init(Config{DefaultProvider: "local", LocalDir: t.TempDir(), BaseURL: "https://media.example.test", MaxSize: "not-a-size"}); err == nil {
		t.Fatal("非法 MaxSize 配置应显式返回错误")
	}
}

func TestToRootRelPathAllowsDotDotPrefixFilename(t *testing.T) {
	rel, err := toRootRelPath("..foo.png")
	if err != nil || rel != "..foo.png" {
		t.Fatalf("..foo.png 不应被误判越界: rel=%q err=%v", rel, err)
	}
	if _, err := toRootRelPath("../escape.png"); err == nil {
		t.Fatal("../escape.png 应被拒绝")
	}
}
