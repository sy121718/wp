package view

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

type failCapture struct {
	status int
	scene  string
	err    error
	hits   int
}

func actionEngine(t *testing.T, action func(*gin.Context)) (*gin.Engine, *failCapture) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cap := &failCapture{}
	engine := gin.New()
	engine.Use(FailureMiddleware(func(c *gin.Context, status int, scene string, err error) {
		cap.status, cap.scene, cap.err = status, scene, err
		cap.hits++
		c.Status(status)
		c.Writer.WriteHeaderNow()
	}))
	engine.POST("/write", HTMLFragment, action)
	return engine, cap
}

func doForm(t *testing.T, engine *gin.Engine, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/write", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func doJSON(t *testing.T, engine *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/write", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

type presenceReq struct {
	Score *int `form:"score"`
}

func (r *presenceReq) ValidatePresence(vals url.Values) error {
	raw, submitted := vals["score"]
	if !submitted {
		return facing.New("test.presence.missing")
	}
	for _, v := range raw {
		if strings.TrimSpace(v) == "" {
			return facing.New("test.presence.blank")
		}
	}
	return nil
}

func (r *presenceReq) Validate() error {
	if r.Score == nil || *r.Score < 0 || *r.Score > 5 {
		return facing.New("test.range")
	}
	return nil
}

func TestBindFormRunsPresenceAndValidateWithNoStore(t *testing.T) {
	var got *presenceReq
	engine, cap := actionEngine(t, func(c *gin.Context) {
		req, ok := OnScene("product").BindForm[presenceReq](c)
		if !ok {
			return
		}
		got = req
		c.Status(http.StatusOK)
	})

	rec := doForm(t, engine, url.Values{"score": {""}})
	if rec.Code != http.StatusBadRequest || cap.hits != 1 || cap.scene != "product" {
		t.Fatalf("空分值应在绑定前被 presence 校验拒绝：code=%d cap=%+v", rec.Code, cap)
	}
	if cap.err == nil || cap.err.Error() != "test.presence.blank" {
		t.Fatalf("presence 失败事实未交给出口：%v", cap.err)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("绑定入口必须写 Cache-Control: no-store")
	}

	cap.hits = 0
	rec = doForm(t, engine, url.Values{"score": {"3"}})
	if rec.Code != http.StatusOK || got == nil || got.Score == nil || *got.Score != 3 {
		t.Fatalf("合法表单应通过两级校验：code=%d got=%+v", rec.Code, got)
	}

	cap.hits = 0
	rec = doForm(t, engine, url.Values{"score": {"9"}})
	if rec.Code != http.StatusBadRequest || cap.err == nil || cap.err.Error() != "test.range" {
		t.Fatalf("绑定后的 Validate 必须被执行：code=%d err=%v", rec.Code, cap.err)
	}
}

func TestBindFormRejectsNonFormContentType(t *testing.T) {
	engine, cap := actionEngine(t, func(c *gin.Context) {
		// 用没有 presence/validate 钩子的 DTO，确保落到原始绑定错误。
		OnScene("product").BindForm[runReq](c)
		c.Status(http.StatusOK)
	})
	rec := doJSON(t, engine, `{"score":3}`)
	if rec.Code != http.StatusBadRequest || cap.hits != 1 {
		t.Fatalf("JSON 体不得被表单入口接受：code=%d cap=%+v", rec.Code, cap)
	}
	// 原始绑定错误必须收敛成业务参数事实：数据 JSON 出口对非业务错误会强制 500。
	fact, ok := facing.FactOf(cap.err)
	if !ok || !fact.Business || fact.Key != enums.ErrInvalidParams {
		t.Fatalf("绑定失败应换成共享参数错误事实，实际 %v", cap.err)
	}
}

// validatingReq 用自己的业务事实拒绝：场景的 bindError 不得吞掉它。
type validatingReq struct {
	Name string `form:"name"`
}

func (r *validatingReq) Validate() error { return facing.New("test.own.rule") }

type runReq struct {
	Name string `form:"name"`
}
type runResp struct{ Echo string }

func TestRunFormCallsServiceAndTypedSuccess(t *testing.T) {
	var called bool
	var gotResp *runResp
	engine, cap := actionEngine(t, func(c *gin.Context) {
		OnScene("product").RunForm[runReq, *runResp](c,
			func(_ context.Context, req *runReq) (*runResp, error) {
				called = true
				return &runResp{Echo: req.Name}, nil
			},
			func(c *gin.Context, res *runResp) {
				gotResp = res
				c.Status(http.StatusOK)
			})
	})
	rec := doForm(t, engine, url.Values{"name": {"hello"}})
	if rec.Code != http.StatusOK || !called || gotResp == nil || gotResp.Echo != "hello" {
		t.Fatalf("服务调用或强类型成功回调丢失：code=%d called=%v resp=%+v", rec.Code, called, gotResp)
	}
	if cap.hits != 0 {
		t.Fatalf("成功路径不应写失败出口：%+v", cap)
	}
}

func TestRunFormServiceFailureUsesSceneExit(t *testing.T) {
	boom := facing.WithStatus(facing.New("test.conflict"), http.StatusConflict)
	success := false
	engine, cap := actionEngine(t, func(c *gin.Context) {
		OnScene("order").RunFormErr[runReq](c,
			func(context.Context, *runReq) error { return boom },
			func(*gin.Context) { success = true })
	})
	rec := doForm(t, engine, url.Values{"name": {"x"}})
	if rec.Code != http.StatusConflict || cap.scene != "order" || !errors.Is(cap.err, boom) {
		t.Fatalf("service 失败应按错误事实走场景出口：code=%d cap=%+v", rec.Code, cap)
	}
	if success {
		t.Fatal("service 失败不得触发成功回调")
	}
}

type jsonReq struct {
	Name string `json:"name"`
}
type jsonResp struct{ Name string }

func TestRunJSONSeparatedFromFormProtocol(t *testing.T) {
	engine, cap := actionEngine(t, func(c *gin.Context) {
		OnScene("product").RunJSON[jsonReq, *jsonResp](c,
			func(_ context.Context, req *jsonReq) (*jsonResp, error) {
				return &jsonResp{Name: req.Name}, nil
			},
			func(c *gin.Context, res *jsonResp) {
				if res.Name == "" {
					c.Status(http.StatusTeapot)
					return
				}
				c.Status(http.StatusOK)
			})
	})

	rec := doForm(t, engine, url.Values{"name": {"form"}})
	if rec.Code != http.StatusBadRequest || cap.hits != 1 {
		t.Fatalf("表单体不得被 JSON 入口接受：code=%d cap=%+v", rec.Code, cap)
	}

	cap.hits = 0
	rec = doJSON(t, engine, `{"name":"json"}`)
	if rec.Code != http.StatusOK || cap.hits != 0 {
		t.Fatalf("合法 JSON 应走通：code=%d cap=%+v", rec.Code, cap)
	}
}

type productForm struct {
	Count string `form:"count"`
}
type serviceReq struct {
	Count int64
}
type serviceResp struct{ Count int64 }

func TestConvertAndRunFormRoutesBuildErrorToBadRequest(t *testing.T) {
	engine, cap := actionEngine(t, func(c *gin.Context) {
		OnScene("membership").ConvertAndRunForm[productForm, *serviceReq, *serviceResp](c,
			func(f *productForm) (*serviceReq, error) {
				if f.Count == "bad" {
					return nil, facing.New("test.invalid")
				}
				return &serviceReq{Count: 1}, nil
			},
			func(context.Context, *serviceReq) (*serviceResp, error) {
				return &serviceResp{Count: 2}, nil
			},
			func(c *gin.Context, _ *serviceResp) { c.Status(http.StatusOK) })
	})

	rec := doForm(t, engine, url.Values{"count": {"bad"}})
	if rec.Code != http.StatusBadRequest || cap.err == nil || cap.err.Error() != "test.invalid" {
		t.Fatalf("投影失败应按 400 参数错误出口：code=%d cap=%+v", rec.Code, cap)
	}

	cap.hits = 0
	rec = doForm(t, engine, url.Values{"count": {"1"}})
	if rec.Code != http.StatusOK || cap.hits != 0 {
		t.Fatalf("合法投影应走通：code=%d cap=%+v", rec.Code, cap)
	}
}

func TestConvertAndRunFormErrSuccess(t *testing.T) {
	engine, cap := actionEngine(t, func(c *gin.Context) {
		OnScene("membership").ConvertAndRunFormErr[productForm, *serviceReq](c,
			func(*productForm) (*serviceReq, error) { return &serviceReq{}, nil },
			func(context.Context, *serviceReq) error { return nil },
			func(c *gin.Context) { c.Status(http.StatusNoContent) })
	})
	rec := doForm(t, engine, url.Values{"count": {"1"}})
	if rec.Code != http.StatusNoContent || cap.hits != 0 {
		t.Fatalf("只回 error 的转换写动作应走通：code=%d cap=%+v", rec.Code, cap)
	}
}

// TestWithBindErrorKeepsDeclaredBusinessFacts 绑定兜底事实只覆盖非业务的原始错误。
func TestWithBindErrorKeepsDeclaredBusinessFacts(t *testing.T) {
	engine, cap := actionEngine(t, func(c *gin.Context) {
		OnScene("membership").WithBindError(facing.New("test.param")).BindForm[validatingReq](c)
		c.Status(http.StatusOK)
	})
	rec := doForm(t, engine, url.Values{"name": {"x"}})
	if rec.Code != http.StatusBadRequest || cap.err == nil || cap.err.Error() != "test.own.rule" {
		t.Fatalf("DTO 自己的业务校验事实不得被 bindError 覆盖：code=%d err=%v", rec.Code, cap.err)
	}

	cap.hits = 0
	engine, cap = actionEngine(t, func(c *gin.Context) {
		OnScene("membership").WithBindError(facing.New("test.param")).BindForm[runReq](c)
		c.Status(http.StatusOK)
	})
	rec = doJSON(t, engine, `{"name":"json"}`)
	if rec.Code != http.StatusBadRequest || cap.err == nil || cap.err.Error() != "test.param" {
		t.Fatalf("非业务的原始绑定错误应换成场景绑定的参数事实：code=%d err=%v", rec.Code, cap.err)
	}
}
