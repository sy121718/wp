package aidto

// FabAskFormReq 是悬浮提问表单：问题、图片以及发起页面上下文。
//
// CtxPath/CtxQuery/CtxTitle 由前端随表单提交，服务端只把它们拼进给模型的输入，
// 不参与鉴权与业务判断。
type FabAskFormReq struct {
	Input       string `form:"input"`
	Images      string `form:"images"`
	ImageLabels string `form:"imageLabels"`

	CtxPath  string `form:"ctxPath"`
	CtxQuery string `form:"ctxQuery"`
	CtxTitle string `form:"ctxTitle"`
}
