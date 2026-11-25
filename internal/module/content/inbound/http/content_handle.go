package contenthttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

type Handle struct {
	svc contentcontract.ContentService

	collections core.CollectionSchemaProvider
}

// NewHandle 构造内容 Handle：集合 schema 提供方是构造型依赖（collections 接口要用它出选项）。
func NewHandle(svc contentcontract.ContentService, collections core.CollectionSchemaProvider) *Handle {
	return &Handle{svc: svc, collections: collections}
}

func (h *Handle) Create(c *gin.Context) {
	req, err := binding.ParseJSON[contentdto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	res, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgCreateSuccess, res)
}

func (h *Handle) Update(c *gin.Context) {
	req, err := binding.ParseJSON[contentdto.UpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	res, err := h.svc.Update(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgUpdateSuccess, res)
}

// Get / List 是 GET 读端点：参数在查询串上。ParseForm 只读 body，
// 用在 GET 上只会得到零值（带 required 的直接 400、列表静默返回空集）。
func (h *Handle) Get(c *gin.Context) {
	req, err := binding.ParseQuery[contentdto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	res, err := h.svc.Get(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgDetailSuccess, res)
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[contentdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	list, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgListSuccess, list)
}

func (h *Handle) Collections(c *gin.Context) {
	if h.collections != nil {
		items, err := h.collections.CollectionSchemas(c.Request.Context())
		if err != nil {
			pageview.FailStatus(c, http.StatusBadRequest, "content", err)
			return
		}
		response.SuccessWithMessage(c, contentenums.MsgCollectionsSuccess,
			contentdto.CollectionSchemasResp{Collections: collectionSchemasForJSON(c, items)})
		return
	}
	provider, ok := h.svc.(core.CollectionSchemaProvider)
	if !ok {
		pageview.FailStatus(c, http.StatusBadRequest, "content", facing.New(contentenums.ErrCollectionUnsupported))
		return
	}
	items, err := provider.CollectionSchemas(c.Request.Context())
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgCollectionsSuccess,
		contentdto.CollectionSchemasResp{Collections: collectionSchemasForJSON(c, items)})
}

// collectionSchemasForJSON 交编辑器 JSON 消费方的集合目录。
//
// 这里的 Label 是**给编辑器 JS 的显示名**，不是页面文案：/api/content/collections 是
// 明确 JSON 数据接口（编辑器按集合名渲染候选），没有模板渲染通道。因此按 JSON 出口
// 的取词口（response.MessageOf 同源的事实）构造 Label，而不是在控制器里翻成品句。
func collectionSchemasForJSON(c *gin.Context, items []core.CollectionSchema) []core.CollectionSchema {
	out := make([]core.CollectionSchema, len(items))
	copy(out, items)
	for i := range out {
		if strings.TrimSpace(out[i].LabelKey) == "" {
			continue
		}
		out[i].Label = response.MsgText(c, facing.Msg{
			Key: out[i].LabelKey, Fallback: out[i].Label,
		})
	}
	return out
}

func (h *Handle) Delete(c *gin.Context) {
	req, err := binding.ParseForm[contentdto.DeleteReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgDeleteSuccess, nil)
}
