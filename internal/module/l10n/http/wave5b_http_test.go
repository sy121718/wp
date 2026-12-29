package l10nhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	l10ndto "go_wp/internal/module/l10n/dto"
	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/webtest"
)

// BUG-026: JSON 导出不得包裹 {code,message,data} 信封，必须可直接回导入。
func TestAttachmentJSONRoundTripsParseImport(t *testing.T) {
	rec := httptest.NewRecorder()
	c := webtest.Context(httptest.NewRequest(http.MethodGet, "/api/translations/export", nil), rec)

	res, err := exportJSONResult("page", "pg-1", "en-US", []l10ndto.EditorRow{{Path: "title", Approved: "Hello"}})
	if err != nil {
		t.Fatalf("exportJSONResult 失败：%v", err)
	}
	if err := res.Render(c); err != nil {
		t.Fatalf("渲染导出附件失败：%v", err)
	}

	body := rec.Body.String()
	var probe map[string]any
	if err := json.Unmarshal([]byte(body), &probe); err != nil {
		t.Fatalf("导出不是合法 JSON：%v body=%s", err, body)
	}
	if _, wrapped := probe["data"]; wrapped {
		t.Fatalf("导出 JSON 不得包裹 {code,message,data} 信封：%s", body)
	}
	pairs, err := parseImport("json", body)
	if err != nil {
		t.Fatalf("导出 JSON 无法被 parseImport 直接导入：%v body=%s", err, body)
	}
	if len(pairs) != 1 || pairs[0].Path != "title" || pairs[0].Text != "Hello" {
		t.Fatalf("导入解析结果异常：%+v", pairs)
	}
}

// BUG-030: 翻译中心语种选项与默认目标语种以工程主语言为准，而非硬编码系统默认语言。
func TestLangOptionsUsesProjectDefaultLocale(t *testing.T) {
	svc := l10nservice.New(l10nservice.Deps{
		Locales: func(_ context.Context, _ string) ([]string, string, error) {
			return []string{"zh-CN", "en-US", "fr-FR"}, "en-US", nil
		},
	})
	h := NewHandle(svc, nil, func(_ context.Context, _ string) ([]string, error) {
		return []string{"zh-CN", "en-US", "fr-FR"}, nil
	})
	ctx := context.Background()

	got, err := h.defaultLangOf(ctx, "p1")
	if err != nil {
		t.Fatalf("defaultLangOf 失败：%v", err)
	}
	if got != "en-US" {
		t.Fatalf("defaultLangOf = %q, want en-US", got)
	}
	langs, err := h.langOptions(ctx, "p1")
	if err != nil {
		t.Fatalf("langOptions 失败：%v", err)
	}
	if len(langs) == 0 || langs[0] != "en-US" {
		t.Fatalf("工程主语言 en-US 应排在首位，实际 %v", langs)
	}
	if target := pickDefaultTargetLang(langs, "en-US"); target == "en-US" || target == "" {
		t.Fatalf("默认目标语种不应是主语言 en-US，实际 %q (langs=%v)", target, langs)
	}
}

// BUG-237: DTO 使用 binding:"required" 且 AIReq.Validate 阻止空 lang 批量派发/审核与空 entityId 取消。
func TestDTOValidationRejectsMissingRequiredFields(t *testing.T) {
	form := url.Values{}
	req := httptest.NewRequest(http.MethodPost, "/api/translations/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c := webtest.Context(req, httptest.NewRecorder())
	if _, err := binding.Form[l10ndto.SlotReq](c); err == nil {
		t.Fatal("SlotReq 缺必填字段应校验失败")
	}

	aiForm := url.Values{}
	aiForm.Set("projectId", "p1")
	aiForm.Set("entityType", "page")
	aiForm.Set("action", "enqueue")
	aiReq := httptest.NewRequest(http.MethodPost, "/api/translations/ai", strings.NewReader(aiForm.Encode()))
	aiReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ac := webtest.Context(aiReq, httptest.NewRecorder())
	if _, err := binding.Form[l10ndto.AIReq](ac); err == nil {
		t.Fatal("批量 AI 派发缺 lang 应被拒绝")
	}
}
