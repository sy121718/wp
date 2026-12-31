// ui-showcase：独立离线公共 UI 设计系统与微交互展示页（默认仅监听 127.0.0.1，零数据库、零生产路由）。
package main

import (
	"bytes"
	"embed"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
	engine "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

//go:embed all:templates
var showcaseFS embed.FS

type mergedFS struct{ layers []fs.FS }

func (m mergedFS) Open(name string) (fs.File, error) {
	clean := strings.TrimPrefix(name, "/")
	for _, layer := range m.layers {
		if f, err := layer.Open(clean); err == nil {
			return f, nil
		}
	}
	return nil, fs.ErrNotExist
}

type fsLoader struct{ fsys fs.FS }

func (l fsLoader) Open(name string) (io.ReadCloser, error) {
	return l.fsys.Open(strings.TrimPrefix(name, "/"))
}

func (l fsLoader) Exists(name string) bool {
	f, err := l.Open(name)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18080", "监听地址（默认仅回环）")
	allowNonLoopback := flag.Bool("allow-non-loopback", false, "显式允许非回环监听")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatalf("无效监听地址 %q: %v", *addr, err)
	}
	ip := net.ParseIP(host)
	isLoopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	if !isLoopback && !*allowNonLoopback {
		log.Fatalf("默认仅允许监听回环地址（收到 %q）；如需局域网访问请显式传 -allow-non-loopback", *addr)
	}

	handler, err := newShowcaseHandler()
	if err != nil {
		log.Fatalf("初始化展示页失败: %v", err)
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Fprintf(os.Stdout, "go_wp UI Showcase (offline dev only): http://%s/\n", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务异常退出: %v", err)
	}
}

func newShowcaseHandler() (http.Handler, error) {
	sub, err := fs.Sub(showcaseFS, "templates")
	if err != nil {
		return nil, err
	}
	staticFS, err := templates.EmbeddedStaticFS()
	if err != nil {
		return nil, err
	}
	jsVer := templates.StaticJSVersion()
	set := viewjet.NewJetSetFromLoader(fsLoader{fsys: mergedFS{layers: []fs.FS{sub, ui.TemplatesFS()}}})

	var writeHits atomic.Int64
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(staticFS)))
	mux.HandleFunc("GET /showcase-assets/showcase.css", serveEmbedded(sub, "showcase.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /showcase-assets/showcase.js", serveEmbedded(sub, "showcase.js", "application/javascript; charset=utf-8"))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		lang := q.Get("lang")
		if lang != "en-US" {
			lang = "zh-CN"
		}
		theme := q.Get("theme")
		if theme != "dark" {
			theme = "light"
		}
		palette := q.Get("palette")
		switch palette {
		case "olive", "cobalt", "amber", "violet":
		default:
			palette = "mono"
		}
		motion := q.Get("motion")
		if motion != "reduce" {
			motion = "auto"
		}
		search := strings.TrimSpace(q.Get("q"))
		cat := strings.TrimSpace(q.Get("cat"))
		if cat == "" {
			cat = "all"
		}
		beh := strings.TrimSpace(q.Get("beh"))
		if beh == "" {
			beh = "all"
		}
		itemID := strings.TrimSpace(q.Get("item"))

		tr := makeTranslator(lang)
		vars := make(engine.VarMap)
		vars.Set("t", tr)
		vars.Set("lang", lang)
		vars.Set("csrf_token", "showcase-csrf-token")
		vars.Set("canAccess", func(string, string) bool { return true })
		vars.Set("resource", func(u, method string) *view.Resource {
			if method != http.MethodPost || strings.Contains(u, "denied") {
				return nil
			}
			return &view.Resource{URL: u, Title: u}
		})

		items := make([]renderedItem, 0, len(catalog))
		for _, spec := range catalog {
			if itemID != "" && spec.ID != itemID {
				continue
			}
			if cat != "all" && spec.Category != cat {
				continue
			}
			if beh != "all" && !containsStr(spec.Behaviors, beh) {
				continue
			}
			if search != "" && !matchesSearch(spec, search, lang) {
				continue
			}
			raw, err := fs.ReadFile(sub, spec.Template)
			if err != nil {
				http.Error(w, "读取演示模板失败: "+err.Error(), http.StatusInternalServerError)
				return
			}
			tpl, err := set.GetTemplate(spec.Template)
			if err != nil {
				http.Error(w, "编译演示模板失败 ("+spec.Template+"): "+err.Error(), http.StatusInternalServerError)
				return
			}
			var buf bytes.Buffer
			if err := tpl.Execute(&buf, vars, demoData(lang)); err != nil {
				http.Error(w, "渲染演示模板失败 ("+spec.Template+"): "+err.Error(), http.StatusInternalServerError)
				return
			}
			title := spec.TitleZH
			summary := spec.SummaryZH
			composed := spec.ComposedZH
			keyboard := spec.KeyboardZH
			if lang == "en-US" {
				title = spec.TitleEN
				summary = spec.SummaryEN
				composed = spec.ComposedEN
				keyboard = spec.KeyboardEN
			}
			items = append(items, renderedItem{
				ID:        spec.ID,
				Category:  spec.Category,
				Behaviors: strings.Join(spec.Behaviors, ", "),
				Title:     title,
				Summary:   summary,
				HTML:      buf.String(),
				Minimal:   spec.Minimal,
				Source:    strings.TrimSpace(string(raw)),
				Composed:  composed,
				States:    strings.Join(spec.States, " · "),
				Attrs:     strings.Join(spec.Attrs, ", "),
				Keyboard:  keyboard,
				Assets:    strings.Join(spec.Assets, ", "),
				TestRef:   spec.TestRef,
			})
		}

		pageTpl, err := set.GetTemplate("showcase.html")
		if err != nil {
			http.Error(w, "编译展示页壳失败: "+err.Error(), http.StatusInternalServerError)
			return
		}
		data := map[string]any{
			"Lang":       lang,
			"Theme":      theme,
			"Palette":    palette,
			"Motion":     motion,
			"Query":      search,
			"Category":   cat,
			"Behavior":   beh,
			"ItemID":     itemID,
			"TotalCount": len(catalog),
			"ShownCount": len(items),
			"Items":      items,
			"Categories": categoriesFor(lang),
			"Behaviors":  behaviorsFor(lang),
			"jsVer":      jsVer,
			"IsEN":       lang == "en-US",
			"IsDark":     theme == "dark",
			"IsReduced":  motion == "reduce",
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := pageTpl.Execute(w, vars, data); err != nil {
			http.Error(w, "渲染展示页失败: "+err.Error(), http.StatusInternalServerError)
		}
	})

	// 远程抽屉演示片段（仅内存，零业务写入）。
	mux.HandleFunc("GET /showcase/drawer-demo", func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("lang")
		if lang != "en-US" {
			lang = "zh-CN"
		}
		vars := make(engine.VarMap)
		vars.Set("t", makeTranslator(lang))
		vars.Set("lang", lang)
		vars.Set("csrf_token", "showcase-csrf-token")
		vars.Set("canAccess", func(string, string) bool { return true })
		tpl, err := set.GetTemplate("drawer_demo.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = tpl.Execute(w, vars, map[string]any{"Lang": lang})
	})

	// 模拟写端点（支持 ok / 403 / field-error，遵循 Action 协议 X-UI-Action: 1）。
	mux.HandleFunc("POST /showcase/mock-write", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		hit := writeHits.Add(1)
		lang := r.PostFormValue("lang")
		if lang == "" {
			lang = r.URL.Query().Get("lang")
		}
		isEN := lang == "en-US"
		mode := r.PostFormValue("mode")
		if mode == "" {
			mode = r.URL.Query().Get("mode")
		}
		if d, err := strconv.Atoi(r.PostFormValue("delayMs")); err == nil && d > 0 && d <= 2000 {
			time.Sleep(time.Duration(d) * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		switch mode {
		case "403":
			msg := "模拟 403：无权保存，当前输入已保留"
			if isEN {
				msg = "Simulated 403: forbidden, current input preserved"
			}
			w.WriteHeader(http.StatusForbidden)
			_ = json.MarshalWrite(w, map[string]any{"code": 403, "message": msg})
		case "field-error":
			msg := "模拟校验失败，请修正标红字段"
			fieldMsg := "标题至少需要 4 个字符"
			if isEN {
				msg = "Simulated validation error, please check highlighted fields"
				fieldMsg = "Title must be at least 4 characters"
			}
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.MarshalWrite(w, map[string]any{
				"code":    422,
				"message": msg,
				"data": map[string]any{
					"fields": map[string]string{
						"title": fieldMsg,
					},
				},
			})
		default:
			msg := fmt.Sprintf("模拟保存成功（第 %d 次请求，未写入数据库）", hit)
			if isEN {
				msg = fmt.Sprintf("Simulated save succeeded (request #%d, no DB write)", hit)
			}
			w.WriteHeader(http.StatusOK)
			_ = json.MarshalWrite(w, map[string]any{"code": 200, "message": msg})
		}
	})

	// 模拟开关异步端点（供场景④演示等待、成功、失败回滚与迟到响应）。
	mux.HandleFunc("POST /showcase/switch-demo", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		isEN := r.PostFormValue("lang") == "en-US" || r.URL.Query().Get("lang") == "en-US"
		delayMs, _ := strconv.Atoi(r.PostFormValue("delayMs"))
		if delayMs > 0 && delayMs <= 2000 {
			time.Sleep(time.Duration(delayMs) * time.Millisecond)
		}
		fail := r.PostFormValue("fail") == "1"
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if fail {
			msg := "模拟状态冲突，已回滚"
			if isEN {
				msg = "Simulated conflict, rolled back"
			}
			w.WriteHeader(http.StatusConflict)
			_ = json.MarshalWrite(w, map[string]any{"code": 409, "message": msg})
			return
		}
		msg := "模拟切换成功"
		if isEN {
			msg = "Simulated switch succeeded"
		}
		_ = json.MarshalWrite(w, map[string]any{"code": 200, "message": msg})
	})

	// 模拟上传端点（供第四期 B 组上传队列演示，严格流式 MultipartReader 读取、零落盘、零数据库、5 MiB 上限）。
	const showcaseUploadMaxBytes int64 = 5 << 20
	const showcaseUploadMaxBody int64 = showcaseUploadMaxBytes + (64 << 10)
	writeUploadJSON := func(w http.ResponseWriter, status int, msg string, data any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		payload := map[string]any{"code": status, "message": msg}
		if data != nil {
			payload["data"] = data
		}
		_ = json.MarshalWrite(w, payload)
	}
	mux.HandleFunc("POST /showcase/mock-upload", func(w http.ResponseWriter, r *http.Request) {
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = r.Header.Get("X-Showcase-Mode")
		}
		if mode == "slow" {
			select {
			case <-time.After(1200 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		if r.Body == nil {
			writeUploadJSON(w, http.StatusBadRequest, "Empty upload body", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, showcaseUploadMaxBody)
		mr, err := r.MultipartReader()
		if err != nil {
			writeUploadJSON(w, http.StatusUnsupportedMediaType, "Expected multipart/form-data", nil)
			return
		}
		var fileName string
		var fileSize int64
		var gotFile bool
		for {
			part, perr := mr.NextPart()
			if perr == io.EOF {
				break
			}
			if perr != nil {
				var maxErr *http.MaxBytesError
				if strings.Contains(perr.Error(), "request body too large") || maxErr != nil {
					writeUploadJSON(w, http.StatusRequestEntityTooLarge, "File exceeds 5 MiB limit", nil)
					return
				}
				writeUploadJSON(w, http.StatusBadRequest, "Invalid multipart stream", nil)
				return
			}
			field := part.FormName()
			if field != "file" {
				_ = part.Close()
				writeUploadJSON(w, http.StatusBadRequest, "Unexpected field: "+field, nil)
				return
			}
			if part.FileName() == "" {
				_ = part.Close()
				writeUploadJSON(w, http.StatusBadRequest, "Missing file part", nil)
				return
			}
			if gotFile {
				_ = part.Close()
				writeUploadJSON(w, http.StatusBadRequest, "Only one file per request is supported", nil)
				return
			}
			// 流式计数并丢弃内容，绝不落临时文件；超过 5 MiB 立即拒绝。
			n, cerr := io.Copy(io.Discard, io.LimitReader(part, showcaseUploadMaxBytes+1))
			_ = part.Close()
			if cerr != nil {
				writeUploadJSON(w, http.StatusBadRequest, "Failed reading file stream", nil)
				return
			}
			if n > showcaseUploadMaxBytes {
				writeUploadJSON(w, http.StatusRequestEntityTooLarge, "File exceeds 5 MiB limit", nil)
				return
			}
			fileName = part.FileName()
			fileSize = n
			gotFile = true
		}
		if !gotFile {
			writeUploadJSON(w, http.StatusBadRequest, "Missing file field", nil)
			return
		}
		if mode == "fail" {
			writeUploadJSON(w, http.StatusUnprocessableEntity, "Simulated upload rejected (mock)", nil)
			return
		}
		writeUploadJSON(w, http.StatusOK, "Simulated upload succeeded", map[string]any{"name": fileName, "size": fileSize})
	})

	mux.HandleFunc("GET /showcase/hits", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.MarshalWrite(w, map[string]any{"hits": writeHits.Load()})
	})

	// 模拟 AI 工作台 SSE 结构化时间线端点（仅内存逐帧演示，零外部调用）。
	mux.HandleFunc("GET /showcase/mock-sse-timeline", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		isEN := r.URL.Query().Get("lang") == "en-US"
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		step1Title := "扫描页面区块与静态资产引用"
		toolSummary := "检查 12 个区块引用"
		delta1 := "✓ 首页与商品详情页资源完整\n"
		delta2 := "✓ 主题浅色兜底令牌校验通过"
		doneSummary := "共核验 12 个区块，耗时 160ms"
		if isEN {
			step1Title = "Scanning page blocks and static asset references"
			toolSummary = "Checked 12 block references"
			delta1 = "✓ Home and product detail assets verified\n"
			delta2 = "✓ Theme light-mode token fallbacks verified"
			doneSummary = "12 blocks verified in 160ms"
		}

		frames := []map[string]any{
			{"type": "step", "id": "scan", "title": step1Title, "status": "running", "meta": "running"},
			{"type": "tool", "id": "t-scan", "stepId": "scan", "name": "verify_block_assets", "summary": toolSummary, "detail": `{"checked":12,"drift":0}`},
			{"type": "delta", "stepId": "scan", "text": delta1},
			{"type": "delta", "stepId": "scan", "text": delta2},
			{"type": "step", "id": "scan", "title": step1Title, "status": "done", "meta": "160ms"},
			{"type": "done", "summary": doneSummary},
		}
		for _, frame := range frames {
			select {
			case <-r.Context().Done():
				return
			default:
			}
			b, err := json.Marshal(frame)
			if err != nil {
				return
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
			time.Sleep(45 * time.Millisecond)
		}
	})

	return mux, nil
}

func serveEmbedded(fsys fs.FS, name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			http.NotFound(w, nil)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(b)
	}
}

