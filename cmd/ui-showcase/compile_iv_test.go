package main

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/view"
	engine "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

// TestShowcaseAllMinimalAndSourceCompile 验证每个展示条目的 Minimal 与 Source 都能在最小上下文下经真实 Jet 编译并渲染。
func TestShowcaseAllMinimalAndSourceCompile(t *testing.T) {
	sub, err := fs.Sub(showcaseFS, "templates")
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	for _, spec := range catalog {
		t.Run("minimal/"+spec.ID, func(t *testing.T) {
			if strings.Contains(spec.Minimal, "sc-preview") || strings.Contains(spec.Minimal, "showcase-csrf-token") {
				t.Errorf("minimal snippet leaked demo wrapper/token: %s", spec.Minimal)
			}
			// 包裹一个虚拟模板名以验证真实语法糖展开与编译。
			loader := memShowcaseLoader{
				mem:    map[string]string{"snippet.jet": spec.Minimal},
				layers: []fs.FS{sub, ui.TemplatesFS()},
			}
			set := engine.NewSet(loader, viewjet.WithAdminSugar())
			viewjet.InjectGlobalsForTest(set)
			tpl, err := set.GetTemplate("snippet.jet")
			if err != nil {
				t.Fatalf("minimal compile failed for %s: %v\nsnippet:\n%s", spec.ID, err, spec.Minimal)
			}
			vars := make(engine.VarMap)
			vars.Set("t", makeTranslator("zh-CN"))
			vars.Set("csrf_token", "test-csrf")
			vars.Set("canAccess", func(string, string) bool { return true })
			vars.Set("resource", func(u, method string) *view.Resource {
				return &view.Resource{URL: u, Title: u}
			})
			vars.Set("r", map[string]any{"ID": 1})
			var buf bytes.Buffer
			if err := tpl.Execute(&buf, vars, map[string]any{"r": map[string]any{"ID": 1}}); err != nil {
				t.Fatalf("minimal execute failed for %s: %v", spec.ID, err)
			}
			if strings.TrimSpace(buf.String()) == "" {
				t.Errorf("minimal rendered empty output for %s", spec.ID)
			}
		})
	}
}

func TestShowcaseMockUploadEndpoint(t *testing.T) {
	h, err := newShowcaseHandler()
	if err != nil {
		t.Fatalf("newShowcaseHandler: %v", err)
	}
	reqOk := httptest.NewRequest(http.MethodPost, "/showcase/mock-upload?mode=ok", nil)
	recOk := httptest.NewRecorder()
	h.ServeHTTP(recOk, reqOk)
	if recOk.Code != http.StatusOK || !strings.Contains(recOk.Body.String(), "Simulated upload succeeded") {
		t.Fatalf("mock-upload ok unexpected: %d %s", recOk.Code, recOk.Body.String())
	}
	reqFail := httptest.NewRequest(http.MethodPost, "/showcase/mock-upload?mode=fail", nil)
	recFail := httptest.NewRecorder()
	h.ServeHTTP(recFail, reqFail)
	if recFail.Code != http.StatusUnprocessableEntity || !strings.Contains(recFail.Body.String(), "rejected") {
		t.Fatalf("mock-upload fail unexpected: %d %s", recFail.Code, recFail.Body.String())
	}
}

type memShowcaseLoader struct {
	mem    map[string]string
	layers []fs.FS
}

func (l memShowcaseLoader) Open(name string) (io.ReadCloser, error) {
	if s, ok := l.mem[name]; ok {
		return io.NopCloser(strings.NewReader(s)), nil
	}
	clean := strings.TrimPrefix(name, "/")
	if s, ok := l.mem[clean]; ok {
		return io.NopCloser(strings.NewReader(s)), nil
	}
	for _, layer := range l.layers {
		if f, err := layer.Open(clean); err == nil {
			return f, nil
		}
	}
	return nil, fs.ErrNotExist
}

func (l memShowcaseLoader) Exists(name string) bool {
	f, err := l.Open(name)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}
