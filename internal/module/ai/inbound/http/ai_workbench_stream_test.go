package aihttp

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/webtest"
	"go_wp/public/lang"
)

func TestWorkbenchTurnFailureSSE(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]map[string]string{}
	codes := map[string]int{}
	for _, key := range []string{aienums.ErrNoBalance, aienums.ErrOutputLimit, aienums.ErrContextLimit, aienums.MsgFabFailed} {
		entries[key] = map[string]string{}
		for _, locale := range []string{lang.LangZhCN, lang.LangEnUS} {
			entry, ok := seed.Lookup(locale, key)
			if !ok || entry.Value == "" || (key != aienums.MsgFabFailed && entry.HTTPCode != aienums.StatusOf(key)) {
				t.Fatalf("AI 错误词条与状态码不一致 %s %s", locale, key)
			}
			entries[key][locale] = entry.Value
			codes[key] = entry.HTTPCode
		}
	}
	i18n.InjectForTest(entries, codes)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	for _, locale := range []string{lang.LangZhCN, lang.LangEnUS} {
		for _, tc := range []struct {
			err error
			key string
		}{
			{fmt.Errorf("private balance details: %w", aiservice.ErrNoBalance), aienums.ErrNoBalance},
			{fmt.Errorf("private provider details: %w", aiservice.ErrOutputLimit), aienums.ErrOutputLimit},
			{fmt.Errorf("private model details: %w", aiservice.ErrContextLengthExceeded), aienums.ErrContextLimit},
			{errors.New("private provider secret"), aienums.MsgFabFailed},
		} {
			rec := httptest.NewRecorder()
			c := webtest.Context(nil, rec)
			c.SetRequest(httptest.NewRequest(http.MethodPost, "/stream?lang="+locale, nil))
			flush := workbenchStreamFlusher(c)
			flush(workbenchTurnFailure(c, "t1", tc.err))
			if got := rec.Result().Header.Get("Cache-Control"); got != "no-cache" {
				t.Fatalf("工作台 SSE 缓存策略 %q", got)
			}
			body := rec.Body.String()
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/event-stream" || !strings.HasPrefix(body, "data: ") || !strings.HasSuffix(body, "\n\n") || strings.Contains(body, "private") {
				t.Fatalf("错误事件格式或脱敏失败 %s %s", locale, tc.key)
			}
			var chunk aidto.WorkbenchStreamChunk
			if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(body, "data: "))), &chunk); err != nil || chunk.Kind != "error" || chunk.TaskID != "t1" || chunk.Text != entries[tc.key][locale] {
				t.Fatalf("错误事件或译文错误 %s %s %+v %v", locale, tc.key, chunk, err)
			}
		}
	}
}

func TestWorkbenchStreamFlusherPreservesNoStore(t *testing.T) {
	const strict = "no-store, no-cache, must-revalidate, private"
	for _, preset := range []string{"no-store", "private, no-store"} {
		t.Run(preset, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c := webtest.Context(nil, rec)
			c.SetRequest(httptest.NewRequest(http.MethodPost, "/stream", nil))
			c.Header().Set("Cache-Control", preset)
			flush := workbenchStreamFlusher(c)
			flush(aidto.WorkbenchStreamChunk{Kind: "text", Text: "ok"})
			if got := rec.Result().Header.Get("Cache-Control"); got != strict {
				t.Fatalf("上游 %q 经 SSE 写出器后应为 %q，实际 %q", preset, strict, got)
			}
		})
	}
}
