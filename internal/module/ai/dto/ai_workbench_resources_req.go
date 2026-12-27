package aidto

import "mime/multipart"

type WorkbenchPublicSearchReq struct {
	Query string `form:"query" binding:"required,max=128"`
}

type WorkbenchFileImportReq struct {
	Files []*multipart.FileHeader `form:"file" binding:"required,len=1"`
}

type WorkbenchFileExportReq struct {
	Format string `json:"format" binding:"required,oneof=docx xlsx"`
	Text   string `json:"text" binding:"required,max=65536"`
}

type WorkbenchReplicaReq struct {
	BrowserKey     string                  `form:"browserKey" binding:"omitempty,len=64,hexadecimal"`
	ProjectID      string                  `form:"projectId" binding:"required,max=64"`
	SiteID         string                  `form:"siteId" binding:"max=64"`
	URL            string                  `form:"url" binding:"required,max=2048"`
	Path           string                  `form:"path" binding:"required,max=255"`
	ExecutionMode  string                  `form:"executionMode" binding:"required,oneof=readonly confirm draft_only full"`
	Snapshot       []*multipart.FileHeader `form:"snapshot" binding:"max=1"`
	MobileSnapshot []*multipart.FileHeader `form:"mobileSnapshot" binding:"max=1"`
}
