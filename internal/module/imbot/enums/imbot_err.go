package imbotenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrImBadParam = "ErrImBadParam"
	ErrImBindBad  = "ErrImBindBad"
	ErrImBindDeny = "ErrImBindDeny"
	ErrImBotInUse = "ErrImBotInUse"
	ErrImBotOff   = "ErrImBotOff"
	ErrImCipherNA = "ErrImCipherNA"
	ErrImCronBad  = "ErrImCronBad"
	ErrImDupName  = "ErrImDupName"
	ErrImNotFound = "ErrImNotFound"
	ErrImProjReq  = "ErrImProjReq"
	ErrImRptBusy  = "ErrImRptBusy"
	ErrImSendFail = "ErrImSendFail"
)

const (
	MsgImBindDel  = "MsgImBindDel"
	MsgImBindOk   = "MsgImBindOk"
	MsgImBotDel   = "MsgImBotDel"
	MsgImBotSaved = "MsgImBotSaved"
	MsgImRptDel   = "MsgImRptDel"
	MsgImRptSaved = "MsgImRptSaved"
	MsgImRptSent  = "MsgImRptSent"
	MsgImStatusOk = "MsgImStatusOk"
	MsgImTestSent = "MsgImTestSent"
)

// Err 构造携带真实 HTTP 状态码的业务错误事实。
func Err(key string) error {
	switch key {
	case ErrImBadParam, ErrImBindBad, ErrImBotOff, ErrImCronBad, ErrImProjReq:
		return facing.WithStatus(facing.New(key), http.StatusBadRequest)
	case ErrImBindDeny:
		return facing.WithStatus(facing.New(key), http.StatusForbidden)
	case ErrImNotFound:
		return facing.WithStatus(facing.New(key), http.StatusNotFound)
	case ErrImDupName, ErrImBotInUse, ErrImRptBusy:
		return facing.WithStatus(facing.New(key), http.StatusConflict)
	case ErrImSendFail:
		return facing.WithStatus(facing.New(key), http.StatusBadGateway)
	case ErrImCipherNA:
		return facing.WithStatus(facing.New(key), http.StatusInternalServerError)
	default:
		return facing.New(key)
	}
}
