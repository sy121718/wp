// ui-showcase：独立离线公共 UI 设计系统与微交互展示页（默认仅监听 127.0.0.1，零数据库、零生产路由）。
package main

import (
	"bytes"
	"embed"
	"encoding/json"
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
	"go_wp/pkg/pagination"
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
	clean := strings.TrimPrefix(name, "/")
	if f, err := l.fsys.Open(clean); err == nil {
		return f, nil
	}
	if !strings.HasSuffix(clean, ".html") && !strings.HasSuffix(clean, ".jet") {
		if f, err := l.fsys.Open(clean + ".html"); err == nil {
			return f, nil
		}
		if f, err := l.fsys.Open(clean + ".jet"); err == nil {
			return f, nil
		}
	}
	return nil, fs.ErrNotExist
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
	set := engine.NewSet(fsLoader{fsys: mergedFS{layers: []fs.FS{sub, ui.TemplatesFS()}}}, viewjet.WithAdminSugar())
	viewjet.InjectGlobalsForTest(set)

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
		vars.Set("resource", func(string, string) any { return nil })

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
			keyboard := spec.KeyboardZH
			if lang == "en-US" {
				title = spec.TitleEN
				summary = spec.SummaryEN
				keyboard = spec.KeyboardEN
			}
			items = append(items, renderedItem{
				ID:        spec.ID,
				Category:  spec.Category,
				Behaviors: strings.Join(spec.Behaviors, ", "),
				Title:     title,
				Summary:   summary,
				HTML:      buf.String(),
				Source:    strings.TrimSpace(string(raw)),
				Composed:  spec.Composed,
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
			"JSVer":      jsVer,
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
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":    403,
				"message": "模拟 403：无权保存，当前输入已保留",
			})
		case "field-error":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":    422,
				"message": "模拟校验失败，请修正标红字段",
				"data": map[string]any{
					"fields": map[string]string{
						"title": "标题至少需要 4 个字符",
					},
				},
			})
		default:
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":    200,
				"message": fmt.Sprintf("模拟保存成功（第 %d 次请求，未写入数据库）", hit),
			})
		}
	})

	// 模拟开关异步端点（供场景④演示等待、成功、失败回滚与迟到响应）。
	mux.HandleFunc("POST /showcase/switch-demo", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		delayMs, _ := strconv.Atoi(r.PostFormValue("delayMs"))
		if delayMs > 0 && delayMs <= 2000 {
			time.Sleep(time.Duration(delayMs) * time.Millisecond)
		}
		fail := r.PostFormValue("fail") == "1"
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if fail {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 409, "message": "模拟状态冲突，已回滚"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "message": "模拟切换成功"})
	})

	mux.HandleFunc("GET /showcase/hits", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": writeHits.Load()})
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
	return map[string]any{
		"Lang":       lang,
		"Pagination": pg,
		"ReqPath":    "/",
		"Rows": []map[string]any{
			{"ID": "r1", "Name": "根分类 · 站点设置", "Depth": 0, "Expanded": true, "Locked": false},
			{"ID": "r2", "Name": "子分类 · 外观与主题", "Depth": 1, "Expanded": true, "Locked": false},
			{"ID": "r3", "Name": "子分类 · 锁定系统项", "Depth": 1, "Expanded": true, "Locked": true},
			{"ID": "r4", "Name": "根分类 · 内容管理", "Depth": 0, "Expanded": false, "Locked": false},
			{"ID": "r5", "Name": "子分类 · 默认折叠项", "Depth": 1, "Expanded": true, "Locked": false},
		},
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
		"uiPagePrev":      "Previous",
		"uiPageNext":      "Next",
		"uiPageTotal":     "Total {total}",
		"uiPageInfo":      "Showing {from}–{to} of {total}",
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
