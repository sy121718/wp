package headingpolish

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	_ "go_wp/pkg/builder/components"
	json "go_wp/pkg/jsonx"
)

// TestHeadingPolishBrowser 验证正式编译产物，不替换组件样式或浏览器几何。
func TestHeadingPolishBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("设置 GOWP_EDITOR_BROWSER=1 使用独立 Chromium")
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	type sample struct {
		Name  string           `json:"name"`
		Mode  string           `json:"mode"`
		Props []map[string]any `json:"props"`
	}
	cases := map[string][]map[string]any{
		"normal":    {{"text": "可靠构建，清晰表达", "tag": "h1", "anchorId": "heading-anchor"}},
		"chinese":   {{"text": strings.Repeat("清晰表达可靠构建", 62) + "清晰表达"}},
		"word":      {{"text": strings.Repeat("W", 500)}},
		"subword":   {{"text": "主标题", "subtitle": strings.Repeat("W", 200)}},
		"highlight": {{"text": strings.Repeat("W", 500), "highlightColor": "#ffe599"}},
		"words":     {{"text": strings.Repeat("W", 500), "textAnim": "words"}},
		"chars":     {{"text": strings.Repeat("清晰表达可靠构建", 40), "textAnim": "chars"}},
		"spaces":    {{"text": "three  words remain spaced", "textAnim": "words"}},
		"clamp":     {{"text": strings.Repeat("清晰表达可靠构建", 40), "lineClamp": 2}},
		"scoped":    {{"text": "第一主标题", "subtitle": "第一副标题", "subtitlePos": "top-left"}, {"text": "第二主标题", "subtitle": "第二副标题", "subtitlePos": "bottom-right", "subtitleColor": "#ff0000", "subtitleFontSize": "32px", "subtitleFontWeight": "700", "subtitleSpacing": "40px"}},
	}
	for _, pos := range []string{"top-left", "top-center", "top-right", "middle-left", "middle-center", "middle-right", "bottom-left", "bottom-center", "bottom-right"} {
		for _, long := range []bool{false, true} {
			text, sub, suffix := "主标题展示", "副标题", "short"
			if long {
				text, sub, suffix = strings.Repeat("W", 500), strings.Repeat("W", 200), "long"
			}
			cases["grid-"+pos+"-"+suffix] = []map[string]any{{"text": text, "subtitle": sub, "subtitlePos": pos, "subtitleSpacing": "1px"}}
		}
	}
	documents := map[string]string{}
	var manifest []sample
	for name, props := range cases {
		roots := make([]any, 0, len(props))
		for i, p := range props {
			roots = append(roots, map[string]any{"id": fmt.Sprintf("heading%d", i), "type": "core.heading", "props": p})
		}
		raw, e := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": roots})
		if e != nil {
			t.Fatal(e)
		}
		for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
			page, e := builder.ParsePage(raw)
			if e != nil {
				t.Fatal(e)
			}
			cp, e := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(mode))
			if e != nil {
				t.Fatal(e)
			}
			html, e := builder.RenderDocument(cp)
			if e != nil {
				t.Fatal(e)
			}
			key := name + "-" + string(mode)
			documents["/"+key] = html
			manifest = append(manifest, sample{Name: name, Mode: string(mode), Props: props})
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/manifest", func(w http.ResponseWriter, r *http.Request) {
		b, e := json.Marshal(manifest)
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		html, ok := documents[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 240*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "browser.cjs", server.URL)
	cmd.Env = os.Environ()
	output, e := cmd.CombinedOutput()
	t.Log(string(output))
	if e != nil {
		t.Fatalf("heading 三端浏览器回归失败: %v", e)
	}
	if !strings.Contains(string(output), "HEADING-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
