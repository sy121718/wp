package response_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/i18n"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
)

func newPageExitContext(path string) (*web.Ctx, *httptest.ResponseRecorder) {
	recorder := httptest.NewRecorder()
	c := webtest.Context(nil, recorder)
	c.SetRequest(httptest.NewRequest(http.MethodPost, path, nil))
	return c, recorder
}

func TestInternalFailureKeepsJSONProtocol(t *testing.T) {
	wantCtx, wantRecorder := newPageExitContext("/admin/coupons/edit")
	response.ErrorWithMessage(wantCtx, http.StatusInternalServerError, response.InternalKey)
	for _, err := range []error{errors.New("private: relation order_coupons"), nil, response.ErrInternal} {
		gotCtx, gotRecorder := newPageExitContext("/admin/coupons/edit")
		response.ErrorAuto(gotCtx, web.ErrorStatus(err), "coupon-edit-form", err)
		if gotRecorder.Code != wantRecorder.Code || gotRecorder.Header().Get("Content-Type") != wantRecorder.Header().Get("Content-Type") || gotRecorder.Body.String() != wantRecorder.Body.String() {
			t.Fatalf("内部故障 JSON 不一致：HTTP %d %s，期望 %s", gotRecorder.Code, gotRecorder.Body.String(), wantRecorder.Body.String())
		}
	}
}

func TestInternalTextFollowsRequestLanguage(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		"uiInternalErr": {"zh-CN": "系统内部错误，请稍后重试", "en-US": "Internal error, please retry later"},
	}, nil)
	defer i18n.InjectForTest(nil, nil)

	if c, _ := newPageExitContext("/admin/roles?lang=en-US"); response.InternalText(c) != "Internal error, please retry later" {
		t.Fatalf("en-US 应取注入的英文词条，got %q", response.InternalText(c))
	}
	if c, _ := newPageExitContext("/admin/roles?lang=zh-CN"); response.InternalText(c) != "系统内部错误，请稍后重试" {
		t.Fatalf("zh-CN 应取注入的中文词条，got %q", response.InternalText(c))
	}

	i18n.InjectForTest(nil, nil)
	for _, path := range []string{"/admin/roles?lang=zh-CN", "/admin/roles?lang=en-US"} {
		c, _ := newPageExitContext(path)
		got := response.InternalText(c)
		if got != "系统内部错误，请稍后重试" {
			t.Fatalf("缺词条时应回落中文兜底，got %q（path=%s）", got, path)
		}
		if got == response.InternalKey {
			t.Fatalf("缺词条时回落成了裸 key：%q", got)
		}
	}
}

func TestInternalKeyIsTheKeyLiteral(t *testing.T) {
	if response.InternalKey != "uiInternalErr" {
		t.Fatalf("InternalKey 必须是 key 字面量 %q，got %q", "uiInternalErr", response.InternalKey)
	}
}
