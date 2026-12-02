package view

import (
	"context"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

// SceneAction 是绑定错误场景的写动作入口。
//
// 同一模块的写端点共用一个 scene（只进日志与失败事件归类，不是业务语义）；
// 表单与 JSON 是两组严格分立的方法，调用方显式选择协议，绝不按请求头猜。
// 进入任何入口都会先写 Cache-Control: no-store。
type SceneAction struct {
	scene     string
	bindError error
}

// OnScene 建立绑定 scene 的写动作入口。
func OnScene(scene string) SceneAction { return SceneAction{scene: scene} }

// WithBindError 让绑定/校验失败统一交这条已声明的业务错误事实；
// 缺省保留原始绑定错误（与 product 旧骨架语义一致）。
func (a SceneAction) WithBindError(err error) SceneAction {
	a.bindError = err
	return a
}

// formPresenceValidator 在绑定前检查原始表单的「出现 / 清空」语义：
// 绑定会把空串压成零值，绑定后就分不清「显式 0」与「空白」。
type formPresenceValidator interface {
	ValidatePresence(url.Values) error
}

// formValidator 是表单/JSON 自己的业务校验入口。
// Gin 不会自动调用任意 Validate()，必须在绑定后显式调用。
type formValidator interface {
	Validate() error
}

// BindForm 显式表单绑定（只接受 urlencoded / multipart，与 binding.ParseForm 同一协议）：
// no-store → 出现/清空预检 → ParseForm → Validate。失败已写出 400 并返回 nil。
func (a SceneAction) BindForm[Req any](c *gin.Context) (*Req, bool) {
	c.Header("Cache-Control", "no-store")
	var probe Req
	if validator, ok := any(&probe).(formPresenceValidator); ok {
		if err := validator.ValidatePresence(formBodyValues(c)); err != nil {
			a.failBinding(c, err)
			return nil, false
		}
	}
	req, err := binding.ParseForm[Req](c)
	if err != nil {
		a.failBinding(c, err)
		return nil, false
	}
	if err := validateBound(req); err != nil {
		a.failBinding(c, err)
		return nil, false
	}
	return req, true
}

// BindJSON 显式 JSON 绑定：no-store → ParseJSON → Validate。失败已写出 400 并返回 nil。
func (a SceneAction) BindJSON[Req any](c *gin.Context) (*Req, bool) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseJSON[Req](c)
	if err != nil {
		a.failBinding(c, err)
		return nil, false
	}
	if err := validateBound(req); err != nil {
		a.failBinding(c, err)
		return nil, false
	}
	return req, true
}

// RunForm 表单写动作：绑定 → 调用 service → 强类型成功回调（Resp，不再经 any）。
// service 失败统一交 FailScene。
func (a SceneAction) RunForm[Req, Resp any](c *gin.Context,
	call func(context.Context, *Req) (Resp, error),
	success func(*gin.Context, Resp)) {
	req, ok := a.BindForm[Req](c)
	if !ok {
		return
	}
	res, err := call(c.Request.Context(), req)
	if err != nil {
		a.failService(c, err)
		return
	}
	success(c, res)
}

// RunFormErr 用于只返回 error 的表单 service 方法。
func (a SceneAction) RunFormErr[Req any](c *gin.Context,
	call func(context.Context, *Req) error,
	success func(*gin.Context)) {
	req, ok := a.BindForm[Req](c)
	if !ok {
		return
	}
	if err := call(c.Request.Context(), req); err != nil {
		a.failService(c, err)
		return
	}
	success(c)
}

// RunJSON 显式 JSON 写动作：绑定 → 调用 service → 强类型成功回调。
func (a SceneAction) RunJSON[Req, Resp any](c *gin.Context,
	call func(context.Context, *Req) (Resp, error),
	success func(*gin.Context, Resp)) {
	req, ok := a.BindJSON[Req](c)
	if !ok {
		return
	}
	res, err := call(c.Request.Context(), req)
	if err != nil {
		a.failService(c, err)
		return
	}
	success(c, res)
}

// RunJSONErr 用于只返回 error 的 JSON service 方法。
func (a SceneAction) RunJSONErr[Req any](c *gin.Context,
	call func(context.Context, *Req) error,
	success func(*gin.Context)) {
	req, ok := a.BindJSON[Req](c)
	if !ok {
		return
	}
	if err := call(c.Request.Context(), req); err != nil {
		a.failService(c, err)
		return
	}
	success(c)
}

// ConvertAndRunForm 用于「表单 → service 请求」的写动作：
// 绑定表单 Form（线上字段属主）→ build 投影成 service 入参 Req → 调用 → 成功回调。
// build 失败按参数错误交 400 出口。
func (a SceneAction) ConvertAndRunForm[Form, Req, Resp any](c *gin.Context,
	build func(*Form) (Req, error),
	call func(context.Context, Req) (Resp, error),
	success func(*gin.Context, Resp)) {
	form, ok := a.BindForm[Form](c)
	if !ok {
		return
	}
	req, err := build(form)
	if err != nil {
		a.failBinding(c, err)
		return
	}
	res, err := call(c.Request.Context(), req)
	if err != nil {
		a.failService(c, err)
		return
	}
	success(c, res)
}

// ConvertAndRunFormErr 是 ConvertAndRunForm 的只回 error 版本。
func (a SceneAction) ConvertAndRunFormErr[Form, Req any](c *gin.Context,
	build func(*Form) (Req, error),
	call func(context.Context, Req) error,
	success func(*gin.Context)) {
	form, ok := a.BindForm[Form](c)
	if !ok {
		return
	}
	req, err := build(form)
	if err != nil {
		a.failBinding(c, err)
		return
	}
	if err := call(c.Request.Context(), req); err != nil {
		a.failService(c, err)
		return
	}
	success(c)
}

// failBinding 是绑定/校验失败的统一出口：400 + 场景。
//
// 已声明的业务校验事实（DTO 的 Validate、投影 build 的业务错误）原样保留；
// 只有非业务的原始绑定错误才用场景声明的 bindError 兜底，缺省换共享参数错误事实
// （数据 JSON 出口对非业务错误会强制 500，不能直接透出）。
func (a SceneAction) failBinding(c *gin.Context, err error) {
	if _, business := facing.FactOf(err); !business {
		if a.bindError != nil {
			err = a.bindError
		} else {
			err = facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
		}
	}
	FailStatus(c, http.StatusBadRequest, a.scene, err)
}

// failService 是 service 失败的统一出口；状态码由错误事实决定。
func (a SceneAction) failService(c *gin.Context, err error) {
	FailScene(c, a.scene, err)
}

// formBodyValues 返回绑定前的原始表单值（只来自 body）。
//
// 与商品旧骨架一致：先确保 PostForm 已解析（urlencoded 与 multipart 都由
// ParseMultipartForm 的 ParseForm 阶段填充），再做出现/清空校验。
func formBodyValues(c *gin.Context) url.Values {
	if c == nil || c.Request == nil {
		return url.Values{}
	}
	if c.Request.PostForm == nil {
		_ = c.Request.ParseMultipartForm(32 << 20)
	}
	return c.Request.PostForm
}

// validateBound 跑请求类型的业务校验（未实现 Validate 的 DTO 直接通过）。
func validateBound[Req any](req *Req) error {
	if validator, ok := any(req).(formValidator); ok {
		return validator.Validate()
	}
	return nil
}
