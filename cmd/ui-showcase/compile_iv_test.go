package main

import (
	"bytes"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/view"
	engine "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

// TestShowcaseAllMinimalAndSourceCompile 验证每个展示条目的 Minimal 与实时 Source 都能在最小上下文下经真实 Jet 编译并渲染。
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

		t.Run("source/"+spec.ID, func(t *testing.T) {
			raw, err := fs.ReadFile(sub, spec.Template)
			if err != nil {
				t.Fatalf("read source %s: %v", spec.Template, err)
			}
			loader := memShowcaseLoader{
				mem:    map[string]string{spec.Template: string(raw)},
				layers: []fs.FS{sub, ui.TemplatesFS()},
			}
			set := engine.NewSet(loader, viewjet.WithAdminSugar())
			viewjet.InjectGlobalsForTest(set)
			tpl, err := set.GetTemplate(spec.Template)
			if err != nil {
				t.Fatalf("source compile failed for %s: %v", spec.ID, err)
			}
			vars := make(engine.VarMap)
			vars.Set("t", makeTranslator("zh-CN"))
			vars.Set("lang", "zh-CN")
			vars.Set("csrf_token", "test-csrf")
			vars.Set("canAccess", func(string, string) bool { return true })
			vars.Set("resource", func(u, method string) *view.Resource {
				if method != http.MethodPost || strings.Contains(u, "denied") {
					return nil
				}
				return &view.Resource{URL: u, Title: u}
			})
			var buf bytes.Buffer
			if err := tpl.Execute(&buf, vars, demoData("zh-CN")); err != nil {
				t.Fatalf("source execute failed for %s: %v", spec.ID, err)
			}
			if strings.TrimSpace(buf.String()) == "" {
				t.Errorf("source rendered empty output for %s", spec.ID)
			}
		})
	}
}

func makeMultipartReq(t *testing.T, url, field, filename string, payload []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if field != "" {
		var fw io.Writer
		var err error
		if filename != "" {
			fw, err = mw.CreateFormFile(field, filename)
		} else {
			fw, err = mw.CreateFormField(field)
		}
		if err != nil {
			t.Fatalf("CreateForm*: %v", err)
		}
		if _, err := fw.Write(payload); err != nil {
			t.Fatalf("Write payload: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("mw.Close: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, url, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestShowcaseMockUploadEndpoint(t *testing.T) {
	h, err := newShowcaseHandler()
	if err != nil {
		t.Fatalf("newShowcaseHandler: %v", err)
	}

	// 1. 空 POST 必须拒绝（非 200）。
	reqEmpty := httptest.NewRequest(http.MethodPost, "/showcase/mock-upload?mode=ok", nil)
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusUnsupportedMediaType && recEmpty.Code != http.StatusBadRequest {
		t.Fatalf("empty POST should be rejected, got %d %s", recEmpty.Code, recEmpty.Body.String())
	}

	// 2. 空 multipart（缺 file）拒绝。
	recNoFile := httptest.NewRecorder()
	h.ServeHTTP(recNoFile, makeMultipartReq(t, "/showcase/mock-upload?mode=ok", "", "", nil))
	if recNoFile.Code != http.StatusBadRequest {
		t.Fatalf("missing file should return 400, got %d %s", recNoFile.Code, recNoFile.Body.String())
	}

	// 3. 非法字段拒绝。
	recBadField := httptest.NewRecorder()
	h.ServeHTTP(recBadField, makeMultipartReq(t, "/showcase/mock-upload?mode=ok", "other", "a.txt", []byte("hi")))
	if recBadField.Code != http.StatusBadRequest {
		t.Fatalf("illegal field should return 400, got %d %s", recBadField.Code, recBadField.Body.String())
	}

	// 4. 合法 multipart 成功（200 JSON + code/message/data）。
	recOk := httptest.NewRecorder()
	h.ServeHTTP(recOk, makeMultipartReq(t, "/showcase/mock-upload?mode=ok", "file", "hello.txt", []byte("hello")))
	if recOk.Code != http.StatusOK || !strings.Contains(recOk.Header().Get("Content-Type"), "application/json") ||
		!strings.Contains(recOk.Body.String(), `"name":"hello.txt"`) {
		t.Fatalf("mock-upload ok unexpected: %d %q %s", recOk.Code, recOk.Header().Get("Content-Type"), recOk.Body.String())
	}

	// 5. 合法 multipart fail 模式返回 422 JSON。
	recFail := httptest.NewRecorder()
	h.ServeHTTP(recFail, makeMultipartReq(t, "/showcase/mock-upload?mode=fail", "file", "hello.txt", []byte("hello")))
	if recFail.Code != http.StatusUnprocessableEntity || !strings.Contains(recFail.Body.String(), "rejected") {
		t.Fatalf("mock-upload fail unexpected: %d %s", recFail.Code, recFail.Body.String())
	}

	// 6. 恰好上限 5 MiB 通过。
	exact := make([]byte, 5<<20)
	recExact := httptest.NewRecorder()
	h.ServeHTTP(recExact, makeMultipartReq(t, "/showcase/mock-upload?mode=ok", "file", "exact.bin", exact))
	if recExact.Code != http.StatusOK {
		t.Fatalf("exact 5 MiB should pass, got %d %s", recExact.Code, recExact.Body.String())
	}

	// 7. 超限 1 字节拒绝。
	over := make([]byte, (5<<20)+1)
	recOver := httptest.NewRecorder()
	h.ServeHTTP(recOver, makeMultipartReq(t, "/showcase/mock-upload?mode=ok", "file", "over.bin", over))
	if recOver.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("5 MiB + 1 should return 413, got %d %s", recOver.Code, recOver.Body.String())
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
