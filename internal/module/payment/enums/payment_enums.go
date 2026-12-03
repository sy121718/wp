package paymentenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const (
	RefundUnsupported = "payNoRefund"
	Invalid           = "payInvalid"
	Missing           = "payMissing"
	Conflict          = "payConflict"
	Unavailable       = "payUnavailable"
	Mismatch          = "payMismatch"
	Unauthorized      = "payBadSignature"
)

// Err 返回统一支付业务错误。
func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case RefundUnsupported:
		status = http.StatusUnprocessableEntity
	case Missing:
		status = http.StatusNotFound
	case Conflict:
		status = http.StatusConflict
	case Unavailable:
		status = http.StatusBadGateway
	case Unauthorized:
		status = http.StatusUnauthorized
	}
	return facing.WithStatus(facing.New(key), status)
}
