// Package referencetest 仅供显式注入的本地测试使用。应用不依赖此包，也不启动浏览器。
package referencetest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	json "go_wp/pkg/jsonx"
)

func isolatedBrowser(ctx context.Context, path string, run func(context.Context) ([]byte, error)) ([]byte, error) {
	home, err := os.MkdirTemp("", "ref-chrome-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(home)
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.NoInheritEnv,
		chromedp.Env("HOME="+home, "PATH=/usr/bin:/bin", "LANG=C.UTF-8"), chromedp.Headless,
		chromedp.Flag("no-sandbox", false), chromedp.Flag("remote-debugging-pipe", true),
		chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND"), chromedp.Flag("disable-quic", true),
		chromedp.Flag("proxy-bypass-list", "<-loopback>"), chromedp.ProxyServer("http://unreachable.invalid:9"),
		chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"),
		chromedp.Flag("js-flags", "--max-old-space-size=96"), chromedp.WindowSize(1440, 960))
	if path != "" {
		opts = append(opts, chromedp.ExecPath(path))
	}
	alloc, stop := chromedp.NewExecAllocator(ctx, opts...)
	defer stop()
	tab, closeTab := chromedp.NewContext(alloc)
	defer closeTab()
	if err := chromedp.Do(tab, chromedp.Navigate("data:text/html,%3Cbody%3E")); err != nil {
		return nil, err
	}
	return run(tab)
}

// Render 用测试机的 Chrome 走与本机扩展相同的离线取证协议。
func Render(ctx context.Context, source string, width, height, limit int) ([]byte, error) {
	path := os.Getenv("GOWP_CHROME")
	if path == "" {
		return nil, errors.New("测试需明确指定 GOWP_CHROME")
	}
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		return nil, errors.New("未找到测量脚本")
	}
	script, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "measure.js"))
	if err != nil {
		return nil, err
	}
	measureScript := "(" + string(script) + ")()"
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return isolatedBrowser(ctx, path, func(tab context.Context) ([]byte, error) {
		if _, e := chromedp.Call(tab, network.Enable, network.EnableParams{}); e != nil {
			return nil, e
		}
		block := true
		if _, e := chromedp.Call(tab, network.EmulateNetworkConditionsByRule, network.EmulateNetworkConditionsByRuleParams{BlockP2p: &block, MatchedNetworkConditions: []*network.Conditions{{Offline: true, DownloadThroughput: -1, UploadThroughput: -1}}}); e != nil {
			return nil, e
		}
		if err := chromedp.Do(tab, chromedp.EmulateViewport(int64(width), int64(height))); err != nil {
			return nil, err
		}
		tree, e := chromedp.Call(tab, page.GetFrameTree, cdp.Empty{})
		if e != nil || tree.FrameTree == nil || tree.FrameTree.Frame == nil {
			return nil, errors.New("隔离文档不可读")
		}
		id := tree.FrameTree.Frame.ID
		if _, e = chromedp.Call(tab, page.SetDocumentContent, page.SetDocumentContentParams{FrameID: id, HTML: source}); e != nil {
			return nil, e
		}
		world, e := chromedp.Call(tab, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{FrameID: id, WorldName: "layout-reader"})
		if e != nil || world.ExecutionContextID == 0 {
			return nil, errors.New("无法创建隔离读取上下文")
		}
		sample, e := chromedp.Run(tab, chromedp.Evaluate[json.RawMessage](measureScript, chromedp.EvalAwaitPromise, func(p *runtime.EvaluateParams) { p.ContextID = world.ExecutionContextID }))
		var meta struct {
			Height int `json:"height"`
		}
		if e != nil || json.Unmarshal(sample, &meta) != nil || meta.Height < height {
			return nil, errors.New("未能读取有效的可见页面区块")
		}
		capturedHeight := min(limit, meta.Height)
		full := true
		screen, e := chromedp.Call(tab, page.CaptureScreenshot, page.CaptureScreenshotParams{CaptureBeyondViewport: &full, Clip: &page.Viewport{Width: float64(width), Height: float64(capturedHeight), Scale: 1}})
		if e != nil || len(screen.Data) == 0 {
			return nil, errors.New("隔离页面截图失败")
		}
		return json.Marshal(map[string]any{"observation": sample, "png": screen.Data})
	})
}
