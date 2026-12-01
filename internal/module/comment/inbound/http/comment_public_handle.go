package commenthttp

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/gin-gonic/gin"

	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// PublicList 返回指定实体已过审的公开评论列表（访客只读接口）。
func (h *Handle) PublicList(c *gin.Context) {
	req, err := binding.ParseQuery[commentdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "comment")
		return
	}
	res, err := h.svc.ListApproved(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "comment", err)
		return
	}
	response.Success(c, res)
}

// PublicSubmit 接收已登录访客提交的评论（需携带访客会话与 CSRF 令牌）。
func (h *Handle) PublicSubmit(c *gin.Context) {
	req, err := binding.ParseJSON[commentdto.PublicSubmitReq](c)
	if err != nil {
		pageview.FailStatus(c, 400, "comment", facing.New(commentenums.ErrInvalidParam))
		return
	}
	res, err := h.svc.Submit(c.Request.Context(), buildPublicSubmitReq(c, req))
	if err != nil {
		pageview.FailScene(c, "comment", err)
		return
	}
	response.Success(c, res)
}

func buildPublicSubmitReq(c *gin.Context, req *commentdto.PublicSubmitReq) *commentdto.SubmitReq {
	var visitorID uint64
	if raw, exists := c.Get(usercontract.VisitorContextKey); exists {
		if id, ok := raw.(uint64); ok && id != 0 {
			visitorID = id
		}
	}
	return &commentdto.SubmitReq{
		ProjectID:  strings.TrimSpace(req.ProjectID),
		EntityType: strings.TrimSpace(req.EntityType),
		EntityID:   strings.TrimSpace(req.EntityID),
		UserID:     visitorID,
		ParentID:   req.ParentID,
		Body:       req.Body,
		IPHash:     hashClientIP(c.ClientIP()),
	}
}

func hashClientIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(sum[:])
}
