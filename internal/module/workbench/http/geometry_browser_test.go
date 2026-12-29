package workbenchhttp

import (
	"bytes"
	"context"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEditorGeometryBrowser(t *testing.T) {
	runEditorGeometryBrowser(t, "geometry_browser.cjs", "GEOMETRY-BROWSER-OK")
}

func TestEditorAlertBrowser(t *testing.T) {
	runEditorGeometryBrowser(t, "editor_alert_browser.cjs", "EDITOR-ALERT-OK")
}

func runEditorGeometryBrowser(t *testing.T, fixture, marker string) {
	t.Helper()
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("按需启用 GOWP_EDITOR_BROWSER=1")
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	router.StaticFS("/static", assets)
	router.GET("/media.svg", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="teal"/></svg>`))
	})
	router.GET("/media.mp4", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/content/collections", func(c *web.Ctx) {
		c.SetHeader("Content-Type", "application/json")
		c.String(200, `{"code":200,"message":"","data":{"collections":[]}}`)
	})
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{}, "total": 0}})
	})
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	schemas, err := builder.ComponentSchemas()
	if err != nil {
		t.Fatal(err)
	}
	schemaJSON, _ := json.Marshal(schemas)

	var mu sync.Mutex
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"p","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"400px"},"height":{"desktop":"300px"},"margin":{"desktop":{"top":"60px","left":"30px"}}}},"children":[{"id":"a","type":"core.heading","props":{"text":"几何标题","advanced":{"width":{"desktop":"50%"},"height":{"desktop":"60px"}}}}]},{"id":"q","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"700px"},"height":{"desktop":"280px"},"margin":{"desktop":{"top":"400px","left":"30px"}}}},"children":[{"id":"b","type":"core.heading","props":{"text":"目标容器"}}]}]}`)
	enhance, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	mediaBase := ""
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		opts := []builder.CompileOption{builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithBlockResolver(geometryGapBlocks{base: mediaBase}), builder.WithCanvasSlotFrames()}
		if mode == builder.CompileModePreview {
			opts = append(opts, builder.WithNodeStyles())
		}
		cp, e := builder.Compile(p, opts...)
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	router.GET("/geometry", func(c *web.Ctx) {
		if kind := c.QueryValue("case"); kind != "" {
			advanced := map[string]any{"width": map[string]string{"desktop": "500px"}, "height": map[string]string{"desktop": "300px"}, "margin": map[string]any{"desktop": map[string]string{"top": "60px", "left": "30px"}}}
			child := map[string]any{"id": "a", "type": "core.heading", "props": map[string]any{"text": "边界标题", "advanced": map[string]any{"width": map[string]string{"desktop": "180px"}, "height": map[string]string{"desktop": "80px"}}}}
			cp := child["props"].(map[string]any)
			ca := cp["advanced"].(map[string]any)
			switch kind {
			case "chrome-full":
				advanced["width"] = map[string]string{"desktop": "100%"}
				advanced["height"] = map[string]string{"desktop": "100vh"}
				delete(advanced, "margin")
				advanced["padding"] = map[string]any{"desktop": map[string]string{"top": "0", "left": "0", "right": "0", "bottom": "0"}}
			case "chrome-small", "chrome-half", "chrome-tiny":
				child["type"] = "core.spacer"
				delete(cp, "text")
				ca["width"] = map[string]string{"desktop": "20px"}
				ca["height"] = map[string]string{"desktop": "20px"}
				if kind == "chrome-tiny" {
					ca["width"] = map[string]string{"desktop": "6px"}
					ca["height"] = map[string]string{"desktop": "6px"}
				}
				advanced["padding"] = map[string]any{"desktop": map[string]string{"top": "0", "left": "0", "right": "0", "bottom": "0"}}
				if kind == "chrome-half" {
					advanced["customCss"] = "transform:scale(.5);transform-origin:top left"
				}
			case "fixed", "transformed":
				ca["position"] = map[string]string{"desktop": "fixed"}
				ca["offsetX"] = map[string]string{"desktop": "70px"}
				ca["offsetY"] = map[string]string{"desktop": "90px"}
				if kind == "transformed" {
					advanced["customCss"] = "transform: translate(12px, 8px)"
				}
			case "batch", "explicit":
				ca["position"] = map[string]string{"desktop": "absolute"}
				ca["offsetX"] = map[string]string{"desktop": "70px"}
				ca["offsetY"] = map[string]string{"desktop": "90px"}
				advanced["width"] = map[string]string{"desktop": "90%"}
				advanced["height"] = map[string]string{"desktop": "400px"}
				if kind == "explicit" {
					ca["offsetX"] = map[string]string{"desktop": "70px", "mobile": "250px"}
				}
			case "fit", "fit-half", "fit-double":
				advanced["width"] = map[string]string{"desktop": "600px"}
				delete(advanced, "height")
				advanced["padding"] = map[string]any{"desktop": map[string]string{"top": "20px", "right": "20px", "bottom": "20px", "left": "20px"}}
				advanced["border"] = map[string]string{"width": "2px", "style": "solid", "color": "#345678"}
				ca["width"] = map[string]string{"desktop": "100px"}
				ca["height"] = map[string]string{"desktop": "40px"}
				cp["text"] = "短"
				if kind == "fit-half" {
					advanced["customCss"] = "transform:scale(.5);transform-origin:top left"
				}
				if kind == "fit-double" {
					advanced["customCss"] = "transform:scale(2);transform-origin:top left"
				}
			case "autoheight":
				delete(advanced, "height")
			case "root":
				ca["position"] = map[string]string{"desktop": "absolute"}
				ca["offsetX"] = map[string]string{"desktop": "25%"}
				ca["offsetY"] = map[string]string{"desktop": "120px"}
			case "media":
				child["type"] = "core.image"
				cp["src"] = "http://" + c.Request().Host + "/media.svg"
			}
			children := []any{child}
			if kind == "batch" {
				children = append(children, map[string]any{"id": "carousel", "type": "core.imagecarousel", "props": map[string]any{"items": []any{map[string]string{"url": "http://" + c.Request().Host + "/media.svg"}, map[string]string{"url": "http://" + c.Request().Host + "/media.svg"}, map[string]string{"url": "http://" + c.Request().Host + "/media.svg"}}, "effect": "fade", "showArrows": true, "showDots": true, "advanced": map[string]any{"width": map[string]string{"desktop": "200px"}, "height": map[string]string{"desktop": "120px"}}}})
			}
			if kind == "media" {
				children = append(children, map[string]any{"id": "caption", "type": "core.image", "props": map[string]any{"src": map[string]string{"desktop": "http://" + c.Request().Host + "/media.svg", "mobile": "http://" + c.Request().Host + "/media.svg"}, "caption": "图注参与整体几何", "clickAction": "link", "link": "https://example.test/", "advanced": map[string]any{"width": map[string]string{"desktop": "200px"}, "height": map[string]string{"desktop": "120px"}}}}, map[string]any{"id": "video", "type": "core.video", "props": map[string]any{"url": "http://" + c.Request().Host + "/media.mp4", "preload": "none", "advanced": map[string]any{"width": map[string]string{"desktop": "240px"}, "height": map[string]string{"desktop": "130px"}}}})
				advanced["height"] = map[string]string{"desktop": "500px"}
			}
			roots := []any{map[string]any{"id": "p", "type": "core.container", "props": map[string]any{"tag": "div", "advanced": advanced}, "children": children}, map[string]any{"id": "q", "type": "core.container", "props": map[string]any{"tag": "div", "advanced": map[string]any{"height": map[string]string{"desktop": "80px"}, "padding": map[string]any{"desktop": map[string]string{"top": "0", "right": "0", "bottom": "0", "left": "0"}}}}}}
			if kind == "fit" || kind == "fit-half" || kind == "fit-double" {
				roots[0].(map[string]any)["props"].(map[string]any)["visual"] = map[string]any{"bgType": map[string]string{"desktop": "image"}, "bgImage": map[string]string{"desktop": "http://" + c.Request().Host + "/media.svg"}}
			}
			if kind == "root" {
				roots[0] = child
			}
			if kind == "ruler" {
				roots = []any{
					map[string]any{"id": "a", "type": "core.spacer", "props": map[string]any{"advanced": map[string]any{"width": map[string]string{"desktop": "160px"}, "height": map[string]string{"desktop": "64px"}, "margin": map[string]any{"desktop": map[string]string{"top": "0", "left": "0"}}}}},
					map[string]any{"id": "tall", "type": "core.container", "props": map[string]any{"tag": "div", "advanced": map[string]any{"width": map[string]string{"desktop": "100%"}, "height": map[string]string{"desktop": "1600px"}}}},
				}
			}
			if kind == "structure-tabs" || kind == "structure-accordion" {
				geometry := func(w, h, x, y string) map[string]any {
					a := map[string]any{"width": map[string]string{"desktop": w}, "height": map[string]string{"desktop": h}, "padding": map[string]any{"desktop": map[string]string{"top": "0", "right": "0", "bottom": "0", "left": "0"}}}
					if w == "420px" || w == "600px" {
						a["width"] = map[string]string{"desktop": w, "mobile": "90%"}
					}
					if x != "" {
						a["position"] = map[string]string{"desktop": "absolute"}
						a["offsetX"] = map[string]string{"desktop": x}
						a["offsetY"] = map[string]string{"desktop": y}
						if x == "300px" {
							a["offsetX"] = map[string]string{"desktop": x, "mobile": "10px"}
						}
						if x == "30px" && (w == "420px" || w == "600px") {
							a["offsetX"] = map[string]string{"desktop": x, "mobile": "0px"}
						}
					}
					return a
				}
				panel := func(id string) map[string]any {
					return map[string]any{"id": id, "type": "core.container", "props": map[string]any{"tag": "div", "advanced": geometry("100%", "180px", "", "")}, "children": []any{}}
				}
				typ, key := "core.tabs", "tabs"
				items := []any{map[string]any{"label": "保留一", "icon": "star"}, map[string]any{"label": "保留二", "icon": "heart"}}
				if kind == "structure-accordion" {
					typ, key = "core.accordion", "items"
					items = []any{map[string]any{"title": "保留一", "open": true}, map[string]any{"title": "保留二", "open": true}}
				}
				ca = geometry("80px", "40px", "30px", "30px")
				cp["advanced"] = ca
				cp["text"] = "跨槽位"
				structure := map[string]any{"id": "structure", "type": typ, "props": map[string]any{key: items, "advanced": geometry("420px", "500px", "300px", "60px")}, "children": []any{panel("panel-one"), panel("panel-two")}}
				roots = []any{map[string]any{"id": "p", "type": "core.container", "props": map[string]any{"tag": "div", "advanced": geometry("95%", "950px", "", "")}, "children": []any{child, structure, map[string]any{"id": "out", "type": "core.container", "props": map[string]any{"tag": "div", "advanced": geometry("600px", "300px", "30px", "480px")}, "children": []any{}}}}}
			}
			if strings.HasPrefix(kind, "gaps-") {
				roots = geometryGapRoots(kind, "http://"+c.Request().Host)
			}
			raw, _ := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]string{"mode": "full"}}, "root": roots})
			mu.Lock()
			saved = raw
			mu.Unlock()
		}
		mu.Lock()
		raw := string(saved)
		mu.Unlock()
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "几何测试", "pageId": "geometry", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": raw, "meta": `{"pageId":"geometry","projectId":"proj","version":1,"target":{"type":"page","save":{"path":"/api/page/draft/save"},"saveBody":{"versionKey":"expectedVersion"}}}`, "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
	})
	preview := func(c *web.Ctx) {
		raw := []byte(c.PostFormValue("draftDocument"))
		if len(raw) == 0 {
			mu.Lock()
			raw = append([]byte(nil), saved...)
			mu.Unlock()
		}
		html, e := compile(raw, builder.CompileModePreview)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		marker, _ := json.Marshal(string(raw))
		html = strings.Replace(html, "</body>", "<script>window.__geometryDocument="+string(marker)+"</script></body>", 1)
		c.Bytes(200, "text/html; charset=utf-8", []byte(injectEditorBridge(html, func(_, f string) string { return f })))
	}
	router.GET("/workbench/preview", preview)
	router.POST("/workbench/preview", preview)
	router.POST("/workbench/preview/node", func(c *web.Ctx) {
		raw, _ := c.GetRawData()
		var req struct {
			Node json.RawMessage `json:"node"`
		}
		if err := json.Unmarshal(raw, &req); err != nil || len(req.Node) == 0 {
			c.SetHeader("Content-Type", "application/json")
			c.String(400, `{"code":400,"message":"bad node"}`)
			return
		}
		nodeHTML, nodeCSS, err := builder.CompileNodeFragment(req.Node,
			builder.WithComponentSet(set), builder.WithEnhanceSource(enhance),
			builder.WithBlockResolver(geometryGapBlocks{base: mediaBase}), builder.WithCanvasSlotFrames())
		if err != nil {
			c.SetHeader("Content-Type", "application/json")
			c.String(422, `{"code":422,"message":"invalid node"}`)
			return
		}
		payload, _ := json.Marshal(map[string]any{"code": 200, "message": "", "data": map[string]any{"html": nodeHTML, "css": nodeCSS}})
		c.SetHeader("Content-Type", "application/json")
		c.Bytes(200, "application/json", payload)
	})
	router.POST("/api/page/draft/save", func(c *web.Ctx) {
		type request struct {
			DraftDocument json.RawMessage `json:"draftDocument"`
		}
		req, e := binding.JSON[request](c)
		if e != nil {
			c.WriteHeader(400)
			return
		}
		p, e := builder.ParsePage(req.DraftDocument)
		if e == nil {
			e = builder.ValidatePage(p)
		}
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		raw, e := json.Marshal(p)
		if e != nil {
			c.WriteHeader(500)
			return
		}
		mu.Lock()
		saved = raw
		mu.Unlock()
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"draftVersion": 2}})
	})
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router.GET("/published", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		html, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(html), &publish.Manifest{SourceID: "geometry", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		locator, e := store.PutArtifact(a)
		if e == nil {
			e = active.Activate("/published", locator)
		}
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		resolved, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	mediaBase = server.URL
	defer server.Close()
	script, err := filepath.Abs(filepath.Join("../fixtures", fixture))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script)
	cmd.Env = append(os.Environ(), "GOWP_EDITOR_BASE_URL="+server.URL)
	var captured bytes.Buffer
	cmd.Stdout = io.MultiWriter(&captured, os.Stdout)
	cmd.Stderr = io.MultiWriter(&captured, os.Stderr)
	err = cmd.Run()
	out := captured.Bytes()
	if err != nil {
		t.Fatalf("几何浏览器失败: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), marker) {
		t.Fatalf("未报告完成: %s", out)
	}
	t.Log(string(out))
}

type geometryGapBlocks struct{ base string }

func (b geometryGapBlocks) ResolveBlockRoot(id string) ([]*core.Node, error) {
	if id != "geometry-shared" {
		return nil, nil
	}
	p, err := builder.ParsePage([]byte(strings.ReplaceAll(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"shared-heading","type":"core.heading","props":{"text":"全局多根标题"}},{"id":"shared-carousel","type":"core.imagecarousel","props":{"items":[{"url":"GEOMETRY_MEDIA"},{"url":"GEOMETRY_MEDIA"}],"showArrows":true,"showDots":true,"effect":"fade","advanced":{"width":{"desktop":"100%"},"height":{"desktop":"120px"}}}}]}`, "GEOMETRY_MEDIA", b.base+"/media.svg")))
	if err != nil {
		return nil, err
	}
	return p.Root, nil
}
func geometryGapRoots(kind, base string) []any {
	geometry := func(w, h, x, y string) map[string]any {
		a := map[string]any{"width": map[string]string{"desktop": w, "mobile": "90%"}, "height": map[string]string{"desktop": h}, "padding": map[string]any{"desktop": map[string]string{"top": "0", "right": "0", "bottom": "0", "left": "0"}}}
		if x != "" {
			a["position"] = map[string]string{"desktop": "absolute"}
			a["offsetX"] = map[string]string{"desktop": x, "mobile": "0px"}
			a["offsetY"] = map[string]string{"desktop": y}
		}
		return a
	}
	node := func(id, typ string, props map[string]any, children ...any) map[string]any {
		n := map[string]any{"id": id, "type": typ, "props": props}
		if len(children) > 0 {
			n["children"] = children
		}
		return n
	}
	panel := func(id string, h string) any {
		return node(id, "core.container", map[string]any{"tag": "div", "advanced": geometry("100%", h, "", "")})
	}
	structure := func(id, typ, w, h, x, y string, one bool, children ...any) any {
		key := "tabs"
		items := []any{map[string]any{"label": id + "一", "icon": "star"}, map[string]any{"label": id + "二", "icon": "heart"}}
		if typ == "accordion" {
			key = "items"
			items = []any{map[string]any{"title": id + "一", "open": true}, map[string]any{"title": id + "二", "open": false}}
		}
		return node(id, "core."+typ, map[string]any{key: items, "oneOpen": one, "advanced": geometry(w, h, x, y)}, children...)
	}
	a := node("a", "core.heading", map[string]any{"text": "补测叶子", "advanced": geometry("80px", "40px", "20px", "720px")})
	out := node("out", "core.container", map[string]any{"tag": "div", "advanced": geometry("700px", "400px", "30px", "900px")})
	children := []any{a, out}
	if strings.HasPrefix(kind, "gaps-nested-") {
		parts := strings.Split(strings.TrimPrefix(kind, "gaps-nested-"), "-")
		inner := structure("inner", parts[1], "420px", "380px", "20px", "70px", false, panel("inner-one", "220px"), panel("inner-two", "220px"))
		op := node("outer-one", "core.container", map[string]any{"tag": "div", "advanced": geometry("100%", "510px", "", "")}, inner)
		children = append(children, structure("outer", parts[0], "600px", "650px", "300px", "40px", false, op, panel("outer-two", "510px")))
	} else if kind == "gaps-oneopen" {
		outer := structure("outer", "accordion", "600px", "650px", "300px", "40px", true, panel("outer-one", "220px"), panel("outer-two", "220px")).(map[string]any)
		advanced := outer["props"].(map[string]any)["advanced"].(map[string]any)
		advanced["width"].(map[string]string)["tablet"] = "90%"
		advanced["offsetX"].(map[string]string)["tablet"] = "0px"
		children = append(children, outer)
	} else {
		ca := geometry("240px", "160px", "40px", "70px")
		a["props"].(map[string]any)["advanced"] = ca
		if kind == "gaps-globalref" || kind == "gaps-globalref-missing" {
			a["type"] = "core.globalref"
			id := "geometry-shared"
			if strings.HasSuffix(kind, "missing") {
				id = "missing"
			}
			a["props"] = map[string]any{"blockId": id, "advanced": ca}
		}
		if kind == "gaps-slot" {
			children = append(children, node("slot", "core.layoutSlot", map[string]any{"slot": "header", "blockId": "geometry-shared"}))
		}
		if strings.HasPrefix(kind, "gaps-special-") {
			typ := strings.TrimPrefix(kind, "gaps-special-")
			a["type"] = "core." + typ
			p := map[string]any{"advanced": ca}
			switch typ {
			case "button":
				p["text"] = "按钮"
			case "icon":
				p["iconName"] = "star"
			case "image":
				p["src"] = map[string]string{"desktop": base + "/media.svg", "mobile": base + "/media.svg"}
				p["caption"] = "图注"
				p["clickAction"] = "link"
				p["link"] = "https://example.test/"
			case "video":
				p["url"] = base + "/media.mp4"
				p["preload"] = "none"
			}
			a["props"] = p
		}
		if strings.HasPrefix(kind, "gaps-heading-") {
			a["props"].(map[string]any)["subtitle"] = "副标题"
			a["props"].(map[string]any)["subtitlePos"] = strings.TrimPrefix(kind, "gaps-heading-")
			a["props"].(map[string]any)["text"] = "主标题"
		}
	}
	return []any{node("p", "core.container", map[string]any{"tag": "div", "advanced": geometry("95%", "1400px", "", "")}, children...)}
}
