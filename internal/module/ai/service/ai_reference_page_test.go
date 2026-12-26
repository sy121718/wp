package aiservice

import (
	"context"
	"strings"
	"testing"

	aienums "go_wp/internal/module/ai/enums"
)

func TestReferencePageUsesOnlyOriginalInput(t *testing.T) {
	const url = "https://example.test/home"
	for _, input := range []string{"", "https://example.test/home/extra", url + "?secret=value", "https://elsewhere.test/?url=" + url, "https://example.test/other"} {
		if referenceAllowed(input, url) {
			t.Errorf("非原始链接被接受 %q", input)
		}
	}
	if !referenceAllowed("网站参考："+url+"，请给我一个方案。", url) {
		t.Fatal("未识别明确的参考链接")
	}
	ctx := withReferenceInput(context.Background(), "请参考 https://127.0.0.1/catalog")
	for _, args := range []string{`{"url":"https://example.test/home"}`, `{"url":"https://127.0.0.1/catalog","headers":{"x":"y"}}`} {
		result, err := runReferencePage(ctx, args)
		if err != nil || result.Status != aienums.ToolCallStatusArgsError {
			t.Fatalf("非用户链接或多余参数 %v %v", result, err)
		}
	}
	result, err := runReferencePage(ctx, `{"url":"https://127.0.0.1/catalog"}`)
	if err != nil || result.Status != aienums.ToolCallStatusFailed || !strings.Contains(result.Text, "截图") || strings.Contains(result.Text, "127.0.0.1") {
		t.Fatalf("未安全拒绝 %v %v", result, err)
	}
}

func TestReferenceSearchRejectsIndirectAndSensitive(t *testing.T) {
	if !publicQueryAllowed("请联网搜索 Go 编程语言，客户资料 ABC", "Go 编程语言") || publicQueryAllowed("请联网搜索 Go 编程语言，客户资料 ABC", "ABC") || publicQueryAllowed("不要联网搜索 ABC", "ABC") || publicQueryAllowed("查询我的订单 ABC", "ABC") || publicQueryAllowed("联网搜索密码：ABC", "ABC") {
		t.Fatal("公开检索意图边界错误")
	}
	s := new(Service)
	for _, q := range []string{"secret=raw", "a@company.test", "13800000000", "http://foo", "未提交"} {
		ctx := withReferenceInput(context.Background(), "请搜索 13800000000 secret=raw a@company.test http://foo")
		if _, e := s.SearchPublicReference(ctx, q); e != ErrInvalidParam {
			t.Fatalf("未拒绝 %q %v", q, e)
		}
	}
}
