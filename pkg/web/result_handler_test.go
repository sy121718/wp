package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type spyBlockRenderer struct {
	lastTemplate string
	lastBlocks   []string
	lastData     any
	lastStatus   int
	renderErr    error
}

func (s *spyBlockRenderer) View(_ http.ResponseWriter, _ *http.Request, status int, template string, data any) error {
	s.lastStatus = status
	s.lastTemplate = template
	s.lastBlocks = nil
	s.lastData = data
	return s.renderErr
}

func (s *spyBlockRenderer) Blocks(_ http.ResponseWriter, _ *http.Request, status int, template string, blocks []string, data any) error {
	s.lastStatus = status
	s.lastTemplate = template
	s.lastBlocks = append([]string(nil), blocks...)
	s.lastData = data
	return s.renderErr
}

type sampleController struct{}

func (h *sampleController) Create(c *Ctx) (Result, error) {
	return SuccessMessage("okKey", "创建成功"), nil
}

func TestResultHandlerSuccessAndErrorRouting(t *testing.T) {
	r := New(&spyBlockRenderer{})
	var gotScene string
	var gotProto Protocol
	var gotErr error
	r.SetErrorHandler(func(c *Ctx, scene string, err error) {
		gotScene = scene
		gotProto = c.Protocol
		gotErr = err
		c.String(http.StatusBadRequest, "err:%s:%s", scene, err.Error())
	})
	var gotSuccess struct{ key, fallback string }
	r.SetSuccessHandler(func(c *Ctx, key, fallback string, args ...string) {
		gotSuccess.key = key
		gotSuccess.fallback = fallback
		c.String(http.StatusOK, "ok:%s", fallback)
	})

	ctrl := &sampleController{}
	prod := r.Group("/admin").Scene("product").Page()
	prod.POST("/create", ctrl.Create).Fragment().Name("admin.product.create")
	prod.GET("/fail", func(c *Ctx) (Result, error) {
		return nil, errors.New("boom")
	})
	prod.GET("/override-fail", func(c *Ctx) (Result, error) {
		return nil, errors.New("override")
	}).Scene("override").JSON()

	// RouteInfo 保留真实源码方法名，不被 wrapResult 闭包名覆盖。
	var createHandler string
	for _, rt := range r.Routes() {
		if rt.Path == "/admin/create" {
			createHandler = rt.Handler
		}
	}
	if !strings.Contains(createHandler, "sampleController") || !strings.Contains(createHandler, "Create") {
		t.Fatalf("ResultHandler 必须保留真实处理器名，实际 %q", createHandler)
	}

	// 成功出口走 SuccessHandler
	rec := serve(r, http.MethodPost, "/admin/create", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "ok:创建成功" || gotSuccess.key != "okKey" {
		t.Fatalf("SuccessMessage 出口不符：code=%d body=%q got=%+v", rec.Code, rec.Body.String(), gotSuccess)
	}

	// 继承组 Scene 与 Page 协议
	rec = serve(r, http.MethodGet, "/admin/fail", nil, "")
	if rec.Code != http.StatusBadRequest || gotScene != "product" || gotProto != ProtocolHTMLPage || gotErr.Error() != "boom" {
		t.Fatalf("组 Scene/Protocol 继承失败：code=%d scene=%q proto=%v err=%v", rec.Code, gotScene, gotProto, gotErr)
	}

	// 单路由链式覆盖 Scene 与 JSON 协议，且不污染父组
	rec = serve(r, http.MethodGet, "/admin/override-fail", nil, "")
	if gotScene != "override" || gotProto != ProtocolJSON {
		t.Fatalf("单路由链式覆盖失败：scene=%q proto=%v", gotScene, gotProto)
	}
	rec = serve(r, http.MethodGet, "/admin/fail", nil, "")
	if gotScene != "product" || gotProto != ProtocolHTMLPage {
		t.Fatalf("单路由覆盖不应污染父组：scene=%q proto=%v", gotScene, gotProto)
	}
}

func TestRouterSceneAndProtocolCloningDoesNotMutateParent(t *testing.T) {
	r := New(nil)
	base := r.Group("/base").Scene("base").Page()
	subJSON := base.Group("/sub").Scene("sub").JSON()
	subJSON.GET("/items", func(c *Ctx) (Result, error) { return OK("ok"), nil })
	base.GET("/page", func(c *Ctx) Result { return OK("p") })

	var itemsProto, pageProto Protocol
	var itemsScene, pageScene string
	for _, rt := range *r.routes {
		switch rt.pattern {
		case "/base/sub/items":
			itemsProto, itemsScene = rt.protocol, rt.scene
		case "/base/page":
			pageProto, pageScene = rt.protocol, rt.scene
		}
	}
	if itemsProto != ProtocolJSON || itemsScene != "sub" {
		t.Fatalf("子组链式声明未生效：proto=%v scene=%q", itemsProto, itemsScene)
	}
	if pageProto != ProtocolHTMLPage || pageScene != "base" {
		t.Fatalf("子组修改污染了父组：proto=%v scene=%q", pageProto, pageScene)
	}
}

func TestCtxAssignViewFragmentBlockAndConcurrency(t *testing.T) {
	spy := &spyBlockRenderer{}
	r := New(spy)
	r.SetViewPreparer(func(c *Ctx, bare bool, assigned Data, data any) (int, any) {
		out := map[string]any{"bare": bare}
		for k, v := range assigned {
			out[k] = v
		}
		if m, ok := data.(map[string]any); ok {
			for k, v := range m {
				out[k] = v
			}
		}
		return http.StatusOK, out
	})

	r.GET("/view/{id}", func(c *Ctx) (Result, error) {
		id := c.Param("id")
		c.Assign("ID", id)
		c.AssignMap(Data{"Scope": "s-" + id})
		return c.View("admin/demo.html", map[string]any{"Extra": "e-" + id}), nil
	})
	r.GET("/block", func(c *Ctx) (Result, error) {
		c.Assign("Title", "块标题")
		return c.Block("admin/demo.html", "panel"), nil
	})

	// 并发请求隔离校验（配合 -race）
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			localSpy := &spyBlockRenderer{}
			localRouter := New(localSpy)
			localRouter.GET("/item/{id}", func(c *Ctx) (Result, error) {
				id := c.Param("id")
				c.Assign("ID", id)
				c.AssignMap(Data{"Tag": "t-" + id})
				return c.Fragment("frag.html"), nil
			})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/item/%d", idx), nil)
			localRouter.ServeHTTP(rec, req)
			m, ok := localSpy.lastData.(map[string]any)
			if !ok || m["ID"] != fmt.Sprintf("%d", idx) || m["Tag"] != fmt.Sprintf("t-%d", idx) {
				t.Errorf("并发 Assign 串值：idx=%d got=%#v", idx, localSpy.lastData)
			}
		}(i)
	}
	wg.Wait()

	rec := serve(r, http.MethodGet, "/view/99", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("View 渲染应 200，得到 %d", rec.Code)
	}
	m := spy.lastData.(map[string]any)
	if m["ID"] != "99" || m["Scope"] != "s-99" || m["Extra"] != "e-99" || m["bare"] != false {
		t.Fatalf("View 合并数据不符：%#v", m)
	}

	rec = serve(r, http.MethodGet, "/block", nil, "")
	if rec.Code != http.StatusOK || len(spy.lastBlocks) != 1 || spy.lastBlocks[0] != "panel" {
		t.Fatalf("Block 渲染不符：code=%d blocks=%v", rec.Code, spy.lastBlocks)
	}
}
