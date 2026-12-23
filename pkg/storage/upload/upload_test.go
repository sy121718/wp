package upload

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

func TestDetectDangerousContentRejectsSVG(t *testing.T) {
	cases := []struct {
		name string
		head []byte
	}{
		{"svg tag", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
		{"xml svg", []byte(`<?xml version="1.0"?><svg><circle r="1"/></svg>`)},
		{"html", []byte("<!doctype html><html><body>hi</body></html>")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectDangerousContent(tc.head); got == "" {
				t.Fatalf("detectDangerousContent(%q) 应拒绝，实际通过", tc.head)
			}
		})
	}
}

func TestDetectDangerousContentAllowsPNG(t *testing.T) {
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if got := detectDangerousContent(png); got != "" {
		t.Fatalf("PNG 头不应被判为危险内容: %q", got)
	}
}

func TestDetectDangerousContentRejectsSVGExtensionBypass(t *testing.T) {

	head := bytes.TrimSpace([]byte("\n\n<svg><rect/></svg>"))
	got := detectDangerousContent(head)
	if got == "" {
		t.Fatal("带前导空白的 <svg> 前缀应被拒绝")
	}
}

var webpHead = []byte{'R', 'I', 'F', 'F', 0x1a, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}

func TestEffectiveMIMEPrefersSniffedContent(t *testing.T) {
	avifHead := []byte{0x00, 0x00, 0x00, 0x1c, 'f', 't', 'y', 'p', 'a', 'v', 'i', 'f', 0x00, 0x00, 0x00, 0x00}
	woff2Head := []byte{'w', 'O', 'F', '2', 0x00, 0x01, 0x00, 0x00}
	zipHead := []byte{'P', 'K', 0x03, 0x04, 0x14, 0x00, 0x00, 0x00}

	cases := []struct {
		name     string
		filename string
		declared string
		head     []byte
		want     string
	}{
		{"webp 被声明为 octet-stream", "a.webp", "application/octet-stream", webpHead, "image/webp"},
		{"webp 声明正确", "a.webp", "image/webp", webpHead, "image/webp"},
		{"png 头优先于错误声明", "a.png", "text/plain", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, "image/png"},
		{"未知二进制不回落信任客户端声明", "a.pdf", "application/pdf", []byte{0x00, 0x00, 0x00, 0x00}, ""},
		{"无文件头不回落信任客户端声明", "a.gif", "image/gif", nil, ""},
		{"avif 魔数识别", "a.avif", "application/octet-stream", avifHead, "image/avif"},
		{"woff2 魔数识别", "a.woff2", "application/octet-stream", woff2Head, "font/woff2"},
		{"xlsx zip 识别", "a.xlsx", "application/octet-stream", zipHead, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := effectiveMIME(File{Filename: tc.filename, ContentType: tc.declared}, tc.head)
			if got != tc.want {
				t.Fatalf("effectiveMIME(file=%q, 声明=%q, head=%v) = %q，期望 %q", tc.filename, tc.declared, tc.head, got, tc.want)
			}
		})
	}
}

func TestUploadRejectsNilReader(t *testing.T) {
	if err := Init(Config{DefaultProvider: "local", LocalDir: t.TempDir(), BaseURL: "https://media.example.test"}); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	t.Cleanup(func() { _ = Close() })

	if _, err := Upload(context.Background(), File{Filename: "a.png", ContentType: "image/png"}, Request{}); err == nil {
		t.Fatal("nil Reader 必须返回错误而非 panic")
	}
}

func TestDetectDangerousContentBeyond512Bytes(t *testing.T) {
	payload := append(bytes.Repeat([]byte(" "), 600), []byte(`<svg onload="alert(1)"></svg>`)...)
	if got := detectDangerousContent(payload); got == "" {
		t.Fatal("超过 512 字节前导空白后的 <svg> 应被拒绝")
	}

	textBody := append(bytes.Repeat([]byte("a"), 1024), []byte(`<script>alert(1)</script>`)...)
	if got := detectDangerousTextBody(textBody); got == "" {
		t.Fatal("纯文本中 512 字节后的 <script> 应被拒绝")
	}

	// 验证滑动窗口可拦截跨越 Read 分片边界的 <script> 标签。
	guard := newDangerousTextGuardReader(bytes.NewReader([]byte("safe<scr" + "ipt>alert(1)</script>")))
	buf := make([]byte, 8)
	var gotErr error
	for {
		_, err := guard.Read(buf)
		if err != nil {
			if err != io.EOF {
				gotErr = err
			}
			break
		}
	}
	if gotErr == nil {
		t.Fatal("跨 Read 边界的 <script> 应被流式守卫拦截")
	}
}

