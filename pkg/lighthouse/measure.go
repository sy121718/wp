// Package lighthouse 在无外部网络的临时浏览器中检测本次生成的页面。
package lighthouse

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/web/safepath"
)

const (
	origin    = "http://audit.localhost"
	maxHTML   = 8 << 20
	maxReport = 24 << 20
)

var (
	ErrInput       = errors.New("检测页面或路径无效")
	ErrBusy        = errors.New("当前已有检测任务")
	ErrUnavailable = errors.New("缺少隔离环境或检测程序")
	browserQueue   = newAuditQueue()
)

// Input 仅使用本次构建的页面和服务端配置的资源根。Path 是站内路径，不是检测 URL。
type Input struct {
	HTML        []byte
	Path        string
	Static      http.FileSystem
	StorageRoot string
	AssetRoot   string
	MediaBase   string
}

func validPath(p string) bool {
	return safepath.IsSameOriginPath(p) && !strings.ContainsAny(p, "%?#") &&
		(p == "/" || path.Clean(p) == strings.TrimSuffix(p, "/"))
}

func prepare(in *Input) (string, error) {
	if in.Path == "" {
		in.Path = "/"
	}
	u, err := url.ParseRequestURI(in.Path)
	if err != nil || len(in.Path) > 2048 || !strings.HasPrefix(in.Path, "/") ||
		strings.ContainsAny(in.Path, "?#") || strings.Contains(strings.ToLower(in.Path), "%2f") ||
		!validPath(u.Path) || len(in.HTML) == 0 || len(in.HTML) > maxHTML {
		return "", ErrInput
	}
	in.Path = u.Path
	if base := strings.TrimRight(in.MediaBase, "/"); base != "" {
		m, err := url.Parse(base)
		if err != nil || (m.Scheme != "http" && m.Scheme != "https") || m.Hostname() == "" || m.User != nil || strings.ContainsAny(base, "?#") {
			return "", ErrInput
		}
		// 上传基址来自服务端，代理不向原域发起连接。保留图片的相对键、查询和尺寸描述。
		prefix := []byte(base + "/")
		if bytes.Contains(in.HTML, prefix) {
			in.HTML = bytes.ReplaceAll(in.HTML, prefix, []byte(origin+"/storage/"))
			if len(in.HTML) > maxHTML {
				return "", ErrInput
			}
		}
	}
	return origin + u.EscapedPath(), nil
}

// Audit 将报告与交给浏览器的同一份 HTML 对照，返回定位到页面节点的诊断。
func Audit(ctx context.Context, in Input) (Report, error) {
	data, err := measure(ctx, &in)
	if err != nil {
		return Report{}, err
	}
	return Parse(data, in.HTML)
}

// Measure 返回原生移动端四分类报告，其中包含截图和页面片段，不应直接返回给前端。
func Measure(ctx context.Context, in Input) ([]byte, error) {
	return measure(ctx, &in)
}

func measure(ctx context.Context, in *Input) (data []byte, err error) {
	started := time.Now()
	err = browserQueue.acquire(ctx)
	entry := logger.Scene("publication").With("wait_ms", time.Since(started).Milliseconds())
	if err != nil {
		if errors.Is(err, ErrBusy) {
			entry.Warn("Lighthouse 等待超时或队列已满")
		}
		return nil, err
	}
	defer browserQueue.release()
	entry.Info("Lighthouse 检测开始")
	target, err := prepare(in)
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return nil, ErrUnavailable
	}
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	for _, name := range []string{"unshare", "ip", "setpriv", "node", "lighthouse", "socat"} {
		if _, err := exec.LookPath(name); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "gowp-lh-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if cleanup := os.RemoveAll(dir); cleanup != nil {
			err = errors.Join(err, fmt.Errorf("删除检测目录: %w", cleanup))
		}
	}()
	handler, err := newProxy(*in)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "proxy.sock"))
	if err != nil {
		return nil, fmt.Errorf("建立检测代理: %w", err)
	}
	server := &http.Server{Handler: handler, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, MaxHeaderBytes: 32 << 10}
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
		cancel()
	}()
	defer func() {
		err = errors.Join(err, server.Close())
		if serr := <-done; !errors.Is(serr, http.ErrServerClosed) {
			err = errors.Join(err, fmt.Errorf("检测代理退出: %w", serr))
		}
	}()
	// 独立网络中只启用回环。先丢弃命名空间能力，再启动桥接和浏览器。
	// --kill-child 与 PID 命名空间使退出和超时一并清理 CLI、Chrome 及其派生进程。
	// 脚本固定，页面路径只作为单独的 argv 传递，绝不参与 shell 解析。
	// chrome-launcher 在 Linux 的默认参数会关闭 setuid 沙箱，故显式列出浏览器参数。
	const chromeFlags = "--headless --no-first-run --no-default-browser-check --disable-sync " +
		"--disable-extensions --disable-component-update --disable-background-networking --disable-quic " +
		"--disable-gpu --proxy-server=http://127.0.0.1:18888 --proxy-bypass-list=<-loopback>"
	cmd := exec.CommandContext(ctx, "unshare", "--user", "--map-current-user", "--net", "--pid", "--fork", "--kill-child", "--mount-proc", "--keep-caps",
		"/bin/sh", "-ec", `ip link set lo up; exec setpriv --ambient-caps=-all --inh-caps=-all --bounding-set=-all --no-new-privs "$@"`, "isolate",
		"/bin/sh", "-ec", `socat TCP4-LISTEN:18888,bind=127.0.0.1,reuseaddr,fork,max-children=32 UNIX-CONNECT:proxy.sock & exec "$@"`, "bridge",
		"lighthouse", target, "--quiet", "--output=json", "--output-path=stdout", "--only-categories="+strings.Join(categoryIDs, ","), "--max-wait-for-load=15000",
		"--chrome-ignore-default-flags", "--chrome-flags="+chromeFlags)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH=" + os.Getenv("PATH"), "CHROME_PATH=" + chrome, "LANG=C.UTF-8"}
	cmd.WaitDelay = 2 * time.Second
	var out report
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("隔离检测失败: %w", err)
	}
	if !json.Valid(out.buf.Bytes()) {
		return nil, errors.New("Lighthouse 未返回有效报告")
	}
	return out.buf.Bytes(), nil
}

type report struct{ buf bytes.Buffer }

func (r *report) Write(p []byte) (int, error) {
	if len(p) > maxReport-r.buf.Len() {
		return 0, errors.New("检测报告过大")
	}
	return r.buf.Write(p)
}
