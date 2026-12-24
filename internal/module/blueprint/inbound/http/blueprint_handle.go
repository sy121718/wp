package blueprinthttp

import (
	"net/http"

	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	blueprintenums "go_wp/internal/module/blueprint/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type Handle struct {
	svc blueprintcontract.BlueprintService
}

func NewHandle(svc blueprintcontract.BlueprintService) *Handle {
	return &Handle{svc: svc}
}

func blueprintErr(err error) error {
	if _, ok := facing.StatusOf(err); ok {
		return err
	}
	switch err.Error() {
	case blueprintenums.ErrNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case blueprintenums.ErrDraftClash:
		return facing.WithStatus(err, http.StatusConflict)
	case blueprintenums.ErrInvalidParam, blueprintenums.ErrInvalidKind, blueprintenums.ErrDataInvalid:
		return facing.WithStatus(err, http.StatusBadRequest)
	default:
		logger.Scene("blueprint").Error(err, "blueprint 接口内部错误")
		return facing.WithStatus(facing.New(response.InternalKey), http.StatusInternalServerError)
	}
}

func (h *Handle) Create(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[blueprintdto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgCreateSuccess, res), nil
}

func (h *Handle) Update(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[blueprintdto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Update(c.Request().Context(), req)
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgUpdateSuccess, res), nil
}

func (h *Handle) Publish(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[blueprintdto.PublishReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Publish(c.Request().Context(), req)
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgPublishSuccess, res), nil
}

// Get / List / Init 是 GET 读端点：参数在查询串上，不在 body。
// 写成 Form 会把 GET 永远绑成零值（FormPost 只读 body），带 required 的 id
// 直接 400、列表则静默返回空集；这里用显式查询入口声明唯一输入协议。
func (h *Handle) Get(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[blueprintdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Get(c.Request().Context(), req)
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgDetailSuccess, res), nil
}

func (h *Handle) List(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[blueprintdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgListSuccess, list), nil
}

func (h *Handle) Delete(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[blueprintdto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgDeleteSuccess, nil), nil
}

func (h *Handle) Init(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[blueprintdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	doc, err := h.svc.InitPageDocument(c.Request().Context(), req.ID)
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OK(doc), nil
}

func (h *Handle) ListVisible(c *web.Ctx) (web.Result, error) {
	q := c.Request().URL.Query()
	list, err := h.svc.ListVisibleForProject(c.Request().Context(), q.Get("projectId"), q.Get("kind"))
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgListSuccess, list), nil
}

func (h *Handle) SaveFromPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[blueprintdto.SaveFromPageReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.CreatePrivateFromPage(c.Request().Context(), req.ProjectID, req.Name, req.Kind, req.Document)
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OKMsg(blueprintenums.MsgCreateSuccess, res), nil
}

func (h *Handle) InitForProject(c *web.Ctx) (web.Result, error) {
	q := c.Request().URL.Query()
	doc, err := h.svc.InitPageDocumentForProject(c.Request().Context(), q.Get("projectId"), q.Get("versionId"))
	if err != nil {
		return nil, blueprintErr(err)
	}
	return web.OK(doc), nil
}
