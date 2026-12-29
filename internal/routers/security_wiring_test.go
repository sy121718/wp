package routers

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_wp/config"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/web"
)

func newSecurityObservationRouter(t *testing.T) (*web.Router, *assembly) {
	t.Helper()
	config.ResetForTest()
	t.Cleanup(config.ResetForTest)
	t.Setenv("GOWP_SERVER_MODE", "test")
	t.Setenv("GOWP_GEOIP_DATABASE_PATH", "")
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte("server:\n  mode: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.Init(configPath); err != nil {
		t.Fatal(err)
	}
	r := web.New(nil)
	a := newAssembly(context.Background(), r)
	if err := a.installSecurityObserver(); err != nil {
		t.Fatal(err)
	}
	if status := a.securityGeoIP.Status(); status.Enabled || status.Ready {
		t.Fatalf("未配置 GeoIP 不应假称已启用: %+v", status)
	}
	t.Cleanup(a.bgCancel)
	return r, a
}

func TestSecurityObserverRejectsInvalidGeoIPDatabase(t *testing.T) {
	config.ResetForTest()
	t.Cleanup(config.ResetForTest)
	t.Setenv("GOWP_SERVER_MODE", "test")
	privatePath := filepath.Join(t.TempDir(), "private-mmdb", "missing.mmdb")
	t.Setenv("GOWP_GEOIP_DATABASE_PATH", privatePath)
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte("server:\n  mode: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.Init(configPath); err != nil {
		t.Fatal(err)
	}
	a := newAssembly(context.Background(), web.New(nil))
	defer a.bgCancel()
	err := a.installSecurityObserver()
	if err == nil || !strings.Contains(err.Error(), "GeoIP") || strings.Contains(err.Error(), privatePath) {
		t.Fatalf("显式错误 GeoIP 路径必须在启动阶段明确失败且不泄漏路径: %v", err)
	}
}

func linkSecurityObservationService(t *testing.T, a *assembly) {
	t.Helper()
	// 此接线测试不启动后台持久化；nil DB 可证明请求期观察不查询控制面数据库。
	svc := securityservice.NewService(nil, a.securityEngine, nil, a.securityGeoIP, "observe", nil)
	if err := a.securityObserver.Link(svc); err != nil {
		t.Fatal(err)
	}
}

func TestSecurityObserverCoversRoutesRegisteredBeforeServiceLink(t *testing.T) {
	r, a := newSecurityObservationRouter(t)
	r.GET("/early", func(c *web.Ctx) { c.Writer().WriteHeader(http.StatusAccepted) })
	linkSecurityObservationService(t, a)
	r.GET("/late", func(c *web.Ctx) { c.Writer().WriteHeader(http.StatusAccepted) })
	for _, path := range []string{"/early", "/late"} {
		req := httptest.NewRequest(http.MethodGet, path+"?id="+url.QueryEscape("1' OR '1'='1"), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("观察模式改变了 %s 的业务状态: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	status := a.securityEngine.Snapshot()
	if status.Requests != 2 || status.Matched != 2 {
		t.Fatalf("服务接线前后注册的路由都应命中真实 CRS: %+v", status)
	}
}

func TestSecurityObserverPreservesEditorAndUploadBodies(t *testing.T) {
	r, a := newSecurityObservationRouter(t)
	linkSecurityObservationService(t, a)
	var beforeUploadRead int
	r.POST("/workbench/document", func(c *web.Ctx) {
		body, err := io.ReadAll(c.Request().Body)
		if err != nil {
			t.Error(err)
		}
		_, _ = c.Writer().Write(body)
	})
	r.POST("/api/media/upload", func(c *web.Ctx) {
		if beforeUploadRead != 0 {
			t.Errorf("WAF 提前读取上传文件: %d 次", beforeUploadRead)
		}
		body, err := io.ReadAll(c.Request().Body)
		if err != nil {
			t.Error(err)
		}
		_, _ = c.Writer().Write(body)
	})
	for _, tc := range []struct {
		path, contentType, body string
	}{
		{"/workbench/document", "application/json", `{"html":"<section><script>console.log('preview')</script><p>正文</p></section>","css":"body{color:red}"}`},
		{"/api/media/upload", "multipart/form-data; boundary=sample", "--sample\r\nContent-Disposition: form-data; name=\"file\"; filename=\"test.bin\"\r\n\r\n\x00\xff\x01\r\n--sample--\r\n"},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, nil)
		req.Header.Set("Content-Type", tc.contentType)
		req.ContentLength = int64(len(tc.body))
		reader := io.Reader(strings.NewReader(tc.body))
		if strings.HasPrefix(tc.contentType, "multipart/") {
			reader = &securityUploadReadProbe{Reader: reader, calls: &beforeUploadRead}
		}
		req.Body = io.NopCloser(reader)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.String() != tc.body {
			t.Fatalf("%s 正文或状态被观察过程改变: status=%d body=%q", tc.path, rec.Code, rec.Body.String())
		}
	}
}

type securityUploadReadProbe struct {
	io.Reader
	calls *int
}

func (r *securityUploadReadProbe) Read(p []byte) (int, error) {
	*r.calls++
	return r.Reader.Read(p)
}

func TestSecurityObserverAllowsSSEFirstFrameBeforeHandlerReturns(t *testing.T) {
	r, a := newSecurityObservationRouter(t)
	linkSecurityObservationService(t, a)
	release := make(chan struct{})
	r.Stream().GET("/events", func(c *web.Ctx) {
		c.SetHeader("Content-Type", "text/event-stream")
		_, _ = io.WriteString(c.Writer(), "data: first\n\n")
		if err := http.NewResponseController(c.Writer()).Flush(); err != nil {
			t.Errorf("SSE Flush 失败: %v", err)
			return
		}
		select {
		case <-release:
		case <-c.Context().Done():
		}
	})
	server := httptest.NewServer(r)
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("处理器未返回前收不到 SSE 头和首帧: %v", err)
	}
	defer resp.Body.Close()
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || resp.StatusCode != http.StatusOK || line != "data: first\n" {
		t.Fatalf("SSE 首帧未及时原样到达: status=%d line=%q err=%v", resp.StatusCode, line, err)
	}
}

func TestSecuritySpoolPathIsolation(t *testing.T) {
	root := t.TempDir()
	public := filepath.Join(root, "public")
	if err := os.Mkdir(public, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(public, link); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{public, root, filepath.Join(link, "missing", "data"), filepath.Join(public, "private")} {
		if checkSpoolPath(dir, public) == nil {
			t.Fatalf("误放行 %s", dir)
		}
	}
	if err := checkSpoolPath(filepath.Join(root, "public-private", "queue"), public); err != nil {
		t.Fatal(err)
	}
}
