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
