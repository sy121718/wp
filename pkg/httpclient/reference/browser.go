package reference

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"golang.org/x/net/html"

	"go_wp/pkg/httpclient"
)

// 最大并发独立于任务数。忙碌、超时、没有安全沙箱都只能退化到静态解析。
var slots = make(chan struct{}, 2)

//go:embed inspect.js
var inspectDOM string

func inspect(ctx context.Context, client *httpclient.Client, raw, path string) (*Outline, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	source, err := pageSource(ctx, client, raw)
	if err != nil {
		return nil, err
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
		snapshot, err := snapshotSource(ctx, client, raw, source)
		if err == nil {
			dynamic, err := renderOffline(ctx, path, snapshot)
			if err == nil && dynamic != nil && len(dynamic.Headings)+len(dynamic.Sections)+len(dynamic.Actions)+len(dynamic.Excerpts) > 0 {
				dynamic.Mode = "browser"
				dynamic.Limit = "离线渲染，仅取同源静态样式和脚本。接口、跨域资源和跳转已禁用，外观与交互可能不完整。"
				return dynamic, nil
			}
		}
	default:
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	out, err := parseOutline(bytes.NewReader(source))
	if err != nil {
		return nil, err
	}
	out.Mode = "static"
	out.Limit = "隔离浏览器不可用或没有可见结果，仅提取静态结构。无法核实交互和样式，请补充截图。"
	return out, nil
}

var assetPath = regexp.MustCompile(`^/[A-Za-z0-9_./-]{1,384}\.(?:js|css)$`)

// 只重放文档里显式声明的同源静态文件。脚本无法向此通道提交请求。
func snapshotSource(ctx context.Context, client *httpclient.Client, raw string, source []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	base, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(bytes.NewReader(source))
	if err != nil {
		return "", err
	}
	remaining, requests := 1<<20, 0
	nodes := 0
	for n := range doc.Descendants() {
		nodes++
		if nodes > 20000 {
			return "", errors.New("页面节点超限")
		}
		if n.Type != html.ElementNode || (n.Data != "script" && n.Data != "link") {
			continue
		}
		var src, rel string
		for _, attr := range n.Attr {
			switch attr.Key {
			case "src":
				if n.Data == "script" {
					src = attr.Val
				}
			case "href":
				if n.Data == "link" {
					src = attr.Val
				}
			case "rel":
				rel = attr.Val
			}
		}
		css := n.Data == "link"
		if src == "" || (css && !strings.EqualFold(rel, "stylesheet")) || requests >= 6 || remaining <= 0 {
			continue
		}
		u, err := base.Parse(src)
		if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, base.Host) || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !assetPath.MatchString(u.EscapedPath()) || css != strings.HasSuffix(u.Path, ".css") {
			continue
		}
		requests++
		code, err := readAsset(ctx, client, u.String(), css, remaining)
		if err != nil {
			continue
		}
		remaining -= len(code)
		if css {
			n.Data = "style"
		}
		n.Attr = nil
		for n.FirstChild != nil {
			n.RemoveChild(n.FirstChild)
		}
		n.AppendChild(&html.Node{Type: html.TextNode, Data: code})
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func readAsset(ctx context.Context, client *httpclient.Client, raw string, css bool, remaining int) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(ctx, req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	typ, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || res.StatusCode != 200 || (css && typ != "text/css") || (!css && typ != "text/javascript" && typ != "application/javascript") {
		return "", errors.New("静态资源类型或状态异常")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, int64(remaining)+1))
	if err != nil || len(data) > remaining || !utf8.Valid(data) {
		return "", errors.New("静态资源无效")
	}
	return string(data), nil
}

func renderOffline(parent context.Context, path, source string) (*Outline, error) {
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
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
	// 先装入空沙箱。站点隔离启用时子帧有自己的网络上下文，必须单独附着。
	const frameScript = `new Promise(resolve=>{const f=document.createElement('iframe');f.sandbox='allow-scripts';f.width='390';f.height='900';f.onload=()=>resolve(true);f.srcdoc='<body></body>';document.body.appendChild(f)})`
	if _, err := chromedp.Run(tab, chromedp.Evaluate[bool](frameScript, chromedp.EvalAwaitPromise)); err != nil {
		return nil, err
	}
	outer := tab
	frames, err := chromedp.Targets(tab)
	if err != nil {
		return nil, err
	}
	for _, info := range frames {
		if info.Type == "iframe" && info.URL == "about:srcdoc" {
			child, closeChild := chromedp.NewContext(tab, chromedp.WithTargetID(info.TargetID))
			defer closeChild()
			tab = child
			break
		}
	}
	tree, err := chromedp.Call(tab, page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return nil, err
	}
	root := tree.FrameTree
	if root != nil && len(root.ChildFrames) == 1 {
		root = root.ChildFrames[0]
	}
	if root == nil || root.Frame == nil || root.Frame.URL != "about:srcdoc" {
		return nil, errors.New("快照文档不可读")
	}
	if _, err := chromedp.Call(tab, network.Enable, network.EnableParams{}); err != nil {
		return nil, err
	}
	block := true
	if _, err := chromedp.Call(tab, network.EmulateNetworkConditionsByRule, network.EmulateNetworkConditionsByRuleParams{BlockP2p: &block, MatchedNetworkConditions: []*network.Conditions{{Offline: true, DownloadThroughput: -1, UploadThroughput: -1}}}); err != nil {
		return nil, err
	}
	// 数据以文档入参传递，不拼入求值脚本。禁止表单、子帧、联网、插件和外部资源。
	const csp = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; form-action 'none'; base-uri 'none'; frame-src 'none'; connect-src 'none'">`
	if _, err := chromedp.Call(tab, page.SetDocumentContent, page.SetDocumentContentParams{FrameID: root.Frame.ID, HTML: "<!doctype html>" + csp + source}); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(280 * time.Millisecond):
	}
	world, err := chromedp.Call(tab, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{FrameID: root.Frame.ID, WorldName: "snapshot-reader"})
	if err != nil {
		return nil, err
	}
	if world.ExecutionContextID == 0 {
		return nil, errors.New("无法创建隔离读取上下文")
	}
	sample := chromedp.Evaluate[*Outline](inspectDOM, chromedp.EvalAwaitPromise, func(p *runtime.EvaluateParams) { p.ContextID = world.ExecutionContextID })
	mobile, err := chromedp.Run(tab, sample)
	if err != nil || mobile == nil {
		return nil, errors.New("窄屏布局采样失败")
	}
	const desktop = `new Promise(resolve=>{document.querySelector('iframe').width='1380';setTimeout(()=>resolve(true),120)})`
	if _, err := chromedp.Run(outer, chromedp.Evaluate[bool](desktop, chromedp.EvalAwaitPromise)); err != nil {
		return nil, err
	}
	result, err := chromedp.Run(tab, sample)
	if err == nil && result != nil {
		result.MobileLayout = mobile.Layout
	}
	return result, err
}