func demoData(lang string) map[string]any {
	pg := pagination.NewPage(1, 10, 42)
	rows := []map[string]any{
		{"ID": "r1", "Name": "根分类 · 站点设置", "Depth": 0, "Expanded": true, "Locked": false},
		{"ID": "r2", "Name": "子分类 · 外观与主题", "Depth": 1, "Expanded": true, "Locked": false},
		{"ID": "r3", "Name": "子分类 · 锁定系统项", "Depth": 1, "Expanded": true, "Locked": true},
		{"ID": "r4", "Name": "根分类 · 内容管理", "Depth": 0, "Expanded": false, "Locked": false},
		{"ID": "r5", "Name": "子分类 · 默认折叠项", "Depth": 1, "Expanded": true, "Locked": false},
	}
	sortRows := []map[string]any{
		{"ID": "p1", "Name": "白瓷功夫茶杯", "PriceRaw": "59", "PriceText": "¥59.00", "Stock": "120", "SKU": "CUP-059"},
		{"ID": "p2", "Name": "胡桃木茶盘", "PriceRaw": "268", "PriceText": "¥268.00", "Stock": "18", "SKU": "TRAY-268"},
		{"ID": "p3", "Name": "锤纹玻璃公道杯", "PriceRaw": "128", "PriceText": "¥128.00", "Stock": "46", "SKU": "JUG-128"},
	}
	treeNodes := []map[string]any{
		{"Value": "home", "Parent": "", "Label": "家居器皿", "Display": "家居器皿"},
		{"Value": "tea", "Parent": "home", "Label": "茶具系列", "Display": "　├ 茶具系列"},
		{"Value": "tea-cup", "Parent": "tea", "Label": "功夫茶杯", "Display": "　　├ 功夫茶杯"},
		{"Value": "tea-pot", "Parent": "tea", "Label": "紫砂茶壶", "Display": "　　└ 紫砂茶壶"},
		{"Value": "coffee", "Parent": "home", "Label": "手冲咖啡", "Display": "　└ 手冲咖啡"},
		{"Value": "coffee-drip", "Parent": "coffee", "Label": "滤杯与分享壶", "Display": "　　└ 滤杯与分享壶"},
	}
	regionNodes := []map[string]any{
		{"Value": "cn-east", "Parent": "", "Label": "华东大区", "Display": "华东大区"},
		{"Value": "cn-zj", "Parent": "cn-east", "Label": "浙江省", "Display": "　├ 浙江省"},
		{"Value": "cn-zj-hz", "Parent": "cn-zj", "Label": "杭州仓", "Display": "　　├ 杭州仓"},
		{"Value": "cn-zj-nb", "Parent": "cn-zj", "Label": "宁波仓", "Display": "　　└ 宁波仓"},
		{"Value": "cn-sh", "Parent": "cn-east", "Label": "上海市", "Display": "　└ 上海市"},
		{"Value": "cn-sh-pd", "Parent": "cn-sh", "Label": "浦东保税仓", "Display": "　　└ 浦东保税仓"},
	}
	sortableNavs := []map[string]any{
		{"ID": "nav-home", "Title": "首页精选", "Path": "/"},
		{"ID": "nav-shop", "Title": "全部商品", "Path": "/collections/all"},
		{"ID": "nav-story", "Title": "品牌故事", "Path": "/pages/story"},
		{"ID": "nav-faq", "Title": "常见问题", "Path": "/pages/faq"},
	}
	if lang == "en-US" {
		rows = []map[string]any{
			{"ID": "r1", "Name": "Root · Site Settings", "Depth": 0, "Expanded": true, "Locked": false},
			{"ID": "r2", "Name": "Child · Appearance & Theme", "Depth": 1, "Expanded": true, "Locked": false},
			{"ID": "r3", "Name": "Child · Locked System Item", "Depth": 1, "Expanded": true, "Locked": true},
			{"ID": "r4", "Name": "Root · Content", "Depth": 0, "Expanded": false, "Locked": false},
			{"ID": "r5", "Name": "Child · Collapsed by Default", "Depth": 1, "Expanded": true, "Locked": false},
		}
		sortRows = []map[string]any{
			{"ID": "p1", "Name": "Porcelain Tea Cup", "PriceRaw": "59", "PriceText": "$59.00", "Stock": "120", "SKU": "CUP-059"},
			{"ID": "p2", "Name": "Walnut Tea Tray", "PriceRaw": "268", "PriceText": "$268.00", "Stock": "18", "SKU": "TRAY-268"},
			{"ID": "p3", "Name": "Glass Fair Cup", "PriceRaw": "128", "PriceText": "$128.00", "Stock": "46", "SKU": "JUG-128"},
		}
		treeNodes = []map[string]any{
			{"Value": "home", "Parent": "", "Label": "Homeware", "Display": "Homeware"},
			{"Value": "tea", "Parent": "home", "Label": "Teaware", "Display": "  |- Teaware"},
			{"Value": "tea-cup", "Parent": "tea", "Label": "Tea Cups", "Display": "    |- Tea Cups"},
			{"Value": "tea-pot", "Parent": "tea", "Label": "Clay Teapots", "Display": "    `- Clay Teapots"},
			{"Value": "coffee", "Parent": "home", "Label": "Pour-Over Coffee", "Display": "  `- Pour-Over Coffee"},
			{"Value": "coffee-drip", "Parent": "coffee", "Label": "Drippers & Servers", "Display": "    `- Drippers & Servers"},
		}
		regionNodes = []map[string]any{
			{"Value": "cn-east", "Parent": "", "Label": "East Region", "Display": "East Region"},
			{"Value": "cn-zj", "Parent": "cn-east", "Label": "Zhejiang", "Display": "  |- Zhejiang"},
			{"Value": "cn-zj-hz", "Parent": "cn-zj", "Label": "Hangzhou Hub", "Display": "    |- Hangzhou Hub"},
			{"Value": "cn-zj-nb", "Parent": "cn-zj", "Label": "Ningbo Hub", "Display": "    `- Ningbo Hub"},
			{"Value": "cn-sh", "Parent": "cn-east", "Label": "Shanghai", "Display": "  `- Shanghai"},
			{"Value": "cn-sh-pd", "Parent": "cn-sh", "Label": "Pudong Bonded", "Display": "    `- Pudong Bonded"},
		}
		sortableNavs = []map[string]any{
			{"ID": "nav-home", "Title": "Featured Home", "Path": "/"},
			{"ID": "nav-shop", "Title": "All Products", "Path": "/collections/all"},
			{"ID": "nav-story", "Title": "Our Story", "Path": "/pages/story"},
			{"ID": "nav-faq", "Title": "Support FAQ", "Path": "/pages/faq"},
		}
	}
	return map[string]any{
		"Lang":         lang,
		"Pagination":   pg,
		"ReqPath":      "/",
		"Rows":         rows,
		"SortRows":     sortRows,
		"TreeNodes":    treeNodes,
		"RegionNodes":  regionNodes,
		"SortableNavs": sortableNavs,
	}
}

