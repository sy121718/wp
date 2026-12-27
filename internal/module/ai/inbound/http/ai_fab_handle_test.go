package aihttp

import (
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// fabForm 按生产绑定路径把表单解析成 DTO：字段名与前端提交保持一致。
func fabForm(t *testing.T, fields map[string]string) *aidto.FabAskFormReq {
	t.Helper()
	c := webtest.Context(nil, nil)
	c.SetRequest(httptestNewForm(fields))
	form, err := binding.Form[aidto.FabAskFormReq](c)
	if err != nil {
		t.Fatalf("解析表单失败：%v", err)
	}
	return form
}

// mustCtx 是只需要请求上下文（不需要表单字段）的用例用的空上下文。
func mustCtx() *web.Ctx {
	c := webtest.Context(nil, nil)
	c.SetRequest(httptestNewForm(nil))
	return c
}

func TestFabModelSelectionBoundFromForm(t *testing.T) {
	form := fabForm(t, map[string]string{"input": "测试", "providerKey": "gateway", "model": "my-assistant", "projectId": "p", "siteId": "s", "writing": "true", "quote": "选中的段落"})
	if form.ProviderKey != "gateway" || form.Model != "my-assistant" || form.ProjectID != "p" || form.SiteID != "s" || !form.Writing || form.Quote != "选中的段落" {
		t.Fatalf("模型绑定错误 %+v", form)
	}
}

func TestFabTextResolvesKeysToMessages(t *testing.T) {
	for _, key := range []string{
		aienums.MsgFabNoModel, aienums.MsgFabEmptyInput, aienums.MsgFabFailed,
		aienums.MsgFabTruncated, aienums.MsgFabTools,
		aienums.MsgFabEmpty,
	} {
		got := response.MsgText(mustCtx(), facing.Msg{Key: key})
		if got == "" {
			t.Errorf("%s 没有文案", key)
		}
		if got == key {
			t.Errorf("%s 没查到文案（会把 key 渲染给用户）", key)
		}
		if strings.Contains(got, "ai.fab.") {
			t.Errorf("%s 的文案里混进了 key：%q", key, got)
		}
	}
}

func TestFabQuoteLimit(t *testing.T) {
	c := webtest.Context(nil, nil)
	c.SetRequest(httptestNewForm(map[string]string{"input": "问题", "quote": strings.Repeat("字", 2001)}))
	if _, err := binding.Form[aidto.FabAskFormReq](c); err == nil {
		t.Fatal("不应接受超过两千字的页面选区")
	}
}

func TestFabGuideUsesExplicitMode(t *testing.T) {
	form := fabForm(t, map[string]string{"guide": "true", "ctxTitle": "商品列表 · 筛选", "input": "下一步呢"})
	if !form.Guide || form.Writing || form.CtxTitle != "商品列表 · 筛选" {
		t.Fatalf("向导表单错误 %+v", form)
	}
	if b := fabForm(t, map[string]string{"input": "润色", "writing": "true", "block": "true"}); !b.Block || !b.Writing || b.Guide {
		t.Fatalf("编辑器区块模式错误 %+v", b)
	}
	if fabForm(t, map[string]string{"input": "执行"}).Guide {
		t.Fatal("普通问答不能默认为向导")
	}
}

func TestFabStreamUsesUTF8(t *testing.T) {
	for _, failed := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c := webtest.Context(nil, rec)
		c.SetRequest(httptestNewForm(nil))
		if failed {
			writeFabStreamError(c, "模型不可用")
		} else {
			fabStreamFlusher(c)(aidto.FabStreamChunk{Kind: "text", Text: "工作范围"})
		}
		if rec.Header().Get("Content-Type") != "text/event-stream; charset=utf-8" || !rec.Flushed || !strings.Contains(rec.Body.String(), map[bool]string{true: "模型不可用", false: "工作范围"}[failed]) {
			t.Fatalf("字符集或事件不匹配 %v %s", rec.Header(), rec.Body)
		}
	}
}
