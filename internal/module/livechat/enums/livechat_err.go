package livechatenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrLcBadParam  = "lcBadParam"
	ErrLcClosed    = "lcClosed"
	ErrLcDisabled  = "lcDisabled"
	ErrLcForbidden = "lcForbidden"
	ErrLcNoProject = "lcNoProject"
	ErrLcNotFound  = "lcNotFound"
	ErrLcQuota     = "lcQuota"
)

const (
	MsgLcSetSaved = "lcSetSaved"
)

// Err 构造携带真实 HTTP 状态码的业务错误事实。
func Err(key string) error {
	switch key {
	case ErrLcBadParam, ErrLcNoProject:
		return facing.WithStatus(facing.New(key), http.StatusBadRequest)
	case ErrLcDisabled, ErrLcForbidden:
		return facing.WithStatus(facing.New(key), http.StatusForbidden)
	case ErrLcNotFound:
		return facing.WithStatus(facing.New(key), http.StatusNotFound)
	case ErrLcClosed:
		return facing.WithStatus(facing.New(key), http.StatusConflict)
	case ErrLcQuota:
		return facing.WithStatus(facing.New(key), http.StatusTooManyRequests)
	default:
		return facing.New(key)
	}
}
