package response

import (
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/web"
	bulkids "go_wp/pkg/web/bulkids"
)

func errorAutoMessage(t *testing.T, c *web.Ctx, scene string, err error) string {
	t.Helper()
	w := httptest.NewRecorder()
	c.SetWriter(w)
	ErrorAuto(c, web.ErrorStatus(err), scene, err)
	var body Response
	if jerr := json.Unmarshal(w.Body.Bytes(), &body); jerr != nil {
		t.Fatalf("ErrorAuto 未写出合法 JSON：%v %s", jerr, w.Body.String())
	}
	return body.Message
}

func facingCtx(t *testing.T, lang string) *web.Ctx {
	t.Helper()
	target := "/admin/bulk"
	if lang != "" {
		target += "?lang=" + lang
	}
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, target, nil))
	return c
}

func TestBulkIDsMessageUsesTypedCounts(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{bulkids.MsgTooMany: {"zh-CN": bulkids.TooManyTemplate}}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	err := &bulkids.IDsError{Count: bulkids.MaxIDs + 1, Max: bulkids.MaxIDs}
	got := errorAutoMessage(t, facingCtx(t, ""), "view", err)
	if !strings.Contains(got, "一次最多操作") {
		t.Fatalf("应给出受控提示，got %q", got)
	}
	if !strings.Contains(got, strconv.Itoa(bulkids.MaxIDs)) ||
		!strings.Contains(got, strconv.Itoa(bulkids.MaxIDs+1)) {
		t.Fatalf("受控文案应含上限与本次条数（当前 N 项由类型给回），got %q", got)
	}
	for _, tok := range []string{"shell:", "bulk ids exceeded", "IDsError"} {
		if strings.Contains(got, tok) {
			t.Fatalf("受控文案里出现了错误原文/类型名 %q：%q", tok, got)
		}
	}
}

func TestBulkIDsMessageIgnoresWrappedContext(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{bulkids.MsgTooMany: {"zh-CN": bulkids.TooManyTemplate}}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	wrapped := fmt.Errorf("加载货源失败: SQLSTATE 42P01 relation `inventory_sources`: %w",
		&bulkids.IDsError{Count: bulkids.MaxIDs + 1, Max: bulkids.MaxIDs})
	got := errorAutoMessage(t, facingCtx(t, ""), "view", wrapped)
	if !strings.Contains(got, strconv.Itoa(bulkids.MaxIDs+1)) {
		t.Fatalf("受控文案应取类型里的 Count，got %q", got)
	}
	for _, tok := range []string{"SQLSTATE", "42P01", "inventory_sources", "加载货源失败"} {
		if strings.Contains(got, tok) {
			t.Fatalf("包装进来的内部上下文 %q 不许出现在文案里：%q", tok, got)
		}
	}
}

func TestBulkIDsMessageFallsBackForUnknownError(t *testing.T) {
	got := errorAutoMessage(t, facingCtx(t, ""), "view", errors.New("ERROR: relation `orders` does not exist (SQLSTATE 42P01)"))
	for _, tok := range []string{"SQLSTATE", "42P01", "relation", "orders"} {
		if strings.Contains(got, tok) {
			t.Fatalf("未命中的错误原文不许出现在文案里（%q）：%q", tok, got)
		}
	}

	if got != InternalText(facingCtx(t, "")) && !strings.Contains(got, "内部错误") {
		t.Fatalf("未命中应回落归口文案，got %q", got)
	}
}

func TestBulkIDsMessageFollowsRequestLanguage(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		bulkids.MsgTooMany: {
			"zh-CN": bulkids.TooManyTemplate,
			"en-US": "At most %s items can be operated at once; %s selected, please split into batches.",
		},
	}, nil)

	err := &bulkids.IDsError{Count: bulkids.MaxIDs + 1, Max: bulkids.MaxIDs}

	zh := errorAutoMessage(t, facingCtx(t, "zh-CN"), "view", err)
	if !strings.Contains(zh, "一次最多操作") {
		t.Fatalf("中文请求应给中文文案，got %q", zh)
	}
	en := errorAutoMessage(t, facingCtx(t, "en-US"), "view", err)
	if !strings.Contains(en, "At most") {
		t.Fatalf("英文请求应给英文文案（词条缺失时会退回中文兜底），got %q", en)
	}
	for _, want := range []string{strconv.Itoa(bulkids.MaxIDs), strconv.Itoa(bulkids.MaxIDs + 1)} {
		if !strings.Contains(en, want) {
			t.Fatalf("英文文案也应带上限与本次条数 %s，got %q", want, en)
		}
	}
}

func TestBulkIDsFactHasNoParameterTail(t *testing.T) {
	err := &bulkids.IDsError{Max: 200, Count: 201}
	fact, ok := facing.FactOf(err)
	if !ok || fact.Key != bulkids.MsgTooMany+"|200|201" || fact.Tail != "" {
		t.Fatalf("参数属于完整key，不是明细: ok=%v fact=%+v", ok, fact)
	}
	i18n.InjectForTest(map[string]map[string]string{bulkids.MsgTooMany: {"zh-CN": bulkids.TooManyTemplate}}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	if got := errorAutoMessage(t, facingCtx(t, "zh-CN"), "view", err); got != "一次最多操作 200 项，当前 201 项，请分批进行" {
		t.Fatalf("消息必须精确匹配且无参数尾巴: %q", got)
	}
}

func TestBulkIDsMessageWithoutCatalog(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	err := fmt.Errorf("SQLSTATE: %w", &bulkids.IDsError{Max: 200, Count: 201})
	if got := errorAutoMessage(t, facingCtx(t, "zh-CN"), "view", err); got != "一次最多操作 200 项，当前 201 项，请分批进行" || web.ErrorStatus(err) != http.StatusBadRequest {
		t.Fatalf("缺词时应保留 400 并用真实数量填入兜底，实际 %q", got)
	}
}
