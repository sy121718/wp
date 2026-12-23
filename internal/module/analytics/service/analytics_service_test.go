package analyticsservice

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsenums "go_wp/internal/module/analytics/enums"
)

func fixedNow() time.Time { return time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC) }

func newTestService() *Service {
	s := NewService(nil, nil, "test-pepper")
	s.now = fixedNow
	return s
}

func TestSanitizeTrackPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/about", "/about"},
		{"  /about  ", "/about"},
		{"/product?id=1", "/product"},
		{"/product#reviews", "/product"},

		{"about", ""},
		{"", ""},
		{"//evil.example.com/x", "//evil.example.com/x"},
	}
	for _, c := range cases {
		if got := sanitizeTrackPath(c.in); got != c.want {
			t.Errorf("sanitizeTrackPath(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
	long := "/" + strings.Repeat("a", maxPathLen+50)
	if got := sanitizeTrackPath(long); len(got) != maxPathLen {
		t.Errorf("超长路径应截断到 %d，实际 %d", maxPathLen, len(got))
	}
	// BUG-177：过滤 NUL 与非法 UTF-8，且多字节字符必须在 rune 边界截断。
	withNul := "/ab\x00cd\xffef"
	if got := sanitizeTrackPath(withNul); got != "/abcdef" || strings.ContainsRune(got, 0) || !utf8.ValidString(got) {
		t.Errorf("sanitizeTrackPath(%q) = %q，期望去除 NUL 与非法字节得到 /abcdef", withNul, got)
	}
	utf8Long := "/" + strings.Repeat("中", maxPathLen)
	gotUTF8 := sanitizeTrackPath(utf8Long)
	if !utf8.ValidString(gotUTF8) || len(gotUTF8) > maxPathLen {
		t.Errorf("UTF-8 超长路径截断非法: valid=%v len=%d", utf8.ValidString(gotUTF8), len(gotUTF8))
	}
}

func TestUAClass(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile/15E148", "mobile"},
		{"Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X)", "tablet"},
		{"Mozilla/5.0 (Android 14; Mobile)", "mobile"},
		{"Mozilla/5.0 (X11; Linux x86_64) Chrome/120", "desktop"},
		{"Googlebot/2.1 (+http://www.google.com/bot.html) Mobile", "bot"},
		{"curl/8.4.0", "bot"},
	}
	for _, c := range cases {
		if got := uaClass(c.in); got != c.want {
			t.Errorf("uaClass(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestNormalizeReferrer(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"example.com", "example.com"},
		{"https://Example.com/path?x=1", "example.com"},
		{"Example.COM/path", "example.com"},
	}
	for _, c := range cases {
		if got := normalizeReferrer(c.in); got != c.want {
			t.Errorf("normalizeReferrer(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

func TestBuildEntityRejectsForeignInput(t *testing.T) {
	s := newTestService()
	bad := []*analyticsdto.CollectReq{
		{ProjectID: "not-a-uuid", Path: "/a"},
		{ProjectID: "", Path: "/a"},
		{ProjectID: "2f1a4c0e-0000-4000-8000-000000000001", Path: "about"},
		{ProjectID: "2f1a4c0e-0000-4000-8000-000000000001", Path: ""},
	}
	for _, req := range bad {
		if _, ok := s.buildEntity(req); ok {
			t.Errorf("应丢弃的请求却被接受: %+v", req)
		}
	}
	good := &analyticsdto.CollectReq{
		ProjectID: "2f1a4c0e-0000-4000-8000-000000000001",
		Path:      "/about?utm_source=x",
		Lang:      "zh-CN",
		Referrer:  "https://ref.example.com/x",
		Session:   "s1712345678",
		Visitor:   "v1700000000-3",
		IP:        "203.0.113.7",
		UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Chrome/120",
	}
	e, ok := s.buildEntity(good)
	if !ok {
		t.Fatalf("合法请求被丢弃: %+v", good)
	}
	if e.Path != "/about" {
		t.Errorf("路径应截掉查询串，实际 %q", e.Path)
	}
	if e.ReferrerHost != "ref.example.com" {
		t.Errorf("来源应只留域名，实际 %q", e.ReferrerHost)
	}
	if e.UAClass != "desktop" {
		t.Errorf("UA 分类应为 desktop，实际 %q", e.UAClass)
	}

	for name, val := range map[string]string{"ip": e.IPHash, "session": e.SessionID, "visitor": e.VisitorHash} {
		if val == "" {
			t.Errorf("%s 应已哈希落库，实际为空", name)
		}
		for _, raw := range []string{good.IP, good.Session, good.Visitor} {
			if val == raw {
				t.Errorf("%s 存了明文 %q", name, raw)
			}
		}
	}
}

func TestHashAnon(t *testing.T) {
	s := newTestService()
	if got := s.hashAnon(""); got != "" {
		t.Errorf("空值应得空串，实际 %q", got)
	}
	if s.hashAnon("a") != s.hashAnon("a") {
		t.Error("同一输入两次哈希不一致（不可复现的计数去重）")
	}
	if s.hashAnon("a") == s.hashAnon("b") {
		t.Error("不同输入撞哈希")
	}

	other := NewService(nil, nil, "other-pepper")
	if s.hashAnon("same") == other.hashAnon("same") {
		t.Error("不同 pepper 得到同一哈希")
	}
}

func TestCollectIsSilent(t *testing.T) {
	s := newTestService()
	ctx := context.Background()
	if err := s.Collect(ctx, nil); err != nil {
		t.Errorf("nil 请求应静默返回 nil，实际 %v", err)
	}
	if err := s.Collect(ctx, &analyticsdto.CollectReq{ProjectID: "bad"}); err != nil {
		t.Errorf("坏请求应静默返回 nil，实际 %v", err)
	}
}

func TestNormalizeWindow(t *testing.T) {
	s := newTestService()

	from, to, err := s.normalizeWindow("", "")
	if err != nil {
		t.Fatalf("默认窗口报错: %v", err)
	}
	if !to.Equal(fixedNow().AddDate(0, 0, 1)) {
		t.Errorf("默认结束应为明天零点（含今天），实际 %s", to)
	}

	if !from.Equal(to.AddDate(0, 0, -defaultRangeDays)) {
		t.Errorf("默认起始应为结束前 %d 天，实际 %s（结束 %s）", defaultRangeDays, from, to)
	}
	if got := to.AddDate(0, 0, -1); !from.AddDate(0, 0, defaultRangeDays-1).Equal(got) {
		t.Errorf("默认窗口应含今天在内的 %d 个自然日，实际 [%s, %s)", defaultRangeDays, from, to)
	}

	from, to, err = s.normalizeWindow("2026-01-01", "2026-01-10")
	if err != nil {
		t.Fatalf("显式窗口报错: %v", err)
	}
	if !from.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) || !to.Equal(time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("显式窗口换算错误: [%s, %s)", from, to)
	}

	_, to, err = s.normalizeWindow("2026-01-01", "2099-01-01")
	if err != nil {
		t.Fatalf("未来结束日期应收敛而不是报错: %v", err)
	}
	if !to.Equal(fixedNow().AddDate(0, 0, 1)) {
		t.Errorf("未来结束日期未收敛，实际 %s", to)
	}

	if _, _, err = s.normalizeWindow("2026-02-01", "2026-01-01"); !errors.Is(err, ErrInvalidRange) {
		t.Errorf("起止颠倒应报 ErrInvalidRange，实际 %v", err)
	}

	if _, _, err = s.normalizeWindow("2000-01-01", "2026-01-15"); !errors.Is(err, ErrInvalidRange) {
		t.Errorf("超长跨度应报 ErrInvalidRange，实际 %v", err)
	}

	if _, _, err = s.normalizeWindow("not-a-date", ""); err != nil {
		t.Errorf("非法日期应回退默认窗口，实际 %v", err)
	}
}

func TestNormalizePathPaging(t *testing.T) {
	if page, limit := normalizePathPaging(0, 0); page != 1 || limit != defaultPathLimit {
		t.Errorf("默认分页应为 (1, %d)，实际 (%d, %d)", defaultPathLimit, page, limit)
	}
	if page, limit := normalizePathPaging(-5, 9999); page != 1 || limit != maxPathLimit {
		t.Errorf("越界分页应收敛为 (1, %d)，实际 (%d, %d)", maxPathLimit, page, limit)
	}
}

// Summary 的 project 形状校验：非法串必须在进 SQL 之前被拒成参数错误。
// project_id 是 uuid 列，非法串下发给 PG 会在类型解析处报错，那会被出口当成
// 内部错误（500）——调用方传错参数应该是 400。
func TestSummaryRejectsMalformedProjectID(t *testing.T) {
	s := newTestService()

	bad := []string{
		"not-a-uuid",
		"12345",
		"11111111-1111-4111-8111-11111111111",
		"11111111-1111-4111-8111-1111111111111",
		"/../etc/passwd",
	}
	for _, projectID := range bad {
		_, err := s.Summary(context.Background(), &analyticsdto.SummaryReq{ProjectID: projectID})
		if !errors.Is(err, ErrInvalidParam) {
			t.Errorf("project=%q 应报 ErrInvalidParam，实际 %v", projectID, err)
			continue
		}
		if got := analyticsenums.StatusOf(analyticsenums.ErrInvalidParam); got != http.StatusBadRequest {
			t.Errorf("ErrInvalidParam 应映射 400，实际 %d", got)
		}
	}
}

// 空白串走的是既有的「必填」分支，与形状校验同一个错误身份。
func TestSummaryRejectsBlankProjectID(t *testing.T) {
	s := newTestService()
	for _, projectID := range []string{"", "   "} {
		if _, err := s.Summary(context.Background(), &analyticsdto.SummaryReq{ProjectID: projectID}); !errors.Is(err, ErrInvalidParam) {
			t.Errorf("project=%q 应报 ErrInvalidParam，实际 %v", projectID, err)
		}
	}
}
