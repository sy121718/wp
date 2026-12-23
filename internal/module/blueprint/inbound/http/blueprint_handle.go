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
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type Handle struct {
	svc blueprintcontract.BlueprintService
}

func NewHandle(svc blueprintcontract.BlueprintService) *Handle {
	return &Handle{svc: svc}
}

func failBlueprint(c *web.Ctx, err error) {
	if status, ok := facing.StatusOf(err); ok {
		pageview.FailStatus(c, status, "blueprint", err)
		return
	}
	switch err.Error() {
	case blueprintenums.ErrNotFound:
		pageview.FailStatus(c, http.StatusNotFound, "blueprint", err)
	case blueprintenums.ErrDraftClash:
		pageview.FailStatus(c, http.StatusConflict, "blueprint", err)
	case blueprintenums.ErrInvalidParam, blueprintenums.ErrInvalidKind, blueprintenums.ErrDataInvalid:
		pageview.FailStatus(c, http.StatusBadRequest, "blueprint", err)
	default:
		logger.Scene("blueprint").Error(err, "blueprint 接口内部错误")
		pageview.FailStatus(c, http.StatusInternalServerError, "blueprint", facing.New(response.InternalKey))
	}
}

func (h *Handle) Create(c *web.Ctx) {
	req, err := binding.ParseJSON[blueprintdto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgCreateSuccess, res)
}

func (h *Handle) Update(c *web.Ctx) {
	req, err := binding.ParseJSON[blueprintdto.UpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	res, err := h.svc.Update(c.Request().Context(), req)
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgUpdateSuccess, res)
}

func (h *Handle) Publish(c *web.Ctx) {
	req, err := binding.ParseJSON[blueprintdto.PublishReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	res, err := h.svc.Publish(c.Request().Context(), req)
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgPublishSuccess, res)
}

// Get / List / Init 是 GET 读端点：参数在查询串上，不在 body。
// 写成 ParseForm 会把 GET 永远绑成零值（FormPost 只读 body），带 required 的 id
// 直接 400、列表则静默返回空集；这里用显式查询入口声明唯一输入协议。
func (h *Handle) Get(c *web.Ctx) {
	req, err := binding.ParseQuery[blueprintdto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	res, err := h.svc.Get(c.Request().Context(), req)
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgDetailSuccess, res)
}

func (h *Handle) List(c *web.Ctx) {
	req, err := binding.ParseQuery[blueprintdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	list, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgListSuccess, list)
}

func (h *Handle) Delete(c *web.Ctx) {
	req, err := binding.ParseJSON[blueprintdto.DeleteReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgDeleteSuccess, nil)
}

func (h *Handle) Init(c *web.Ctx) {
	req, err := binding.ParseQuery[blueprintdto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	doc, err := h.svc.InitPageDocument(c.Request().Context(), req.ID)
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.Success(c, doc)
}

func (h *Handle) ListVisible(c *web.Ctx) {
	q := c.Request().URL.Query()
	list, err := h.svc.ListVisibleForProject(c.Request().Context(), q.Get("projectId"), q.Get("kind"))
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgListSuccess, list)
}

func (h *Handle) SaveFromPage(c *web.Ctx) {
	req, err := binding.ParseJSON[blueprintdto.SaveFromPageReq](c)
	if err != nil {
		pageview.FailParam(c, "blueprint")
		return
	}
	res, err := h.svc.CreatePrivateFromPage(c.Request().Context(), req.ProjectID, req.Name, req.Kind, req.Document)
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.SuccessWithMessage(c, blueprintenums.MsgCreateSuccess, res)
}

func (h *Handle) InitForProject(c *web.Ctx) {
	q := c.Request().URL.Query()
	doc, err := h.svc.InitPageDocumentForProject(c.Request().Context(), q.Get("projectId"), q.Get("versionId"))
	if err != nil {
		failBlueprint(c, err)
		return
	}
	response.Success(c, doc)
}
