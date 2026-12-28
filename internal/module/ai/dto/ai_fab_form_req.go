package aidto

// FabAskFormReq 是悬浮提问表单：问题、图片以及发起页面上下文。
//
// CtxPath/CtxTitle 由前端随表单提交，服务端只把它们拼进给模型的输入，
// 不参与鉴权与业务判断。
type FabAskFormReq struct {
	ReadOnly        bool   `form:"readOnly"`
	DisableAutoRole bool   `form:"disableAutoRole"`
	ProviderKey     string `form:"providerKey" binding:"max=50"`
	Model           string `form:"model" binding:"max=120"`
	Input           string `form:"input"`
	Images          string `form:"images"`
	ImageLabels     string `form:"imageLabels"`

	ProjectID string `form:"projectId" binding:"max=64"`
	SiteID    string `form:"siteId" binding:"max=64"`
	Writing   bool   `form:"writing"`
	Guide     bool   `form:"guide"`
	Block     bool   `form:"block"`
	Quote     string `form:"quote" binding:"max=2000"`
	CtxPath   string `form:"ctxPath" binding:"max=500"`
	CtxTitle  string `form:"ctxTitle" binding:"max=500"`
}