func makeTranslator(lang string) func(key, fallback string, args ...any) string {
	en := map[string]string{
		"uiActionCancel":  "Cancel",
		"uiActionSave":    "Save",
		"uiColActions":    "Actions",
		"uiSelectAllRows": "Select all",
		"uiSelectListRow": "Select row",
		"uiBulkSelected":  "{n} selected",
		"wbActionClose":   "Close",
		"uiFilterHint":    "Pick date range",
		"uiFilterSep":     "to",
		"uiFilterClear":   "Clear",
		"uiRangeToday":    "Today",
		"uiRangePrevDay":  "Yesterday",
		"uiRangeWeek":     "This week",
		"uiRangeMonth":    "This month",
		"uiRangePrevMon":  "Last month",
		"uiRangeHalfYear": "Last 6 months",
		"uiRangeYear":     "This year",
		"uiFilterReset":   "Reset",
		"uiFilterFrom":    "Start date",
		"uiFilterTo":      "End date",
		"discOn":          "Active",
		"discOff":         "Paused",
		"uiDefault":       "Default",
		"pagerLabel":      "Pagination",
		"pagerPageInfo":   "Total %s, showing %s–%s",
		"pagerPrevPage":   "Previous",
		"pagerNextPage":   "Next",

		"scTierCompact":       "Compact 28px",
		"scTierDefault":       "Default 36px",
		"scTierLarge":         "Large 42px",
		"scPrimaryBtn":        "Primary",
		"scCompactInput":      "Compact input",
		"scDefaultInput":      "Default input",
		"scLargeInput":        "Large input",
		"scCompactSelect":     "Compact select",
		"scDefaultSelect":     "Default select",
		"scLargeSelect":       "Large select",
		"scOptA":              "Option A",
		"scOptB":              "Option B",
		"scAlignStepper":      "Aligned stepper",
		"scDateFrom":          "Start date",
		"scDateTo":            "End date",
		"scBtnDefault":        "Default",
		"scBtnPrimary":        "Primary",
		"scBtnSecondary":      "Secondary",
		"scBtnGhost":          "Ghost",
		"scBtnDanger":         "Danger",
		"scBtnAddAria":        "Add",
		"scBtnSm":             "Compact sm",
		"scBtnMd":             "Default md",
		"scBtnLg":             "Large lg",
		"scBtnDisabled":       "Disabled",
		"scBtnBusy":           "Saving…",
		"scInpTitle":          "Site title",
		"scInpTitleVal":       "go_wp Demo Site",
		"scInpTitleHelp":      "Shown in browser title bar and header",
		"scInpSlug":           "Readonly slug",
		"scInpLocked":         "Disabled field",
		"scInpLockedVal":      "Not editable",
		"scInpDomain":         "Invalid domain",
		"scInpDomainErr":      "Enter a valid domain without spaces",
		"scInpDesc":           "Description",
		"scInpDescHelp":       "Textarea preserves native resize and Enter newline",
		"scInpDescVal":        "Offline shared design system sample text.",
		"scSelCompact":        "Compact native select",
		"scSelCompactOpt":     "Compact (28px)",
		"scSelSm":             "Legacy sm select",
		"scSelSmOpt":          "Topbar sm (36px)",
		"scSelMd":             "Default native select",
		"scSelMdOpt":          "Default md (36px)",
		"scSelLg":             "Large native select",
		"scSelLgOpt":          "Large lg (42px)",
		"scSelOpt2":           "Option 2",
		"scSelDisabled":       "Disabled native select",
		"scSelDisabledOpt":    "Disabled option",
		"scSelInvalid":        "Invalid native select",
		"scSelInvalidOpt":     "Invalid selection",
		"scSelEnhanced":       "Enhanced searchable select",
		"scSelCityHZ":         "Hangzhou",
		"scSelCitySH":         "Shanghai",
		"scSelCityBJ":         "Beijing",
		"scSelCitySZ":         "Shenzhen",
		"scSelCitySG":         "Singapore",
		"scChkUnchecked":      "Unchecked",
		"scChkChecked":        "Checked",
		"scChkDisabled":       "Disabled",
		"scChkInvalid":        "Invalid required box",
		"scRadioGroupAria":    "Release channel",
		"scRadioStable":       "Stable",
		"scRadioCanary":       "Canary",
		"scRadioLegacy":       "Disabled",
		"scSwOff":             "Off by default",
		"scSwOn":              "Enabled",
		"scSwDisOff":          "Disabled off",
		"scSwDisOn":           "Disabled on",
		"scBadgeSuccess":      "Success / Published",
		"scBadgeWarning":      "Warning / Pending",
		"scBadgeDanger":       "Danger / Failed",
		"scBadgeInfo":         "Info / Draft",
		"scBadgeMute":         "Neutral / Inactive",
		"scBadgeActive":       "Active",
		"scLoading":           "Loading",
		"scSpinnerHint":       "Static dashed ring under reduced motion",
		"scAlertTitle":        "Alert sample",
		"scAlertBody":         "Semantic state uses both text and border color, never color alone.",
		"scOpenModal":         "Open Dialog",
		"scOpenRemoteDrawer":  "Open remote Drawer",
		"scRemoteDrawerTitle": "Remote Drawer (dirty guard)",
		"scOpenLocalDrawer":   "Open local Drawer",
		"scLocalDrawerTitle":  "Local Drawer",
		"scMenuLabel":         "Dropdown menu",
		"scMenuEdit":          "Edit item",
		"scMenuDisabled":      "Disabled (skipped by arrows)",
		"scMenuDanger":        "Danger link",
		"scPopoverLabel":      "Popover info",
		"scPopoverTitle":      "Metric note",
		"scPopoverBody":       "Top-Layer popover escapes overflow:hidden; Esc closes and restores focus.",
		"scTooltipTrigger":    "Tooltip trigger",
		"scTooltipText":       "Tooltip: visible on hover or keyboard focus, Esc closes",
		"scTooltipDesc":       "Shows hint on hover or keyboard focus",
		"scToastOkBtn":        "Toast success",
		"scToastOkMsg":        "Draft saved (simulated)",
		"scToastErrBtn":       "Toast error",
		"scToastErrMsg":       "Network error, please retry (simulated)",
		"scTabOverview":       "Overview",
		"scTabProps":          "Props",
		"scTabKeyboard":       "Keyboard",
		"scTabOverviewBody":   "Tabs switch via ArrowLeft/Right/Home/End with native tablist/tab/tabpanel roles.",
		"scTabPropsBody":      "Each panel wires aria-labelledby and aria-controls automatically.",
		"scTabKeyboardBody":   "Tab leaves the tablist straight into focusable content inside the active panel.",
		"scModalTitle":        "Standard Dialog",
		"scModalBody":         "Focuses first control on open; Esc closes only the topmost layer and restores focus.",
		"scModalMenu":         "Menu in dialog",
		"scModalMenuAct":      "Dialog action",
		"scModalMenuDis":      "Disabled dialog item",
		"scModalClose":        "Close",
		"scModalOk":           "Confirm",
		"scNestedModalTitle":  "Nested Dialog in Drawer",
		"scNestedModalBody":   "First Esc closes this dialog; second Esc closes the drawer below.",
		"scNestedModalBack":   "Back to drawer",
		"scLocalTitle":        "Local drawer name",
		"scLocalTitleVal":     "Initial name",
		"scLocalOpenModal":    "Open nested Dialog",
		"scDrwTitle":          "Drawer title",
		"scDrwTitleVal":       "Sample title",
		"scDrwMode":           "Mock response",
		"scDrwHint":           "Remote drawer fragment (loopback mock, zero DB writes).",
		"scDrwOpenModal":      "Open modal inside drawer",
		"scWriteTitle":        "Title",
		"scWriteTitleVal":     "Sample item",
		"scWriteMode":         "Mock response",
		"scModeOk":            "200 OK (single submit)",
		"scMode403":           "403 Forbidden (keep input)",
		"scMode422":           "422 Field error",
		"scWriteSave":         "Submit demo",
		"scConfirmBtn":        "Trigger cancel confirm",
		"scConfirmMsg":        "Run demo action? (Cancel submits nothing)",
		"scEmptyTitle":        "No matching demo records",
		"scDetailsSummary":    "Native <details>/<summary> collapse (zero JS)",
		"scDetailsBody":       "Avoid extra collapse scripts when native disclosure suffices.",
		"scSplitPrimary":      "Publish site",
		"scSplitToggleAria":   "More publish actions",
		"scSplitDraft":        "Save draft only",
		"scSplitSchedule":     "Schedule (no permission)",
		"scSplitLogLink":      "View publish log",
		"scSplitSingle":       "Primary only (reduced perms)",
		"scSplitEmpty":        "Empty menu auto-collapse",
		"scSplitReady":        "Ready: primary and menu are independent; disabled items are skipped.",
		"scNumLabel":          "Threshold (step 0.5, 0–100):",
		"scNumAria":           "Numeric threshold",
		"scResetLabel":        "Reset default",
		"scResetAria":         "Reset to default 42",
		"scVernierLabel":      "Vernier range:",
		"scVernierAria":       "Vernier ratio",
		"scNumHint":           "Esc or pointercancel during drag restores the start value without firing change; input supports Arrow keys and arithmetic + Enter.",
		"scBulkSubmit":        "Submit external bulk form",
		"scTreeExpandAll":     "Expand all",
		"scTreeCollapseAll":   "Collapse all",
		"scTreeTableAria":     "Tree table bulk selection sample",
		"scColName":           "Name",
		"scColStatus":         "Status",
		"scRowLocked":         "Locked / Disabled",
		"scRowHidden":         "Collapsed hidden",
		"scRowSelectable":     "Selectable",
		"scBulkReady":         "External form FormData output appears here (excludes disabled r3 and hidden r5).",
		"scOptSwitchLabel":    "Optimistic state switch (async)",
		"scOptModeAria":       "Switch mock mode",
		"scOptModeSlow":       "Slow success (450ms)",
		"scOptModeFail":       "Mock 409 rollback",
		"scOptModeStale":      "Out-of-order stale response",
		"scOptReady":          "Ready: click to observe aria-busy, delayed spinner, rollback, terminal lock, and stale discard.",
		"scGuardLabel":        "Guarded lid switch (Esc closes lid)",
		"scGuardLidAria":      "Open protective lid",
		"scGuardNote":         "Note: lids and motion only prevent misclicks; they never replace server authz or confirmations.",
		"scXAInlineBtn":       "Inline action (200)",
		"scXAHiddenBtn":       "Hidden external (403 to host)",
		"scXASharedBtn":       "Shared host (422 to #sc-xa-res)",
		"scXADangerBtn":       "Danger confirm delete",
		"scXADangerAsk":       "Delete demo item? (Cancel sends zero requests)",
		"scXAHint":            "All four x-action modes use real Jet compilation against loopback mock endpoints (zero DB writes).",
		"scIvGrpLegend":       "Quote & Clearable Filter (Native Input Groups)",
		"scIvGrpHelp":         "Units are decorative and excluded from FormData; amounts submit as raw decimal strings.",
		"scIvAmtLabel":        "Unit Price",
		"scIvKwLabel":         "Keyword (helper button does not submit)",
		"scIvClearBtn":        "Clear",
		"scIvModeLabel":       "Mock receipt",
		"scIvModeOk":          "200 OK",
		"scIvMode422":         "422 Field error",
		"scIvMode403":         "403 Forbidden (keep input)",
		"scIvSubmitBtn":       "Submit mock",
		"scIvResetBtn":        "Reset",
		"scIvInputLogReady":   "Loopback mock endpoint only; zero DB writes.",
		"scIvSkuLabel":        "SKU Code",
		"scIvSkuHint":         "Unique IDs rewritten on clone",
		"scIvQtyLabel":        "Qty",
		"scIvMoveUp":          "Up",
		"scIvMoveDown":        "Down",
		"scIvRemove":          "Remove",
		"scIvAddRow":          "Add row",
		"scIvInspectOrder":    "Inspect FormData order",
		"scIvRepeatReady":     "Add/remove/reorder rows then inspect duplicate key submission order.",
		"scIvUqModeLabel":     "Mock upload response",
		"scIvUqModeOk":        "Success (indeterminate)",
		"scIvUqModeFail":      "Fail (manual retry)",
		"scIvUqModeSlow":      "Slow (test cancel)",
		"scIvUqHint":          "Memory-only mock; zero disk or DB writes",
		"scIvUqReady":         "Pages without file queues never load upload_queue.js; native input works without JS.",
		"scIvSingleDateLabel": "Single date (native)",
		"scIvRangeOneLabel":   "Range 1 (presets & clear)",
		"scIvRangeTwoLabel":   "Range 2 (initial invalid order)",
		"scIvFromAria":        "Start date",
		"scIvToAria":          "End date",
		"scIvInspectDate":     "Preview calendar values",
		"scIvDateReady":       "Calendar values pass without UTC shift; invalid order keeps raw inputs and alerts.",
		"scIvStateReady":      "Ready",
		"scIvStateLoading":    "Loading",
		"scIvStateRefresh":    "Stale refresh",
		"scIvStateEmpty":      "Empty",
		"scIvStateNoMatch":    "No match",
		"scIvStateError":      "Partial error",
		"scIvRefreshing":      "Refreshing while keeping existing rows...",
		"scIvLoadError":       "Partial load failed, please retry.",
		"scIvRetryBtn":        "Retry",
		"scIvEmptyData":       "No records yet",
		"scIvNoMatch":         "No matching filter results",
		"scIvDataTableAria":   "Entity summary and state table",
		"scIvColEntity":       "Entity",
		"scIvColProgress":     "Progress",
		"scIvColCount":        "Stock / Missing",
		"scIvColNote":         "Long text",
		"scIvWhTitle":         "Hangzhou Main",
		"scIvWhTwoTitle":      "Chengdu Hub",
		"scIvProgDet":         "Determinate 68%",
		"scIvProgIndet":       "Indeterminate progress",
		"scIvNoteShort":       "Long warehouse note preview...",
		"scIvNoteFull":        "Full warehouse note accessible via keyboard Enter/Space without hover.",
		"scIvExpand":          "Read full",
		"scIvMissingLbl":      "Missing value",
		"scIvSyncingBadge":    "Syncing",
		"scIvHostAdmin":       "Admin host (ui.min.css + admin-ui.bundle)",
		"scIvHostInspector":   "Inspector host (editor.css + data-wb-path)",
		"scIvPairTextNum":     "Text / Number",
		"scIvPairSelect":      "Select / Segment",
		"scIvPairSwitch":      "Switch / Boolean",
		"scIvPairColorRange":  "Color / Range",
		"scIvOptLeft":         "Left",
		"scIvOptCenter":       "Center",
		"scIvOptRight":        "Right",
		"scIvColorAria":       "Color value",
		"scIvInsNumAria":      "Inspector number",
		"scIvInsAlignAria":    "Inspector alignment",
		"scIvInsRangeAria":    "Inspector range",
		"scIvInsColorAria":    "Inspector color",
		"uqStatusPending":     "Pending",
		"uqUploading":         "Uploading...",
		"uqStatusSuccess":     "Completed",
		"uqStatusError":       "Failed",
		"uqCancelled":         "Cancelled (server may still be processing)",
		"uqActionRetry":       "Retry",
		"uqActionCancel":      "Cancel",
		"uqActionRemove":      "Remove",
		"uqErrTooLarge":       "Exceeds server-indicated limit",
		"uqEmptyQueue":        "No files selected",
		"uqPickFiles":         "Choose files",
		"uqDropHint":          "or drop files here",
		"uqAllowExt":          "Allowed: ",
		"uqMaxSize":           "Max size: ",
		"uiExpandFull":        "Read full",
		"uiValueMissing":      "Missing",
		"uiRangeInvalid":      "Start date must not be after end date",
		"uiSelectSearch":      "Search options…",
		"uiSelectEmpty":       "No matching options",
		"uiSortColDesc":       "Sortable column",
		"uiDragGrabbed":       "Grabbed {item}; arrow keys to move, Space to drop, Esc to cancel",
		"uiDragMoved":         "{item} moved to position {pos} of {total}",
		"uiDragCancel":        "Cancelled moving {item}",
		"uiDragHandle":        "Reorder {item}",
		"tlStateIdle":         "Ready",
		"tlStateLive":         "Running",
		"tlStateDone":         "Completed",
		"tlStateStop":         "Stopped",
		"tlStateError":        "Failed",
		"tlActStop":           "Stop",
		"tlActReplay":         "Run / Reconnect",
		"scVSortAria":         "Sortable product inventory table",
		"scVSortAsc":          "ascending",
		"scVSortDesc":         "descending",
		"scVSortMsg":          "Sorted by {col} ({dir}), {n} rows",
		"scVColProduct":       "Product",
		"scVColPrice":         "Unit Price",
		"scVColStock":         "Stock",
		"scVColSrv":           "Server Sort Link",
		"scVTreeLabel":        "Tree Category Picker (Tree)",
		"scVTreePh":           "Select category",
		"scVCascLabel":        "Multi-Column Picker (Cascader)",
		"scVCascPh":           "Select warehouse region",
		"scVTlTitle":          "AI Site Diagnostics Pipeline",
		"scVTlBoot":           "Load site context and theme snapshot",
		"scVTlBootNote":       "Matched 4 page templates",
	}
	return func(key, fallback string, args ...any) string {
		text := fallback
		if lang == "en-US" {
			if v, ok := en[key]; ok {
				text = v
			}
		}
		if len(args) == 1 {
			if m, ok := args[0].(map[string]any); ok {
				for k, v := range m {
					text = strings.ReplaceAll(text, "{"+k+"}", fmt.Sprint(v))
				}
			}
		}
		return text
	}
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