func TestValidateFileAcceptsWebpDeclaredAsOctetStream(t *testing.T) {
	old := uploadRules
	uploadRules = validationRules{
		maxSize:           10 * 1024 * 1024,
		allowedExtensions: map[string]struct{}{".webp": {}},
		allowedMIMETypes:  map[string]struct{}{"image/webp": {}},
	}
	t.Cleanup(func() { uploadRules = old })

	if err := validateFile(File{Filename: "a.webp", ContentType: "application/octet-stream"}, webpHead); err != nil {
		t.Fatalf("内容确为 webp 时应通过，实际被拒: %v", err)
	}
}

func TestStorageURL(t *testing.T) {
	old := mediaBaseURL
	mediaBaseURL = "https://www.example.com/storage"
	t.Cleanup(func() { mediaBaseURL = old })
	cases := []struct{ in, want string }{
		{"", ""},
		{"482.jpg", "https://www.example.com/storage/482.jpg"},
		{"/storage/482.jpg", "https://www.example.com/storage/482.jpg"},
		{"/storage/482.jpg?v=2#photo", "https://www.example.com/storage/482.jpg?v=2#photo"},
		{"/uploads/482.jpg", ""},
		// 站内示例图是合法媒体来源；路径穿越仍拒绝。
		{"/static/img/arc-sample-1.svg", "/static/img/arc-sample-1.svg"},
		{"/static/../secret.jpg", ""},
		{"storage/482.jpg", "https://www.example.com/storage/482.jpg"},
		{"folder/a b.jpg", "https://www.example.com/storage/folder/a%20b.jpg"},
		{"https://external.example/storage/482.jpg", "https://external.example/storage/482.jpg"},
		{"https://cdn.example.com/x.jpg", "https://cdn.example.com/x.jpg"},
		{"//cdn.example.com/x.jpg", "https://cdn.example.com/x.jpg"},
		{"data:image/png;base64,AAAA", ""},
		{"javascript:alert(1)", ""},
		{"blob:https://www.example.com/id", ""},
		{"../escape.jpg", ""},
		{"/storage/%2e%2e/escape.jpg", ""},
	}
	for _, tc := range cases {
		if got := StorageURL(tc.in); got != tc.want {
			t.Errorf("StorageURL(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
	for _, raw := range []string{"482.jpg", "/storage/482.jpg", "https://www.example.com/storage/482.jpg?v=1#image"} {
		if key := StorageKey(raw); key != "482.jpg" {
			t.Errorf("StorageKey(%q)=%q", raw, key)
		}
	}
	if key := StorageKey("https://external.example/storage/482.jpg"); key != "" {
		t.Fatalf("外链不应被认作本地附件: %q", key)
	}
	mediaBaseURL = ""
	if got := StorageURL("482.jpg"); got != "" {
		t.Fatalf("未初始化不能退回相对路径: %q", got)
	}
}

func TestValidateFileRejectsMismatchedContent(t *testing.T) {
	old := uploadRules
	uploadRules = validationRules{
		maxSize:           10 * 1024 * 1024,
		allowedExtensions: map[string]struct{}{".webp": {}},
		allowedMIMETypes:  map[string]struct{}{"image/webp": {}},
	}
	t.Cleanup(func() { uploadRules = old })

	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	err := validateFile(File{Filename: "a.webp", ContentType: "image/webp"}, png)
	if err == nil {
		t.Fatal("内容与白名单不符时应拒绝")
	}
	if !strings.Contains(err.Error(), "image/png") {
		t.Fatalf("错误信息应带上实际判定出的类型，实际: %v", err)
	}
}

func TestParseValidationRules_EmptyConfigUsesBuiltinSafeAllowlist(t *testing.T) {
	rules, err := parseValidationRules(Config{})
	if err != nil {
		t.Fatalf("parseValidationRules(Config{}) 失败: %v", err)
	}
	if _, ok := rules.allowedExtensions[".png"]; !ok {
		t.Fatal("内置安全白名单应包含 .png")
	}
	if _, ok := rules.allowedExtensions[".html"]; ok {
		t.Fatal("内置安全白名单不得包含 .html")
	}
	if _, ok := rules.allowedExtensions[".svg"]; ok {
		t.Fatal("内置安全白名单不得包含 .svg")
	}
	if _, ok := rules.allowedMIMETypes["image/png"]; !ok {
		t.Fatal("内置安全白名单应包含 image/png")
	}
}

func TestValidateFile_EmptyAllowlistFailClosed(t *testing.T) {
	old := uploadRules
	uploadRules = validationRules{
		maxSize:           10 * 1024 * 1024,
		allowedExtensions: map[string]struct{}{},
		allowedMIMETypes:  map[string]struct{}{},
	}
	t.Cleanup(func() { uploadRules = old })

	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if err := validateFile(File{Filename: "a.png", ContentType: "image/png"}, png); err == nil {
		t.Fatal("白名单为空时应 fail-closed 拒绝上传")
	}
}
