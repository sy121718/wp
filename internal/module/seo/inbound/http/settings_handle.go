package seohttp

import (
	"github.com/gin-gonic/gin"

	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
)

const (
	googleSettingsTemplate     = "admin/system/google.html"
	dataForSEOSettingsTemplate = "admin/system/dataforseo.html"
	extensionsTemplate         = "admin/system/extensions.html"
)

// SettingsHandle 是系统配置下 SEO/流量连接页面。
type SettingsHandle struct {
	svc *seoservice.Service
}

// NewSettingsHandle 构造页面句柄。
func NewSettingsHandle(svc *seoservice.Service) *SettingsHandle {
	return &SettingsHandle{svc: svc}
}

// GooglePage 渲染 Google OAuth 客户端配置。
func (h *SettingsHandle) GooglePage(c *gin.Context) {
	data, err := h.svc.GoogleSettings(c.Request.Context())
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, googleSettingsTemplate, data)
}

// GoogleSave 保存 Google 客户端凭据；成功交 HTML 成功片段。
func (h *SettingsHandle) GoogleSave(c *gin.Context) {
	req, err := binding.ParseForm[seodto.GoogleClientReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveGoogleClient(c.Request.Context(), req); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// DataForSEOPage 渲染 DataForSEO 凭据配置。
func (h *SettingsHandle) DataForSEOPage(c *gin.Context) {
	data, err := h.svc.DataForSEOSettings(c.Request.Context())
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, dataForSEOSettingsTemplate, data)
}

// DataForSEOSave 保存 DataForSEO 凭据；成功交 HTML 成功片段。
func (h *SettingsHandle) DataForSEOSave(c *gin.Context) {
	req, err := binding.ParseForm[seodto.DataForSEOReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveDataForSEO(c.Request.Context(), req); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// ExtensionsPage 渲染数据库扩展能力与初始化命令。
func (h *SettingsHandle) ExtensionsPage(c *gin.Context) {
	data, err := h.svc.Extensions(c.Request.Context())
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, extensionsTemplate, data)
}
