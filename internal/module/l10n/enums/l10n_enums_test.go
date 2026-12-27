package l10nenums

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
	"go_wp/public/lang"
)

var flatKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,14}$`)

// TestErrKeysAndStatuses 固定每个对外业务错误的 key 形态与语义状态码。
func TestErrKeysAndStatuses(t *testing.T) {
	cases := []struct {
		key  string
		want int
	}{
		{ErrInvalidParam, http.StatusBadRequest},
		{ErrNoEntity, http.StatusNotFound},
		{ErrNotFound, http.StatusNotFound},
		{ErrConflict, http.StatusConflict},
		{ErrWriteFail, http.StatusInternalServerError},
		{ErrImportFail, http.StatusBadRequest},
		{ErrBadEntity, http.StatusBadRequest},
		{ErrBadSlug, http.StatusBadRequest},
		{ErrSlugDefLang, http.StatusBadRequest},
		{ErrNoMemory, http.StatusNotFound},
		{ErrNoAI, http.StatusInternalServerError},
		{ErrRoleOutput, http.StatusBadGateway},
		{ErrBatchScope, http.StatusBadRequest},
		{ErrSetConflict, http.StatusConflict},
		{ErrImpEmpty, http.StatusBadRequest},
		{ErrImpNoSlot, http.StatusBadRequest},
		{ErrSlotEmpty, http.StatusBadRequest},
		{ErrCsvRow, http.StatusBadRequest},
		{ErrCsvSlot, http.StatusBadRequest},
		{ErrCsvQuote, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			if !flatKeyPattern.MatchString(tc.key) {
				t.Fatalf("key %q 不符合扁平短 key 规则（ASCII 字母数字、首字母为字母、长度 1-15）", tc.key)
			}
			if got := StatusFor(tc.key); got != tc.want {
				t.Fatalf("StatusFor(%q) = %d, want %d", tc.key, got, tc.want)
			}
			err := Err(tc.key)
			fact, ok := facing.FactOf(err)
			if !ok || !fact.Business {
				t.Fatalf("Err(%q) 必须是业务错误事实，实际 fact=%+v ok=%v", tc.key, fact, ok)
			}
			if fact.Key != tc.key {
				t.Fatalf("错误事实 key = %q, want %q", fact.Key, tc.key)
			}
			if status, ok := facing.StatusOf(err); !ok || status != tc.want {
				t.Fatalf("错误状态 = %d (%v), want %d", status, ok, tc.want)
			}
		})
	}
}

// TestErrsTranslateThroughJSONOutlet 验证 JSON 出口 response.ErrorAuto 能取到中英文词条。
func TestErrsTranslateThroughJSONOutlet(t *testing.T) {
	errorAutoMsg := func(langCode string, err error) string {
		t.Helper()
		rec := httptest.NewRecorder()
		c := webtest.Context(nil, rec)
		c.SetRequest(httptest.NewRequest(http.MethodPost, "/api/translations?lang="+langCode, nil))
		response.ErrorAuto(c, web.ErrorStatus(err), "l10n", err)
		var body response.Response
		if jerr := jsonx.Unmarshal(rec.Body.Bytes(), &body); jerr != nil {
			t.Fatalf("ErrorAuto 响应不是合法 JSON：%v %s", jerr, rec.Body.String())
		}
		return body.Message
	}
	seed := lang.MustLoad()
	data := map[string]map[string]string{}
	codes := map[string]int{}
	for _, langCode := range seed.Langs() {
		for _, e := range seed.Entries(langCode) {
			if data[e.Key] == nil {
				data[e.Key] = map[string]string{}
			}
			data[e.Key][langCode] = e.Value
			if e.HTTPCode > 0 {
				codes[e.Key] = e.HTTPCode
			}
		}
	}
	i18n.InjectForTest(data, codes)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	keys := []string{
		ErrInvalidParam, ErrNoEntity, ErrNotFound, ErrConflict, ErrWriteFail, ErrImportFail,
		ErrBadEntity, ErrBadSlug, ErrSlugDefLang, ErrNoMemory, ErrNoAI, ErrBatchScope,
		ErrSetConflict, ErrImpEmpty, ErrImpNoSlot, ErrSlotEmpty, ErrCsvRow, ErrCsvSlot,
		ErrCsvQuote,
	}
	for _, key := range keys {
		for _, langCode := range []string{"zh-CN", "en-US"} {
			entry, ok := seed.Lookup(langCode, key)
			if !ok {
				t.Fatalf("public/lang/%s/l10n.json 缺少词条 %q", langCode, key)
			}
			got := errorAutoMsg(langCode, Err(key))
			if got != entry.Value {
				t.Fatalf("ErrorAuto(%q, %s) = %q, want %q", key, langCode, got, entry.Value)
			}
			c := webtest.Context(httptest.NewRequest(http.MethodPost, "/api/translations?lang="+langCode, nil), httptest.NewRecorder())
			if got == key || got == response.InternalText(c) {
				t.Fatalf("ErrorAuto(%q, %s) 落成了裸 key 或归口文案：%q", key, langCode, got)
			}
		}
	}

	// 批量定位明细是参数化词条，不能把它当作无参数的主错误消息。
	for langCode, want := range map[string]string{"zh-CN": "第 2 条（title/en-US）", "en-US": "Item 2 (title/en-US)"} {
		c := webtest.Context(httptest.NewRequest(http.MethodPost, "/api/translations?lang="+langCode, nil), httptest.NewRecorder())
		if got := errorAutoMsg(langCode, Err(DetailBatchRow)); got != response.InternalText(c) {
			t.Fatalf("缺参数的明细不能作为主消息输出，实际 %q", got)
		}
		args := map[string]string{"index": "2", "slot": "title", "lang": "en-US"}
		if got := response.FillText(c, DetailBatchRow, "", args); got != want {
			t.Fatalf("批量明细 %s = %q，期望 %q", langCode, got, want)
		}
	}
}
