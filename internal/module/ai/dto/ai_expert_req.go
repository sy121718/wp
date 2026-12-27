package aidto

// ExpertProfile 描述个人角色的可编辑偏好。账号和作用范围由请求上下文单独决定。
type ExpertProfile struct {
	ID           string `form:"id" binding:"omitempty,uuid"`
	Version      int64  `form:"version" binding:"min=0,max=9007199254740991"`
	Name         string `form:"name" binding:"required,max=60"`
	Base         string `form:"base" binding:"required,max=32"`
	Instructions string `form:"instructions" binding:"required,max=12000"`
	Triggers     string `form:"triggers" binding:"max=500"`
	Background   string `form:"background" binding:"max=4000"`
	SkillKey     string `form:"skillKey" binding:"max=64"`
	Reviewer     string `form:"reviewer" binding:"max=32"`
	Enabled      bool   `form:"enabled"`
	Auto         bool   `form:"auto"`
}

type ExpertWriteReq struct {
	ManagerScope
	ExpertProfile
}

type ExpertActionReq struct {
	ManagerRecord
	Action string `form:"action" binding:"required,oneof=enable disable delete"`
}

type ExpertImportReq struct {
	ManagerScope
	URL      string `form:"url" binding:"max=512"`
	Markdown string `form:"markdown" binding:"max=98304"`
}

type ExpertFile struct {
	Path, URL string
}
