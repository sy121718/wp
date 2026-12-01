package commenthttp

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
)

// PublicList 返回指定实体已过审的公开评论列表（访客只读接口）。
func (h *Handle) PublicList(c *gin.Context) {
	req, err := binding.ParseQuery[commentdto.ListReq](c)
	if err != nil {
		response.ErrorStatusAuto(c, "comment", commentenums.Err(commentenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.ListApproved(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, "comment", err)
		return
	}
	response.Success(c, res)
}

// PublicSubmit 接收已登录访客提交的评论（需携带访客会话与 CSRF 令牌）。
func (h *Handle) PublicSubmit(c *gin.Context) {
	req, err := binding.ParseJSON[commentdto.PublicSubmitReq](c)
	if err != nil {
		response.ErrorAuto(c, http.StatusBadRequest, "comment", commentenums.Err(commentenums.ErrInvalidParam))
		return
	}
	var visitorID uint64
	if raw, exists := c.Get(usercontract.VisitorContextKey); exists {
		if id, ok := raw.(uint64); ok && id != 0 {
			visitorID = id
		}
	}
	res, err := h.svc.Submit(c.Request.Context(), &commentdto.SubmitReq{
		ProjectID:  strings.TrimSpace(req.ProjectID),
		EntityType: strings.TrimSpace(req.EntityType),
		EntityID:   strings.TrimSpace(req.EntityID),
		UserID:     visitorID,
		ParentID:   req.ParentID,
		Body:       req.Body,
		IPHash:     hashClientIP(c.ClientIP()),
	})
	if err != nil {
		response.ErrorStatusAuto(c, "comment", err)
		return
	}
	response.Success(c, res)
}

func hashClientIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(sum[:])
}
