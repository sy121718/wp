package orderdto

import (
	"mime/multipart"
)

type TrackingUploadReq struct {
	ProjectID string                `form:"projectId"`
	File      *multipart.FileHeader `form:"file"`
}

type TrackingApplyReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	CSV       string `form:"csv" binding:"required,max=262144"`
	Revision  string `form:"revision" binding:"required,len=64"`
}
