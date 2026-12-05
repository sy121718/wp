package web

import (
	"errors"
)

// ErrNotMultipart 表示请求体不是 multipart/form-data。
var ErrNotMultipart = errors.New("web: 请求体不是 multipart/form-data")

// FormMultipart 按 multipart/form-data 绑定并回填 dst 的 form tag。
//
// 只接受 multipart：文件上传以外的表单编码（urlencoded）走 Form，
// 这里若也接受，`file=sample` 这样的普通字段会被绑成一个非 nil 的假文件头，
// service 拿到的是坏文件而不是「没上传」。
func (c *Ctx) FormMultipart(dst any) error {
	if c.req == nil {
		return ErrNotMultipart
	}
	mt, ok := formMediaType(c.req)
	if !ok || mt != "multipart/form-data" {
		return ErrNotMultipart
	}
	return bindForm(c.req, dst)
}
